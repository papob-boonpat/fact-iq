package ingest

import (
	"context"
	"encoding/json"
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

// Mapping resolves a box MAC (upper-case) to a machine code.
type Mapping map[string]string

// LoadMapping reads the MAC rows of iot.machine_id_mapping. MACHINE_ID rows
// are legacy: the machine now comes from the topic and machineId.
func (s Store) LoadMapping(ctx context.Context) (Mapping, error) {
	rows, err := s.Pool.Query(ctx, `SELECT device_key, machine_code FROM iot.machine_id_mapping WHERE key_kind = 'MAC'`)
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
		m[strings.ToUpper(strings.TrimSpace(k))] = c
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

// RawRow is one message as stored in raw_machine_telemetry, accepted or not.
type RawRow struct {
	Topic        string
	ObservedAt   time.Time
	ReceivedAt   time.Time
	MAC          string
	MachineID    string
	MachineCode  string // "" when the message is not attributed
	EventName    string
	TimestampMS  int64 // 0 when unreadable
	EventTime    *time.Time
	PartID       string
	LotID        string
	User         string
	Cause        string
	RejectReason string
	Payload      []byte
}

// jsonPayload returns payload when it is valid JSON, else a JSON string, so a
// malformed message can still be kept in the jsonb column.
func jsonPayload(p []byte) []byte {
	if json.Valid(p) {
		return p
	}
	b, _ := json.Marshal(string(p))
	return b
}

var rawColumns = []string{"topic", "observed_at", "received_at", "device_mac", "device_machine_id", "machine_code",
	"machine_cause", "machine_event", "payload", "event_code", "event_ts_ms", "event_time", "part_id", "lot_id", "event_user", "reject_reason"}

// copyRaw bulk-inserts raw rows in one COPY. The table is append-only: a
// redelivered message is stored again, and de-duplicated in machine_state_events.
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
			var ts any
			if r.TimestampMS > 0 {
				ts = r.TimestampMS
			}
			var et any
			if r.EventTime != nil {
				et = *r.EventTime
			}
			return []any{r.Topic, r.ObservedAt, r.ReceivedAt, nullable(r.MAC), nullable(r.MachineID), nullable(r.MachineCode),
				nullable(r.Cause), nullable(r.EventName), jsonPayload(r.Payload), nullable(r.EventName), ts, et,
				nullable(r.PartID), nullable(r.LotID), nullable(r.User), nullable(r.RejectReason)}, nil
		}))
	return err
}

const insertEventSQL = `
INSERT INTO iot.machine_state_events
  (machine_code, observed_at, event_code, state_category, transition, part_id, lot_id, event_user, cause, event_time, received_at)
VALUES ($1,$2,$3,$4,$5,NULLIF($6,''),NULLIF($7,''),NULLIF($8,''),NULLIF($9,''),$10,$11)
ON CONFLICT (machine_code, observed_at, event_code) DO NOTHING`

const (
	loadEventsSQL = `
SELECT observed_at, received_at, state_category, transition,
       coalesce(part_id,''), coalesce(lot_id,''), coalesce(event_user,''), coalesce(cause,'')
FROM iot.machine_state_events
WHERE machine_code = $1 AND state_category IS NOT NULL AND observed_at >= $2
ORDER BY observed_at, received_at`

	// The power state before the window: it can last for days, unlike the others.
	seedPowerSQL = `
SELECT observed_at, received_at, state_category, transition,
       coalesce(part_id,''), coalesce(lot_id,''), coalesce(event_user,''), coalesce(cause,'')
FROM iot.machine_state_events
WHERE machine_code = $1 AND state_category = 'POWER' AND observed_at < $2
ORDER BY observed_at DESC LIMIT 1`

	lastIntervalStateSQL = `
SELECT state FROM iot.machine_state_intervals WHERE machine_code = $1 ORDER BY started_at DESC LIMIT 1`

	deleteIntervalsSQL = `DELETE FROM iot.machine_state_intervals WHERE machine_code = $1 AND started_at >= $2`
	deleteSessionsSQL  = `DELETE FROM iot.machine_state_sessions WHERE machine_code = $1 AND started_at >= $2`

	upsertIntervalSQL = `
INSERT INTO iot.machine_state_intervals (machine_code, started_at, ended_at, state, reason_code, part_id, lot_id)
VALUES ($1,$2,$3,$4,NULLIF($5,''),NULLIF($6,''),NULLIF($7,''))
ON CONFLICT (machine_code, started_at) DO UPDATE SET
  ended_at = EXCLUDED.ended_at, state = EXCLUDED.state, reason_code = EXCLUDED.reason_code,
  part_id = EXCLUDED.part_id, lot_id = EXCLUDED.lot_id`

	upsertSessionSQL = `
INSERT INTO iot.machine_state_sessions
  (machine_code, state_category, started_at, ended_at, status, close_reason, start_part_id, start_lot_id,
   end_part_id, end_lot_id, start_user, end_user, cause, duration_sec)
VALUES ($1,$2,$3,$4,$5,NULLIF($6,''),NULLIF($7,''),NULLIF($8,''),NULLIF($9,''),NULLIF($10,''),NULLIF($11,''),NULLIF($12,''),NULLIF($13,''),$14)
ON CONFLICT (machine_code, state_category, started_at) DO UPDATE SET
  ended_at = EXCLUDED.ended_at, status = EXCLUDED.status, close_reason = EXCLUDED.close_reason,
  start_part_id = EXCLUDED.start_part_id, start_lot_id = EXCLUDED.start_lot_id,
  end_part_id = EXCLUDED.end_part_id, end_lot_id = EXCLUDED.end_lot_id,
  start_user = EXCLUDED.start_user, end_user = EXCLUDED.end_user, cause = EXCLUDED.cause,
  duration_sec = EXCLUDED.duration_sec`
)

