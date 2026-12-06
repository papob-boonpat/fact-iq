package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"factiq/internal/domain"
	"factiq/internal/erp"
	erppg "factiq/internal/erp/postgres"
	"factiq/internal/erp/syncer"
)

// markDaysSQL queues recalculation; the reason says what changed.
const markDaySQL = `
INSERT INTO oee.recompute_queue (machine_code, production_date, reason)
VALUES ($1, $2::date, $3)
ON CONFLICT (machine_code, production_date) DO UPDATE SET
  generation = oee.recompute_queue.generation + 1, reason = EXCLUDED.reason, attempts = 0`

func dateRange(from, to time.Time) erp.DateRange { return erp.DateRange{From: from, To: to} }

// EnqueueSync queues a sync for the worker and wakes it.
func (s *Store) EnqueueSync(ctx context.Context, kind, machine string, from, to time.Time, by string) (domain.SyncRequest, error) {
	id, err := erppg.SyncRequests{Pool: s.Pool}.Enqueue(ctx, syncer.Trigger(kind), machine, dateRange(from, to), by)
	if err != nil {
		return domain.SyncRequest{}, err
	}
	return s.syncRequest(ctx, id)
}

const requestColumns = `request_id, kind, machine_code, from_date::text, to_date::text, status, coalesce(error,''), created_at, finished_at`

func scanRequest(row pgx.Row) (domain.SyncRequest, error) {
	var r domain.SyncRequest
	err := row.Scan(&r.ID, &r.Kind, &r.Machine, &r.From, &r.To, &r.Status, &r.Error, &r.CreatedAt, &r.FinishedAt)
	return r, err
}

func (s *Store) syncRequest(ctx context.Context, id int64) (domain.SyncRequest, error) {
	return scanRequest(s.Pool.QueryRow(ctx, `SELECT `+requestColumns+` FROM erp.erp_sync_requests WHERE request_id = $1`, id))
}

// SyncStatus reports freshness of a machine, the caller's recent requests and
// the days of the month that were never fully synced.
func (s *Store) SyncStatus(ctx context.Context, machine, month, requestedBy string) (domain.SyncStatus, error) {
	st := domain.SyncStatus{Machine: machine, Requests: []domain.SyncRequest{}, MissingDays: []string{}}
	err := s.Pool.QueryRow(ctx, `SELECT last_success_at FROM erp.erp_sync_state WHERE resource='work_sessions' AND machine_code=$1`, machine).Scan(&st.LastSuccessAt)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return st, err
	}
	var run domain.SyncRun
	err = s.Pool.QueryRow(ctx, `
SELECT run_id, trigger_type, status, coalesce(from_date::text,''), coalesce(to_date::text,''), rows_upserted, lots_failed, started_at, finished_at
FROM erp.erp_sync_runs WHERE machine_code = $1 ORDER BY run_id DESC LIMIT 1`, machine).
		Scan(&run.ID, &run.Trigger, &run.Status, &run.From, &run.To, &run.RowsUpserted, &run.LotsFailed, &run.StartedAt, &run.FinishedAt)
	if err == nil {
		st.LastRun = &run
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return st, err
	}
	if err := s.Pool.QueryRow(ctx, `SELECT count(*) FROM erp.erp_sync_requests WHERE status IN ('QUEUED','RUNNING')`).Scan(&st.Queued); err != nil {
		return st, err
	}
	rows, err := s.Pool.Query(ctx, `SELECT `+requestColumns+` FROM erp.erp_sync_requests
WHERE machine_code = $1 AND requested_by = $2 ORDER BY request_id DESC LIMIT 10`, machine, requestedBy)
	if err != nil {
		return st, err
	}
	for rows.Next() {
		r, err := scanRequest(rows)
		if err != nil {
			rows.Close()
			return st, err
		}
		st.Requests = append(st.Requests, r)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return st, err
	}
	// Days up to today (Bangkok) that have no synced_days row.
	missing, err := s.Pool.Query(ctx, `
SELECT d::date::text FROM generate_series($2::date, LEAST(($2::date + interval '1 month' - interval '1 day')::date,
       (now() AT TIME ZONE 'Asia/Bangkok')::date), '1 day') AS d
WHERE NOT EXISTS (SELECT 1 FROM erp.erp_synced_days y WHERE y.machine_code = $1 AND y.work_date = d::date)
ORDER BY 1`, machine, month+"-01")
	if err != nil {
		return st, err
	}
	defer missing.Close()
	for missing.Next() {
		var d string
		if err := missing.Scan(&d); err != nil {
			return st, err
		}
		st.MissingDays = append(st.MissingDays, d)
	}
	return st, missing.Err()
}

