// Command worker ingests IoT telemetry from MQTT into PostgreSQL.
//
// Implemented: MQTT Data/Event ingestion, state intervals, UNKNOWN detection.
// Not implemented yet: the TodayERP sync pipeline and the Layer 2/3
// recalculation (see backend/docs/erp-ingestion-plan.md and README "Worker").
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	mqtt "github.com/eclipse/paho.mqtt.golang"
	"github.com/jackc/pgx/v5/pgxpool"

	"factiq/internal/config"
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
	if err := cfg.ValidateMQTT(); err != nil {
		return err
	}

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
	svc := &ingest.Service{Store: store, Tracker: ingest.NewTracker(cfg.UnknownTimeout), Log: logger}
	if err := svc.Start(ctx); err != nil {
		return err
	}
	go svc.RunWatchdog(ctx, 10*time.Second)

	if err := cfg.ValidateERP(); err != nil {
		logger.Warn("ERP sync is off", "reason", err.Error())
	} else {
		logger.Warn("ERP is configured but the sync pipeline is not implemented yet; only telemetry runs")
	}

	client, err := connectMQTT(cfg, svc, logger, ctx)
	if err != nil {
		return err
	}
	defer client.Disconnect(500)

	<-ctx.Done()
	logger.Info("shutting down")
	return nil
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

func connectMQTT(cfg config.WorkerConfig, svc *ingest.Service, logger *slog.Logger, ctx context.Context) (mqtt.Client, error) {
	handle := func(h func(context.Context, string, []byte) error) mqtt.MessageHandler {
		return func(_ mqtt.Client, m mqtt.Message) {
			hctx, cancel := context.WithTimeout(ctx, 10*time.Second)
			defer cancel()
			if err := h(hctx, m.Topic(), m.Payload()); err != nil {
				logger.Error("message not processed", "topic", m.Topic(), "error", err)
			}
		}
	}
	routes := map[string]mqtt.MessageHandler{
		cfg.TopicData:  handle(svc.HandleData),
		cfg.TopicEvent: handle(svc.HandleEvent),
	}
	opts := mqtt.NewClientOptions().
		AddBroker(cfg.MQTTBrokerURL).
		SetClientID(cfg.MQTTClientID).
		SetUsername(cfg.MQTTUsername).
		SetPassword(cfg.MQTTPassword).
		SetOrderMatters(true).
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

// sanitize drops the connection string from driver errors.
func sanitize(err error) error {
	var pgErr interface{ SQLState() string }
	if errors.As(err, &pgErr) {
		return fmt.Errorf("sqlstate %s", pgErr.SQLState())
	}
	return errors.New("connection failed")
}
