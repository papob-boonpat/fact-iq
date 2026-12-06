// Command worker ingests IoT telemetry from MQTT into PostgreSQL.
//
// It runs four jobs, each optional when its settings are missing:
//   - MQTT Data/Event ingestion into raw telemetry and state intervals
//   - the TodayERP sync (backfill, recovery, 06:30/14:30/22:30, on-demand requests)
//   - the loop that drains oee.recompute_queue into Layer 2/3 snapshots
//   - the daily maintenance that queues today, yesterday and QC-aged days
//
// See backend/docs/erp-ingestion-plan.md.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"strings"
	"sync"
	"syscall"
	"time"

	mqtt "github.com/eclipse/paho.mqtt.golang"
	"github.com/jackc/pgx/v5/pgxpool"

	"factiq/internal/config"
	"factiq/internal/erp/client"
	erppg "factiq/internal/erp/postgres"
	"factiq/internal/erp/reconcile"
	"factiq/internal/erp/snapshot"
	"factiq/internal/erp/syncer"
	"factiq/internal/ingest"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	slog.SetDefault(logger)

	if path, err := config.LoadDotEnv(); err != nil {
		logger.Error("read .env", "error", err)
		os.Exit(1)
	} else if path != "" {
		logger.Info("loaded .env (development only)", "path", path)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := run(ctx, logger); err != nil {
		logger.Error("worker stopped", "error", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, logger *slog.Logger) error {
	cfg, err := config.LoadWorker()
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}
	rebuild := flag.Bool("rebuild", false, "queue every snapshot day computed with an older calc_version, then keep running")
	rebuildIntervals := flag.String("rebuild-intervals", "", "CODE:YYYY-MM-DD:YYYY-MM-DD: rebuild a machine's state intervals from raw telemetry, then exit")
	rebuildBelow := flag.Int("rebuild-below", 0, "with -rebuild: queue days with calc_version below this (default: the current version; use a higher number to rebuild everything)")
	flag.Parse()

	pool, err := pgxpool.New(ctx, cfg.DatabaseURL)
	if err != nil {
		return errors.New("open database pool: check DATABASE_URL")
	}
	defer pool.Close()
	if err := pool.Ping(ctx); err != nil {
		return fmt.Errorf("database not reachable (user, password, host, database in DATABASE_URL): %w", sanitize(err))
	}

	store := ingest.Store{Pool: pool}
	if err := checkMachines(ctx, store, cfg.TargetMachines); err != nil {
		return err
	}
	if *rebuildIntervals != "" {
		return rebuildStateIntervals(ctx, store, cfg, logger, *rebuildIntervals)
	}
	reconcile.PendingLookback = time.Duration(cfg.ERPQCWindowDays) * 24 * time.Hour
	state := erppg.SyncState{Pool: pool}
	if runs, requeued, err := state.AbandonStale(ctx); err != nil {
		return fmt.Errorf("clean up abandoned runs: %w", sanitize(err))
	} else if runs+requeued > 0 {
		logger.Warn("recovered from an unclean stop", "abandoned_runs", runs, "requeued_requests", requeued)
	}
	maint := erppg.Maintenance{Pool: pool}
	if *rebuild {
		n, err := maint.Rebuild(ctx, *rebuildBelow)
		if err != nil {
			return fmt.Errorf("queue rebuild: %w", sanitize(err))
		}
		logger.Info("queued snapshot days for rebuild", "days", n)
	}

	var wg sync.WaitGroup
	start := func(name string, fn func()) {
		wg.Go(func() {
			defer func() {
				if p := recover(); p != nil {
					logger.Error("job panicked", "job", name, "panic", p)
				}
			}()
			fn()
		})
	}

	// Layer 2/3: drain the dirty queue.
	engine := &reconcile.Engine{Store: erppg.Reconcile{Pool: pool}, Rules: reconcile.DefaultRules(), Intervals: reconcile.Sweep{},
		Lots: reconcile.Consolidator{}, Standards: reconcile.StandardResolver{}, Now: time.Now}
	proc := &snapshot.Processor{Queue: erppg.Queue{Pool: pool}, Reconciler: engine, Calendars: erppg.Calendars{Pool: pool},
		Calculator: snapshot.Calc{}, Store: erppg.Snapshots{Pool: pool}}
	start("snapshots", func() {
		proc.Run(ctx, 5*time.Second, nil, func(err error) { logger.Error("snapshot batch", "error", sanitize(err)) })
	})
	start("maintenance", func() { runMaintenance(ctx, maint, cfg.ERPQCWindowDays, logger) })

	// TodayERP sync.
	if err := cfg.ValidateERP(); err != nil {
		logger.Warn("ERP sync is off", "reason", err.Error())
	} else {
		reqs := erppg.SyncRequests{Pool: pool}
		api := &client.HTTP{BaseURL: cfg.ERPBaseURL, Token: cfg.ERPToken, AuthScheme: cfg.ERPAuthScheme, PageLimit: cfg.ERPPageLimit,
			Client: client.DefaultResilience(cfg.ERPRatePerSec).Wrap(nil)}
		pipe := &syncer.Syncer{API: api, Staging: erppg.Staging{Pool: pool}, State: state, Lock: erppg.Lock{Pool: pool},
			Workers: cfg.ERPWorkers, QCWindowDays: cfg.ERPQCWindowDays, Log: logger}
		runner := &syncer.Runner{State: state, Requests: reqs, Pipeline: pipe, Schedule: cfg.ERPSchedule,
			BackfillStart: cfg.ERPBackfillStart, Wake: reqs.Listen(ctx), Log: logger}
		start("erp-sync", func() { runner.Run(ctx) })
	}

	// MQTT telemetry.
	if err := cfg.ValidateMQTT(); err != nil {
		logger.Warn("telemetry ingestion is off", "reason", err.Error())
	} else {
		svc := &ingest.Service{Store: store, Tracker: ingest.NewTracker(cfg.UnknownTimeout), Log: logger}
		if err := svc.Start(ctx); err != nil {
			return err
		}
		batcher := &ingest.Batcher{Svc: svc, Log: logger}
		start("telemetry-flush", func() { batcher.Run(ctx) })
		go svc.RunWatchdog(ctx, 10*time.Second)
		mq, err := connectMQTT(cfg, batcher, logger, ctx)
		if err != nil {
			return err
		}
		defer mq.Disconnect(500)
	}

	<-ctx.Done()
	wg.Wait()
	logger.Info("shutting down")
	return nil
}

// runMaintenance queues today and yesterday, and the days of lots aging out of
// the QC window, at startup and then every day at 00:10 Asia/Bangkok.
func runMaintenance(ctx context.Context, m erppg.Maintenance, qcWindowDays int, logger *slog.Logger) {
	for {
		rep, err := m.Daily(ctx, time.Now(), qcWindowDays)
		if err != nil && ctx.Err() == nil {
			logger.Error("daily maintenance", "error", sanitize(err))
		} else if err == nil {
			logger.Info("daily maintenance queued", "recent_days", rep.RecentDays, "aged_days", rep.AgedDays)
		}
		next := syncer.NextSlot(time.Now(), []time.Duration{10 * time.Minute})
		select {
		case <-ctx.Done():
			return
		case <-time.After(time.Until(next)):
		}
	}
}

// checkMachines refuses to start when a configured machine has no target_machines row.
func checkMachines(ctx context.Context, s ingest.Store, want []string) error {
	have, err := s.ActiveMachines(ctx)
	if err != nil {
		return fmt.Errorf("read target_machines (is the migration applied? run: go run ./cmd/migrate): %w", sanitize(err))
	}
	set := map[string]bool{}
	for _, c := range have {
		set[c] = true
	}
	for _, c := range want {
		if !set[c] {
			return fmt.Errorf("TARGET_MACHINES has %q, which is not an active row in target_machines", c)
		}
	}
	return nil
}

func connectMQTT(cfg config.WorkerConfig, batcher *ingest.Batcher, logger *slog.Logger, ctx context.Context) (mqtt.Client, error) {
	// A message is acknowledged to the broker only after its batch committed
	// (SetAutoAckDisabled + Message.Ack in the batcher), so QoS 1 redelivers
	// anything a crash left unwritten.
	handle := func(kind ingest.Kind) mqtt.MessageHandler {
		return func(_ mqtt.Client, m mqtt.Message) {
			payload := append([]byte(nil), m.Payload()...)
			if err := batcher.Submit(ctx, ingest.Message{Kind: kind, Topic: m.Topic(), Payload: payload, Ack: m.Ack}); err != nil {
				logger.Warn("message not queued; left unacknowledged", "topic", m.Topic(), "error", err)
			}
		}
	}
	filter := func(topic string) string {
		if cfg.MQTTShareGroup == "" {
			return topic
		}
		return "$share/" + cfg.MQTTShareGroup + "/" + topic
	}
	routes := map[string]mqtt.MessageHandler{
		filter(cfg.TopicData):  handle(ingest.KindData),
		filter(cfg.TopicEvent): handle(ingest.KindEvent),
	}
	opts := mqtt.NewClientOptions().
		AddBroker(cfg.MQTTBrokerURL).
		SetClientID(cfg.MQTTClientID).
		SetUsername(cfg.MQTTUsername).
		SetPassword(cfg.MQTTPassword).
		SetOrderMatters(true).
		SetAutoAckDisabled(true).
		SetAutoReconnect(true).
		SetMaxReconnectInterval(30 * time.Second).
		SetConnectTimeout(10 * time.Second).
		SetCleanSession(false).
		SetOnConnectHandler(func(c mqtt.Client) {
			for topic, h := range routes {
				if t := c.Subscribe(topic, 1, h); t.Wait() && t.Error() != nil {
					logger.Error("subscribe failed", "topic", topic, "error", t.Error())
					continue
				}
				logger.Info("subscribed", "topic", topic)
			}
		}).
		SetConnectionLostHandler(func(_ mqtt.Client, err error) {
			logger.Warn("mqtt connection lost, reconnecting", "error", err)
		})
	c := mqtt.NewClient(opts)
	t := c.Connect()
	if !t.WaitTimeout(15*time.Second) || t.Error() != nil {
		return nil, fmt.Errorf("connect to MQTT broker %s: %v", cfg.MQTTBrokerURL, t.Error())
	}
	return c, nil
}

// rebuildStateIntervals replays raw telemetry into machine_state_intervals.
func rebuildStateIntervals(ctx context.Context, store ingest.Store, cfg config.WorkerConfig, logger *slog.Logger, spec string) error {
	parts := strings.Split(spec, ":")
	if len(parts) != 3 {
		return errors.New("-rebuild-intervals wants CODE:YYYY-MM-DD:YYYY-MM-DD")
	}
	from, err1 := time.ParseInLocation(time.DateOnly, parts[1], reconcile.Bangkok)
	to, err2 := time.ParseInLocation(time.DateOnly, parts[2], reconcile.Bangkok)
	if err1 != nil || err2 != nil || !to.After(from) {
		return errors.New("-rebuild-intervals dates must be YYYY-MM-DD with the end after the start")
	}
	svc := &ingest.Service{Store: store, Tracker: ingest.NewTracker(cfg.UnknownTimeout), Log: logger}
	n, err := svc.RebuildIntervals(ctx, parts[0], from, to)
	if err != nil {
		return fmt.Errorf("rebuild intervals: %w", sanitize(err))
	}
	logger.Info("intervals rebuilt", "machine", parts[0], "intervals", n)
	return nil
}

// sanitize drops the connection string from driver errors.
func sanitize(err error) error {
	var pgErr interface{ SQLState() string }
	if errors.As(err, &pgErr) {
		return fmt.Errorf("sqlstate %s", pgErr.SQLState())
	}
	return errors.New("connection failed")
}