func (s *Store) Machines(ctx context.Context) ([]domain.MachineConfig, error) {
	rows, err := s.Pool.Query(ctx, `
SELECT machine_code, machine_name, process_name, is_active, to_char(shift_start,'HH24:MI'), to_char(shift_end,'HH24:MI'),
       break_min::float8, coalesce(backfill_from::text,''), heartbeat_timeout_sec
FROM core.target_machines ORDER BY machine_code`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []domain.MachineConfig{}
	for rows.Next() {
		var m domain.MachineConfig
		if err := rows.Scan(&m.Code, &m.Name, &m.Process, &m.Active, &m.ShiftStart, &m.ShiftEnd, &m.BreakMin, &m.BackfillFrom, &m.HeartbeatTimeoutSec); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// SaveMachine adds or updates a machine. A changed shift or break moves the
// planned time of its past days, so those days are queued again.
func (s *Store) SaveMachine(ctx context.Context, m domain.MachineConfig) error {
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck // no-op after commit
	var changed bool
	err = tx.QueryRow(ctx, `
WITH old AS (SELECT shift_start, shift_end, break_min FROM core.target_machines WHERE machine_code = $1), up AS (
  INSERT INTO core.target_machines (machine_code, machine_name, process_name, is_active, shift_start, shift_end, break_min, backfill_from, heartbeat_timeout_sec)
  VALUES ($1,$2,$3,$4,$5::time,$6::time,$7::float8,NULLIF($8,'')::date,$9)
  ON CONFLICT (machine_code) DO UPDATE SET machine_name = EXCLUDED.machine_name, process_name = EXCLUDED.process_name,
    is_active = EXCLUDED.is_active, shift_start = EXCLUDED.shift_start, shift_end = EXCLUDED.shift_end,
    break_min = EXCLUDED.break_min, backfill_from = EXCLUDED.backfill_from,
    heartbeat_timeout_sec = EXCLUDED.heartbeat_timeout_sec, updated_at = now()
  RETURNING shift_start, shift_end, break_min)
SELECT EXISTS (SELECT 1 FROM old, up WHERE old.shift_start <> up.shift_start OR old.shift_end <> up.shift_end OR old.break_min <> up.break_min)`,
		m.Code, m.Name, m.Process, m.Active, m.ShiftStart, m.ShiftEnd, m.BreakMin, m.BackfillFrom, m.HeartbeatTimeoutSec).Scan(&changed)
	if err != nil {
		return err
	}
	if changed {
		if _, err := tx.Exec(ctx, `
INSERT INTO oee.recompute_queue (machine_code, production_date, reason)
SELECT machine_code, snapshot_date, 'MACHINE_CONFIG' FROM oee.daily_machine_oee_snapshots
WHERE machine_code = $1 AND snapshot_date >= (now() AT TIME ZONE 'Asia/Bangkok')::date - 400
ON CONFLICT (machine_code, production_date) DO UPDATE SET
  generation = oee.recompute_queue.generation + 1, reason = EXCLUDED.reason, attempts = 0`, m.Code); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

func (s *Store) CalendarDays(ctx context.Context, machine, month string) ([]domain.CalendarDay, error) {
	rows, err := s.Pool.Query(ctx, `
SELECT machine_code, work_date::text, planned_min::float8, ot_min::float8, break_min::float8 FROM core.machine_calendar
WHERE machine_code = $1 AND work_date >= $2::date AND work_date < ($2::date + interval '1 month') ORDER BY work_date`, machine, month+"-01")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []domain.CalendarDay{}
	for rows.Next() {
		var d domain.CalendarDay
		if err := rows.Scan(&d.Machine, &d.Date, &d.PlannedMin, &d.OTMin, &d.BreakMin); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

// SaveCalendar upserts the rows and queues each day, in one transaction.
func (s *Store) SaveCalendar(ctx context.Context, rows []domain.CalendarDay) error {
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck // no-op after commit
	b := &pgx.Batch{}
	for _, r := range rows {
		b.Queue(`
INSERT INTO core.machine_calendar (machine_code, work_date, planned_min, ot_min, break_min)
VALUES ($1,$2::date,$3::float8,$4::float8,$5::float8)
ON CONFLICT (machine_code, work_date) DO UPDATE SET planned_min = EXCLUDED.planned_min, ot_min = EXCLUDED.ot_min, break_min = EXCLUDED.break_min`,
			r.Machine, r.Date, r.PlannedMin, r.OTMin, r.BreakMin)
		b.Queue(markDaySQL, r.Machine, r.Date, "CALENDAR")
	}
	if err := runBatch(ctx, tx, b); err != nil {
		return fmt.Errorf("save calendar: %w", err)
	}
	return tx.Commit(ctx)
}

func (s *Store) PartStandards(ctx context.Context) ([]domain.PartStandard, error) {
	rows, err := s.Pool.Query(ctx, `
SELECT part_no, process_name, machine_code, valid_from::text, std_ct_min::float8 FROM core.part_standards
ORDER BY part_no, process_name, machine_code, valid_from DESC LIMIT 5000`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []domain.PartStandard{}
	for rows.Next() {
		var p domain.PartStandard
		if err := rows.Scan(&p.PartNo, &p.Process, &p.Machine, &p.ValidFrom, &p.StdCTMin); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// SavePartStandards upserts standards and queues every production day of the
// part and process from the date the standard takes effect.
func (s *Store) SavePartStandards(ctx context.Context, rows []domain.PartStandard) error {
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck // no-op after commit
	b := &pgx.Batch{}
	for _, r := range rows {
		b.Queue(`
INSERT INTO core.part_standards (part_no, process_name, machine_code, valid_from, std_ct_min, source)
VALUES ($1,$2,$3,$4::date,$5::float8,'MANUAL')
ON CONFLICT (part_no, process_name, machine_code, valid_from) DO UPDATE SET std_ct_min = EXCLUDED.std_ct_min, source = 'MANUAL'`,
			r.PartNo, r.Process, r.Machine, r.ValidFrom, r.StdCTMin)
		b.Queue(`
INSERT INTO oee.recompute_queue (machine_code, production_date, reason)
SELECT DISTINCT machine_code, production_date, 'STANDARD' FROM oee.production_lots
WHERE part_no = $1 AND process_name = $2 AND production_date >= $3::date AND ($4 = '' OR machine_code = $4)
ON CONFLICT (machine_code, production_date) DO UPDATE SET
  generation = oee.recompute_queue.generation + 1, reason = EXCLUDED.reason, attempts = 0`,
			r.PartNo, r.Process, r.ValidFrom, r.Machine)
	}
	if err := runBatch(ctx, tx, b); err != nil {
		return fmt.Errorf("save part standards: %w", err)
	}
	return tx.Commit(ctx)
}

func (s *Store) Devices(ctx context.Context) ([]domain.Device, error) {
	rows, err := s.Pool.Query(ctx, `SELECT device_key, key_kind, machine_code, coalesce(note,'') FROM iot.machine_id_mapping ORDER BY machine_code, device_key`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []domain.Device{}
	for rows.Next() {
		var d domain.Device
		if err := rows.Scan(&d.Key, &d.Kind, &d.Machine, &d.Note); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

// SaveDevice maps a box to a machine. The worker reloads the mapping every minute.
func (s *Store) SaveDevice(ctx context.Context, d domain.Device) error {
	_, err := s.Pool.Exec(ctx, `
INSERT INTO iot.machine_id_mapping (device_key, key_kind, machine_code, note) VALUES ($1,$2,$3,NULLIF($4,''))
ON CONFLICT (device_key) DO UPDATE SET key_kind = EXCLUDED.key_kind, machine_code = EXCLUDED.machine_code, note = EXCLUDED.note`,
		d.Key, d.Kind, d.Machine, d.Note)
	return err
}

func (s *Store) DeleteDevice(ctx context.Context, key string) error {
	tag, err := s.Pool.Exec(ctx, `DELETE FROM iot.machine_id_mapping WHERE device_key = $1`, key)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return nil
}

func runBatch(ctx context.Context, tx pgx.Tx, b *pgx.Batch) error {
	br := tx.SendBatch(ctx, b)
	for range b.Len() {
		if _, err := br.Exec(); err != nil {
			br.Close()
			return err
		}
	}
	return br.Close()
}