func scanEvents(rows pgx.Rows) ([]StoredEvent, error) {
	defer rows.Close()
	var out []StoredEvent
	for rows.Next() {
		var e StoredEvent
		if err := rows.Scan(&e.At, &e.Arrived, &e.Category, &e.Transition, &e.PartID, &e.LotID, &e.User, &e.Cause); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// refresh re-derives one machine's sessions and timeline after events at or
// after t0 changed (or time passed), and rewrites them from the interval that
// contains t0 onward. It runs inside tx under a per-machine advisory lock, so
// consumers and the sweeper never interleave, and it reads only the database:
// arrival order and the number of workers do not matter.
//
// It replays from maxOpen before t0 (plus the last Power event before that),
// which is enough because any other state open longer than maxOpen is closed
// by the same rule. It returns the days to recalculate, or nil if nothing the
// dashboards show changed.
func (s Store) refresh(ctx context.Context, tx pgx.Tx, machine string, t0, now time.Time, maxOpen time.Duration, alwaysDirty bool) (Counters, error) {
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext($1))`, "iot.state:"+machine); err != nil {
		return Counters{}, err
	}
	w := t0.Add(-maxOpen)
	rows, err := tx.Query(ctx, loadEventsSQL, machine, w)
	if err != nil {
		return Counters{}, err
	}
	events, err := scanEvents(rows)
	if err != nil {
		return Counters{}, err
	}
	rows, err = tx.Query(ctx, seedPowerSQL, machine, w)
	if err != nil {
		return Counters{}, err
	}
	seed, err := scanEvents(rows)
	if err != nil {
		return Counters{}, err
	}
	events = append(seed, events...)

	var before string
	if err := tx.QueryRow(ctx, lastIntervalStateSQL, machine).Scan(&before); err != nil && err != pgx.ErrNoRows {
		return Counters{}, err
	}

	res := Derive(machine, events, now, maxOpen)

	// Rewrite from the last interval that starts strictly before t0. A new event
	// at t0 can end that interval earlier (or later), so its row must be written
	// again; everything before it is final.
	cut := w
	for _, iv := range res.Intervals {
		if iv.Start.Before(t0) {
			cut = iv.Start
		}
	}
	if _, err := tx.Exec(ctx, deleteIntervalsSQL, machine, cut); err != nil {
		return Counters{}, err
	}
	if _, err := tx.Exec(ctx, deleteSessionsSQL, machine, w); err != nil {
		return Counters{}, err
	}
	days := map[string]struct{}{}
	for _, iv := range res.Intervals {
		if iv.Start.Before(cut) {
			continue
		}
		if _, err := tx.Exec(ctx, upsertIntervalSQL, machine, iv.Start, iv.End, iv.State, iv.Cause, iv.PartID, iv.LotID); err != nil {
			return Counters{}, fmt.Errorf("write interval: %w", err)
		}
		days[reconcile.DateOf(iv.Start)] = struct{}{}
	}
	for _, ss := range res.Sessions {
		if _, err := tx.Exec(ctx, upsertSessionSQL, machine, ss.Category, ss.Start, ss.End, ss.Status, ss.CloseReason,
			ss.StartPart, ss.StartLot, ss.EndPart, ss.EndLot, ss.StartUser, ss.EndUser, ss.Cause, ss.DurationSec()); err != nil {
			return Counters{}, fmt.Errorf("write session: %w", err)
		}
	}

	last := ""
	if n := len(res.Intervals); n > 0 {
		last = res.Intervals[n-1].State
	}
	if alwaysDirty || last != before {
		for d := range days {
			if _, err := tx.Exec(ctx, staging.MarkDirtySQL, machine, d, "TELEMETRY"); err != nil {
				return Counters{}, fmt.Errorf("mark day dirty: %w", err)
			}
		}
	}
	return res.Counters, nil
}

// LastEventAt is the newest event of every machine, for the sweeper.
func (s Store) LastEventAt(ctx context.Context) (map[string]time.Time, error) {
	rows, err := s.Pool.Query(ctx, `
		SELECT machine_code, max(observed_at) FROM iot.machine_state_events
		WHERE state_category IS NOT NULL AND observed_at >= now() - interval '60 days'
		GROUP BY machine_code`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]time.Time{}
	for rows.Next() {
		var c string
		var t time.Time
		if err := rows.Scan(&c, &t); err != nil {
			return nil, err
		}
		out[c] = t
	}
	return out, rows.Err()
}
