package postgres

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"factiq/internal/erp"
	"factiq/internal/erp/syncer"
)

// NotifyChannel wakes the worker when a sync request is queued.
const NotifyChannel = "factiq_sync"

// advisoryKey serialises ERP writers ("FQERP" as an integer).
const advisoryKey int64 = 0x4651455250

// SyncState implements syncer.State.
type SyncState struct{ Pool *pgxpool.Pool }

var _ syncer.State = SyncState{}

func (s SyncState) TargetMachines(ctx context.Context) ([]string, error) {
	rows, err := s.Pool.Query(ctx, `SELECT machine_code FROM core.target_machines WHERE is_active ORDER BY machine_code`)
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

func (s SyncState) Checkpoint(ctx context.Context, machineCode string) (syncer.Checkpoint, error) {
	cp := syncer.Checkpoint{MachineCode: machineCode}
	err := s.Pool.QueryRow(ctx, `
SELECT COALESCE(st.backfill_from, m.backfill_from)::timestamptz, st.backfill_next_month::timestamptz,
       st.backfill_done_at, st.last_success_at
FROM core.target_machines m
LEFT JOIN erp.erp_sync_state st ON st.machine_code = m.machine_code AND st.resource = 'work_sessions'
WHERE m.machine_code = $1`, machineCode).Scan(&cp.BackfillFrom, &cp.BackfillNextMonth, &cp.BackfillDoneAt, &cp.LastSuccessAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return cp, fmt.Errorf("machine %q is not in core.target_machines", machineCode)
	}
	return cp, err
}

func (s SyncState) StartRun(ctx context.Context, t syncer.Trigger, machineCode string, r erp.DateRange) (int64, error) {
	var id int64
	err := s.Pool.QueryRow(ctx, `
INSERT INTO erp.erp_sync_runs (trigger_type, machine_code, from_date, to_date)
VALUES ($1, NULLIF($2,''), $3::date, $4::date) RETURNING run_id`,
		string(t), machineCode, bangkokDate(r.From), bangkokDate(r.To)).Scan(&id)
	return id, err
}

func (s SyncState) FinishRun(ctx context.Context, runID int64, rep syncer.Report, cause error) error {
	status, msg := "SUCCESS", (*string)(nil)
	switch {
	case cause != nil:
		status = "FAILED"
		m := truncate(cause.Error(), 500)
		msg = &m
	case rep.FailedLots > 0:
		status = "PARTIAL"
	}
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck // no-op after commit
	var machine *string
	if err := tx.QueryRow(ctx, `
UPDATE erp.erp_sync_runs SET status = $2, rows_upserted = $3, rows_soft_deleted = $4, lots_failed = $5,
  error = $6, finished_at = now() WHERE run_id = $1 RETURNING machine_code`,
		runID, status, rep.Upserted, rep.SoftDeleted, rep.FailedLots, msg).Scan(&machine); err != nil {
		return err
	}
	if machine != nil {
		if _, err := tx.Exec(ctx, `
INSERT INTO erp.erp_sync_state (resource, machine_code, last_attempt_at, last_run_id, consecutive_failures, last_error)
VALUES ('work_sessions', $1, now(), $2, CASE WHEN $3::text = 'SUCCESS' THEN 0 ELSE 1 END, $4::text)
ON CONFLICT (resource, machine_code) DO UPDATE SET last_attempt_at = now(), last_run_id = $2,
  consecutive_failures = CASE WHEN $3::text = 'SUCCESS' THEN 0 ELSE erp.erp_sync_state.consecutive_failures + 1 END,
  last_error = $4::text, updated_at = now()`, *machine, runID, status, msg); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

func (s SyncState) AdvanceBackfill(ctx context.Context, machineCode string, nextMonth time.Time, done bool) error {
	_, err := s.Pool.Exec(ctx, `
INSERT INTO erp.erp_sync_state (resource, machine_code, backfill_next_month, backfill_done_at)
VALUES ('work_sessions', $1, $2::date, CASE WHEN $3::boolean THEN now() END)
ON CONFLICT (resource, machine_code) DO UPDATE SET backfill_next_month = $2::date,
  backfill_done_at = CASE WHEN $3::boolean THEN now() ELSE erp.erp_sync_state.backfill_done_at END, updated_at = now()`,
		machineCode, bangkokDate(nextMonth), done)
	return err
}

// MarkSynced records the synced days and, except for a backfill, the time a
// scheduled or recovery run started, so a restart reads from there.
func (s SyncState) MarkSynced(ctx context.Context, machineCode string, r erp.DateRange, runID int64, runStartedAt time.Time) error {
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck // no-op after commit
	if _, err := tx.Exec(ctx, `
INSERT INTO erp.erp_synced_days (machine_code, work_date, synced_at, run_id)
SELECT $1, d::date, now(), $4 FROM generate_series($2::date, $3::date, '1 day') AS d
ON CONFLICT (machine_code, work_date) DO UPDATE SET synced_at = now(), run_id = EXCLUDED.run_id`,
		machineCode, bangkokDate(r.From), bangkokDate(r.To), runID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `
INSERT INTO erp.erp_sync_state (resource, machine_code, last_success_at)
VALUES ('work_sessions', $1, CASE WHEN (SELECT trigger_type FROM erp.erp_sync_runs WHERE run_id = $2) = 'BACKFILL' THEN NULL::timestamptz ELSE $3::timestamptz END)
ON CONFLICT (resource, machine_code) DO UPDATE SET
  last_success_at = CASE WHEN (SELECT trigger_type FROM erp.erp_sync_runs WHERE run_id = $2) = 'BACKFILL'
                         THEN erp.erp_sync_state.last_success_at ELSE $3::timestamptz END, updated_at = now()`,
		machineCode, runID, runStartedAt); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// PendingQCLots are lots still waiting for QC that were produced since the date.
func (s SyncState) PendingQCLots(ctx context.Context, since time.Time) ([]string, error) {
	rows, err := s.Pool.Query(ctx, `
SELECT DISTINCT lot_no FROM oee.lot_quality_summaries
WHERE q_status = 'PENDING_QC' AND last_production_date >= $1::date ORDER BY lot_no`, bangkokDate(since))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var l string
		if err := rows.Scan(&l); err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

// AbandonStale closes runs a crashed worker left RUNNING and requeues (or
// fails, after 3 attempts) the requests it had claimed. Call it at startup,
// before any new run begins.
func (s SyncState) AbandonStale(ctx context.Context) (runs, requeued int64, err error) {
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return 0, 0, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck // no-op after commit
	tag, err := tx.Exec(ctx, `UPDATE erp.erp_sync_runs SET status = 'ABANDONED', finished_at = now(), error = 'worker stopped mid-run' WHERE status = 'RUNNING'`)
	if err != nil {
		return 0, 0, err
	}
	rt, err := tx.Exec(ctx, `
UPDATE erp.erp_sync_requests SET status = CASE WHEN attempts >= 3 THEN 'FAILED' ELSE 'QUEUED' END,
  error = CASE WHEN attempts >= 3 THEN 'worker stopped mid-run' ELSE error END,
  finished_at = CASE WHEN attempts >= 3 THEN now() END WHERE status = 'RUNNING'`)
	if err != nil {
		return 0, 0, err
	}
	return tag.RowsAffected(), rt.RowsAffected(), tx.Commit(ctx)
}

// Lock implements syncer.Locker with a session-level advisory lock held on one
// dedicated connection.
type Lock struct{ Pool *pgxpool.Pool }

var _ syncer.Locker = Lock{}

func (l Lock) Lock(ctx context.Context) (func(), error) {
	conn, err := l.Pool.Acquire(ctx)
	if err != nil {
		return nil, err
	}
	if _, err := conn.Exec(ctx, `SELECT pg_advisory_lock($1)`, advisoryKey); err != nil {
		conn.Release()
		return nil, err
	}
	return func() {
		// A fresh context: the caller's may already be cancelled.
		c, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if _, err := conn.Exec(c, `SELECT pg_advisory_unlock($1)`, advisoryKey); err != nil {
			conn.Conn().Close(c) // closing the session releases the lock
		}
		conn.Release()
	}, nil
}

// SyncRequests implements syncer.Requests and the producer side used by the API.
type SyncRequests struct{ Pool *pgxpool.Pool }

var _ syncer.Requests = SyncRequests{}

// Enqueue queues a request (identical active ones collapse into one) and wakes
// the worker. It returns the request id.
func (q SyncRequests) Enqueue(ctx context.Context, t syncer.Trigger, machineCode string, r erp.DateRange, requestedBy string) (int64, error) {
	if t != syncer.TriggerManual && t != syncer.TriggerOnDemand {
		return 0, fmt.Errorf("trigger %s cannot be queued", t)
	}
	tx, err := q.Pool.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck // no-op after commit
	var id int64
	err = tx.QueryRow(ctx, `
INSERT INTO erp.erp_sync_requests (kind, machine_code, from_date, to_date, requested_by)
VALUES ($1, $2, $3::date, $4::date, $5)
ON CONFLICT (machine_code, from_date, to_date) WHERE status IN ('QUEUED','RUNNING') DO UPDATE SET kind = erp.erp_sync_requests.kind
RETURNING request_id`, string(t), machineCode, bangkokDate(r.From), bangkokDate(r.To), requestedBy).Scan(&id)
	if err != nil {
		return 0, err
	}
	if _, err := tx.Exec(ctx, `SELECT pg_notify($1, $2)`, NotifyChannel, fmt.Sprint(id)); err != nil {
		return 0, err
	}
	return id, tx.Commit(ctx)
}

func (q SyncRequests) Next(ctx context.Context) (*syncer.Request, error) {
	var (
		req      syncer.Request
		kind     string
		from, to time.Time
	)
	err := q.Pool.QueryRow(ctx, `
UPDATE erp.erp_sync_requests SET status = 'RUNNING', attempts = attempts + 1
WHERE request_id = (SELECT request_id FROM erp.erp_sync_requests WHERE status = 'QUEUED'
                    ORDER BY (kind = 'ON_DEMAND') DESC, created_at FOR UPDATE SKIP LOCKED LIMIT 1)
RETURNING request_id, kind, machine_code, from_date::timestamp, to_date::timestamp`).Scan(&req.ID, &kind, &req.MachineCode, &from, &to)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	req.Trigger = syncer.Trigger(kind)
	req.Range = erp.DateRange{
		From: time.Date(from.Year(), from.Month(), from.Day(), 0, 0, 0, 0, erp.Bangkok),
		To:   time.Date(to.Year(), to.Month(), to.Day(), 0, 0, 0, 0, erp.Bangkok),
	}
	return &req, nil
}

func (q SyncRequests) Complete(ctx context.Context, id int64, cause error) error {
	status, msg := "DONE", (*string)(nil)
	if cause != nil {
		status = "FAILED"
		m := truncate(cause.Error(), 500)
		msg = &m
	}
	_, err := q.Pool.Exec(ctx, `UPDATE erp.erp_sync_requests SET status = $2, error = $3, finished_at = now() WHERE request_id = $1`, id, status, msg)
	return err
}

// Listen returns a channel that receives a value whenever a request is queued.
// It re-listens after a lost connection and closes when ctx ends; callers must
// still poll Next now and then, since a notification can be missed.
func (q SyncRequests) Listen(ctx context.Context) <-chan struct{} {
	out := make(chan struct{}, 1)
	go func() {
		defer close(out)
		for ctx.Err() == nil {
			if err := q.listenOnce(ctx, out); err != nil && ctx.Err() == nil {
				select {
				case <-ctx.Done():
				case <-time.After(5 * time.Second):
				}
			}
		}
	}()
	return out
}

func (q SyncRequests) listenOnce(ctx context.Context, out chan<- struct{}) error {
	conn, err := q.Pool.Acquire(ctx)
	if err != nil {
		return err
	}
	defer conn.Release()
	if _, err := conn.Exec(ctx, `LISTEN `+NotifyChannel); err != nil {
		return err
	}
	for {
		if _, err := conn.Conn().WaitForNotification(ctx); err != nil {
			if ctx.Err() != nil {
				return nil
			}
			conn.Conn().Close(context.Background()) // do not hand a broken connection back
			return err
		}
		select {
		case out <- struct{}{}:
		default: // one pending wake-up is enough
		}
	}
}

func bangkokDate(t time.Time) string { return t.In(erp.Bangkok).Format(time.DateOnly) }

func truncate(s string, n int) string {
	s = strings.TrimSpace(s)
	if len(s) <= n {
		return s
	}
	return s[:n]
}
