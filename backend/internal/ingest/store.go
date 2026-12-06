package ingest

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"factiq/internal/erp/reconcile"
	"factiq/internal/erp/staging"
)

// Store is the PostgreSQL side of ingestion.
type Store struct{ Pool *pgxpool.Pool }

// Mapping resolves a box to a machine. The MAC is tried first because it is
// fixed to the hardware; Product.MachineID is whatever was configured on it.
type Mapping map[string]string

func (m Mapping) Resolve(mac, machineID string) string {
	if c, ok := m[mac]; ok && mac != "" {
		return c
	}
	if c, ok := m[machineID]; ok && machineID != "" {
		return c
	}
	return ""
}

func (s Store) LoadMapping(ctx context.Context) (Mapping, error) {
	rows, err := s.Pool.Query(ctx, `SELECT device_key, machine_code FROM iot.machine_id_mapping`)
	if err != nil {
		return nil, fmt.Errorf("load machine_id_mapping: %w", err)
	}
	defer rows.Close()
	m := Mapping{}
	for rows.Next() {
		var k, c string
		if err := rows.Scan(&k, &c); err != nil {
			return nil, err
		}
		m[k] = c
	}
	return m, rows.Err()
}

// ActiveMachines returns the codes in target_machines, to refuse a mapping or a
// setting that names an unknown machine.
func (s Store) ActiveMachines(ctx context.Context) ([]string, error) {
	rows, err := s.Pool.Query(ctx, `SELECT machine_code FROM core.target_machines WHERE is_active`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var c string
		if err := rows.Scan(&c); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// RawRow is one message as stored in raw_machine_telemetry.
type RawRow struct {
	Topic       string
	ObservedAt  time.Time
	ReceivedAt  time.Time
	MAC         string
	MachineID   string
	MachineCode string // "" when the device is not mapped
	State       string // "" for Event rows
	Cause       string
	Event       string
	Payload     []byte
}

func (s Store) InsertRaw(ctx context.Context, r RawRow) error {
	_, err := s.Pool.Exec(ctx, `
		INSERT INTO iot.raw_machine_telemetry
		  (topic, observed_at, received_at, device_mac, device_machine_id, machine_code, state, machine_cause, machine_event, payload)
		VALUES ($1,$2,$3,NULLIF($4,''),NULLIF($5,''),NULLIF($6,''),NULLIF($7,''),NULLIF($8,''),NULLIF($9,''),$10)`,
		r.Topic, r.ObservedAt, r.ReceivedAt, r.MAC, r.MachineID, r.MachineCode, r.State, r.Cause, r.Event, r.Payload)
	return err
}

// WriteChange persists closed intervals and the open one in one transaction.
// An interval is keyed by (machine_code, started_at), so repeating a write only
// moves ended_at forward.
func (s Store) WriteChange(ctx context.Context, c Change, observedAt time.Time) error {
	if len(c.Closed) == 0 && c.Open == nil {
		return nil
	}
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	if err := writeChange(ctx, tx, c); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

const upsertIntervalSQL = `
	INSERT INTO iot.machine_state_intervals (machine_code, started_at, ended_at, state)
	VALUES ($1,$2,$3,$4)
	ON CONFLICT (machine_code, started_at)
	DO UPDATE SET ended_at = GREATEST(iot.machine_state_intervals.ended_at, EXCLUDED.ended_at), state = EXCLUDED.state`

// writeChange writes one change inside tx and queues the affected days for
// recalculation when the machine changed state.
func writeChange(ctx context.Context, tx pgx.Tx, c Change) error {
	days := map[string]struct{}{}
	for _, iv := range c.Closed {
		if _, err := tx.Exec(ctx, upsertIntervalSQL, iv.MachineCode, iv.Start, iv.End, iv.State); err != nil {
			return fmt.Errorf("write closed interval: %w", err)
		}
		days[iv.MachineCode+"|"+reconcile.DateOf(iv.Start)] = struct{}{}
		days[iv.MachineCode+"|"+reconcile.DateOf(iv.End)] = struct{}{}
	}
	if c.Open != nil {
		iv := c.Open
		if _, err := tx.Exec(ctx, upsertIntervalSQL, iv.MachineCode, iv.Start, iv.End, iv.State); err != nil {
			return fmt.Errorf("write open interval: %w", err)
		}
		if c.Transition {
			if _, err := tx.Exec(ctx, `
				INSERT INTO iot.machine_state_events (machine_code, observed_at, state)
				VALUES ($1,$2,$3) ON CONFLICT (machine_code, observed_at) DO NOTHING`,
				iv.MachineCode, iv.Start, iv.State); err != nil {
				return fmt.Errorf("write state event: %w", err)
			}
			days[iv.MachineCode+"|"+reconcile.DateOf(iv.Start)] = struct{}{}
		}
	}
	// Only a real change dirties a day; a heartbeat just extends the open interval.
	if len(c.Closed) == 0 && !c.Transition {
		return nil
	}
	for k := range days {
		machine, date, _ := strings.Cut(k, "|")
		if _, err := tx.Exec(ctx, staging.MarkDirtySQL, machine, date, "TELEMETRY"); err != nil {
			return fmt.Errorf("mark day dirty: %w", err)
		}
	}
	return nil
}

var rawColumns = []string{"topic", "observed_at", "received_at", "device_mac", "device_machine_id", "machine_code", "state", "machine_cause", "machine_event", "payload"}

// copyRaw bulk-inserts raw rows in one COPY.
func copyRaw(ctx context.Context, tx pgx.Tx, rows []RawRow) error {
	if len(rows) == 0 {
		return nil
	}
	nullable := func(v string) any {
		if v == "" {
			return nil
		}
		return v
	}
	_, err := tx.CopyFrom(ctx, pgx.Identifier{"iot", "raw_machine_telemetry"}, rawColumns,
		pgx.CopyFromSlice(len(rows), func(i int) ([]any, error) {
			r := rows[i]
			return []any{r.Topic, r.ObservedAt, r.ReceivedAt, nullable(r.MAC), nullable(r.MachineID), nullable(r.MachineCode),
				nullable(r.State), nullable(r.Cause), nullable(r.Event), r.Payload}, nil
		}))
	return err
}

// LastIntervals returns each machine's most recent interval, to restore the
// Tracker after a restart.
func (s Store) LastIntervals(ctx context.Context) ([]Interval, error) {
	rows, err := s.Pool.Query(ctx, `
		SELECT DISTINCT ON (machine_code) machine_code, started_at, ended_at, state
		FROM iot.machine_state_intervals ORDER BY machine_code, started_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Interval
	for rows.Next() {
		var iv Interval
		if err := rows.Scan(&iv.MachineCode, &iv.Start, &iv.End, &iv.State); err != nil {
			return nil, err
		}
		out = append(out, iv)
	}
	return out, rows.Err()
}
