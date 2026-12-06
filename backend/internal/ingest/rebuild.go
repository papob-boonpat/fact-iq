package ingest

import (
	"context"
	"fmt"
	"slices"
	"time"

	"factiq/internal/erp/reconcile"
	"factiq/internal/erp/staging"
)

// Observation is one stored Data reading.
type Observation struct {
	ObservedAt, ReceivedAt time.Time
	State                  string
}

// ReplayIntervals rebuilds a machine's intervals from its stored readings. The
// readings are put in observed order first, so late, duplicate and out-of-order
// deliveries give the same result as a clean run.
func ReplayIntervals(machine string, obs []Observation, timeout time.Duration) []Interval {
	slices.SortStableFunc(obs, func(a, b Observation) int {
		if c := a.ObservedAt.Compare(b.ObservedAt); c != 0 {
			return c
		}
		return a.ReceivedAt.Compare(b.ReceivedAt)
	})
	tr := NewTracker(timeout)
	var out []Interval
	for _, o := range obs {
		at := o.ObservedAt
		if skew := o.ReceivedAt.Sub(at); skew > MaxClockSkew || skew < -MaxClockSkew {
			at = o.ReceivedAt
		}
		if c, ok := tr.Observe(machine, o.State, at); ok {
			out = append(out, c.Closed...)
		}
	}
	if open, ok := tr.Export()[machine]; ok {
		out = append(out, open)
	}
	return out
}

// RebuildIntervals replaces the machine's intervals that start in [from, to)
// with those replayed from raw telemetry, and queues the affected days. Raw
// telemetry is kept for 90 days, so older ranges cannot be rebuilt. The range
// must end well before now: the live tracker owns the recent past.
func (s *Service) RebuildIntervals(ctx context.Context, machine string, from, to time.Time) (int, error) {
	limit := s.now().Add(-(MaxClockSkew + 2*s.Tracker.timeout))
	if to.After(limit) {
		return 0, fmt.Errorf("rebuild range must end before %s", limit.In(reconcile.Bangkok).Format(time.RFC3339))
	}
	rows, err := s.Store.Pool.Query(ctx, `
		SELECT observed_at, received_at, state FROM iot.raw_machine_telemetry
		WHERE machine_code = $1 AND state IS NOT NULL AND observed_at >= $2 AND observed_at < $3
		ORDER BY observed_at, received_at`, machine, from, to)
	if err != nil {
		return 0, err
	}
	var obs []Observation
	for rows.Next() {
		var o Observation
		if err := rows.Scan(&o.ObservedAt, &o.ReceivedAt, &o.State); err != nil {
			rows.Close()
			return 0, err
		}
		obs = append(obs, o)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, err
	}
	ivs := ReplayIntervals(machine, obs, s.Tracker.timeout)

	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	tx, err := s.Store.Pool.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck // no-op after commit
	if _, err := tx.Exec(ctx, `DELETE FROM iot.machine_state_intervals WHERE machine_code = $1 AND started_at >= $2 AND started_at < $3`, machine, from, to); err != nil {
		return 0, err
	}
	days := map[string]struct{}{}
	for _, iv := range ivs {
		if iv.Start.Before(from) || !iv.Start.Before(to) {
			continue
		}
		if _, err := tx.Exec(ctx, upsertIntervalSQL, iv.MachineCode, iv.Start, iv.End, iv.State); err != nil {
			return 0, err
		}
		days[reconcile.DateOf(iv.Start)] = struct{}{}
		days[reconcile.DateOf(iv.End)] = struct{}{}
	}
	for d := range days {
		if _, err := tx.Exec(ctx, staging.MarkDirtySQL, machine, d, "TELEMETRY_REBUILD"); err != nil {
			return 0, err
		}
	}
	return len(ivs), tx.Commit(ctx)
}
