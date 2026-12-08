package ingest

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"reflect"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"factiq/internal/config"
	"factiq/internal/erp/reconcile"
)

// TestDBIntegrationOutOfOrder runs against the dev database (ZZ_SMOKE=1) with two synthetic
// machines that it creates and removes: all ten events, a duplicate, rejects, and the same
// events delivered out of order. It must give identical timelines, and a rebuild must not change them.
func TestDBIntegrationOutOfOrder(t *testing.T) {
	if os.Getenv("ZZ_SMOKE") == "" {
		t.Skip()
	}
	if _, err := config.LoadDotEnv(); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	machines := []string{"ZZ-TEST", "ZZ-TEST2"}
	cleanup := func() {
		for _, q := range []string{
			`DELETE FROM iot.machine_state_sessions WHERE machine_code = ANY($1)`,
			`DELETE FROM iot.machine_state_intervals WHERE machine_code = ANY($1)`,
			`DELETE FROM iot.machine_state_events WHERE machine_code = ANY($1)`,
			`DELETE FROM iot.raw_machine_telemetry WHERE machine_code = ANY($1) OR topic LIKE '%ZZ-TEST%'`,
			`DELETE FROM oee.recompute_queue WHERE machine_code = ANY($1)`,
			`DELETE FROM core.target_machines WHERE machine_code = ANY($1)`,
		} {
			if _, err := pool.Exec(ctx, q, machines); err != nil {
				t.Errorf("cleanup %q: %v", q, err)
			}
		}
	}
	cleanup()
	defer cleanup()
	for _, m := range machines {
		if _, err := pool.Exec(ctx, `INSERT INTO core.target_machines (machine_code) VALUES ($1)`, m); err != nil {
			t.Fatal(err)
		}
	}
	svc := &Service{Store: Store{Pool: pool}, Log: slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn}))}
	if err := svc.Start(ctx); err != nil {
		t.Fatal(err)
	}
	b := &Batcher{Svc: svc}

	d := time.Now().In(reconcile.Bangkok).AddDate(0, 0, -1)
	start := time.Date(d.Year(), d.Month(), d.Day(), 8, 0, 0, 0, reconcile.Bangkok)
	type step struct {
		min   int
		event string
		cause string
		lot   string
	}
	steps := []step{
		{0, "Machine On", "", "L1"}, {10, "Machine Running On", "", "L1"}, {60, "Machine Minor Stop On", "", "L1"},
		{65, "Machine Minor Stop Off", "", "L1"}, {120, "Machine Break Down On", "ไฟตก", "L1"}, {150, "Machine Break Down Off", "", "L2"},
		{200, "Machine Running Off", "", "L2"}, {210, "Machine Break On", "", "L2"}, {270, "Machine Break Off", "", "L2"},
		{300, "Machine Off", "", "L2"},
	}
	msg := func(machine string, s step) Message {
		cause := "null"
		if s.cause != "" {
			cause = fmt.Sprintf("%q", s.cause)
		}
		ts := start.Add(time.Duration(s.min) * time.Minute)
		p := fmt.Sprintf(`{"timestamp":%d,"macLan1":"02:00:0A:4D:D9:B8","machineId":%q,"event":%q,"eventTime":%q,"partId":"P1","lotId":%q,"user":null,"cause":%s}`,
			ts.UnixMilli(), machine, s.event, ts.Format(time.RFC3339), s.lot, cause)
		return Message{Topic: TopicPrefix + machine + TopicSuffix, Payload: []byte(p), Ack: func() {}}
	}
	// ZZ-TEST: in order, plus a redelivered duplicate and two bad messages.
	var clean []Message
	for _, s := range steps {
		clean = append(clean, msg("ZZ-TEST", s))
	}
	clean = append(clean, msg("ZZ-TEST", steps[3]))
	clean = append(clean, Message{Topic: TopicPrefix + "ZZ-TEST" + TopicSuffix, Payload: []byte(`{"timestamp":1}`), Ack: func() {}})
	mism := msg("ZZ-TEST2", steps[0])
	mism.Topic = TopicPrefix + "ZZ-TEST" + TopicSuffix
	clean = append(clean, mism)
	if !b.flushOnce(ctx, clean) {
		t.Fatal("clean batch not stored")
	}
	// ZZ-TEST2: the same events delivered out of order across three batches.
	order := [][]int{{9, 4, 0}, {6, 2, 8, 1}, {5, 3, 7}}
	for _, idx := range order {
		var ms []Message
		for _, i := range idx {
			ms = append(ms, msg("ZZ-TEST2", steps[i]))
		}
		if !b.flushOnce(ctx, ms) {
			t.Fatal("batch not stored")
		}
	}

	load := func(m string) (ivs []Interval) {
		rows, err := pool.Query(ctx, `SELECT started_at, ended_at, state, coalesce(reason_code,''), coalesce(lot_id,'') FROM iot.machine_state_intervals WHERE machine_code=$1 AND started_at >= $2 ORDER BY started_at`, m, start.Add(-time.Hour))
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		for rows.Next() {
			var iv Interval
			if err := rows.Scan(&iv.Start, &iv.End, &iv.State, &iv.Cause, &iv.LotID); err != nil {
				t.Fatal(err)
			}
			ivs = append(ivs, iv)
		}
		return
	}
	a, c := load("ZZ-TEST"), load("ZZ-TEST2")
	for _, iv := range a {
		t.Logf("ZZ-TEST  %s-%s %-13s cause=%q lot=%s", iv.Start.In(reconcile.Bangkok).Format("15:04"), iv.End.In(reconcile.Bangkok).Format("15:04"), iv.State, iv.Cause, iv.LotID)
	}
	norm := func(x []Interval) (o []string) {
		for _, iv := range x {
			o = append(o, fmt.Sprintf("%s|%s|%s|%s|%s", iv.Start.UTC().Format(time.RFC3339), iv.End.UTC().Format(time.RFC3339), iv.State, iv.Cause, iv.LotID))
		}
		return
	}
	if len(a) == 0 || !reflect.DeepEqual(norm(a[:len(a)-1]), norm(c[:len(c)-1])) {
		t.Fatalf("out-of-order result differs\nclean: %v\nshuffled: %v", norm(a), norm(c))
	}
	var nEv, nSess, nRaw, nRej int
	pool.QueryRow(ctx, `SELECT count(*) FROM iot.machine_state_events WHERE machine_code='ZZ-TEST'`).Scan(&nEv)
	pool.QueryRow(ctx, `SELECT count(*) FROM iot.machine_state_sessions WHERE machine_code='ZZ-TEST'`).Scan(&nSess)
	pool.QueryRow(ctx, `SELECT count(*) FROM iot.raw_machine_telemetry WHERE topic LIKE '%ZZ-TEST/event'`).Scan(&nRaw)
	pool.QueryRow(ctx, `SELECT count(*) FROM iot.raw_machine_telemetry WHERE reject_reason IS NOT NULL AND topic LIKE '%ZZ-TEST/event'`).Scan(&nRej)
	t.Logf("events=%d (want 10, duplicate ignored) sessions=%d raw=%d rejected=%d", nEv, nSess, nRaw, nRej)
	if nEv != 10 || nRej != 2 {
		t.Fatalf("events=%d rejected=%d", nEv, nRej)
	}
	var dirty int
	pool.QueryRow(ctx, `SELECT count(*) FROM oee.recompute_queue WHERE machine_code='ZZ-TEST'`).Scan(&dirty)
	t.Logf("dirty days queued=%d", dirty)

	if err := svc.Sweep(ctx); err != nil {
		t.Fatalf("sweep: %v", err)
	}
	if err := svc.RebuildIntervals(ctx, "ZZ-TEST", start.Add(-time.Hour)); err != nil {
		t.Fatalf("rebuild: %v", err)
	}
	if again := load("ZZ-TEST"); !reflect.DeepEqual(norm(a[:len(a)-1]), norm(again[:len(again)-1])) {
		t.Fatalf("rebuild changed the result: %v", norm(again))
	}
}
