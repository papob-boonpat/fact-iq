package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"factiq/internal/erp/reconcile"
	"factiq/internal/erp/snapshot"
	"factiq/internal/erp/staging"
)

// ClaimTimeout is how long a claimed recompute task is left alone. A failed
// task keeps its claim, so this is also the retry delay.
const ClaimTimeout = 10 * time.Minute

// MaxAttempts stops a poisoned day from being retried forever; its last_error
// stays in oee.recompute_queue for an operator.
const MaxAttempts = 5

// Snapshots implements snapshot.Store.
type Snapshots struct{ Pool *pgxpool.Pool }

var _ snapshot.Store = Snapshots{}

const (
	upsertMachineSQL = `
INSERT INTO oee.daily_machine_oee_snapshots
  (snapshot_date, machine_code, planned_min, ot_min, break_min, erp_min, run_min, stop_min,
   unknown_min, run_outside_erp_min, total_qty, ideal_min, rated_run_min, unrated_qty,
   feed_qty, good_qty, ng_qty, qc_covered_qty, q_status, telemetry_status,
   session_count, unclosed_count, calc_version, minor_stop_min, breakdown_min, event_break_min, off_min)
VALUES ($1::date,$2,$3::float8,$4::float8,$5::float8,$6::float8,$7::float8,$8::float8,$9::float8,$10::float8,
        $11,$12::float8,$13::float8,$14,$15,$16,$17,$18,$19,$20,$21,$22,$23,
        $24::float8,$25::float8,$26::float8,$27::float8)
ON CONFLICT (snapshot_date, machine_code) DO UPDATE SET
  planned_min = EXCLUDED.planned_min, ot_min = EXCLUDED.ot_min, break_min = EXCLUDED.break_min,
  erp_min = EXCLUDED.erp_min, run_min = EXCLUDED.run_min, stop_min = EXCLUDED.stop_min,
  unknown_min = EXCLUDED.unknown_min, run_outside_erp_min = EXCLUDED.run_outside_erp_min,
  total_qty = EXCLUDED.total_qty, ideal_min = EXCLUDED.ideal_min,
  rated_run_min = EXCLUDED.rated_run_min, unrated_qty = EXCLUDED.unrated_qty,
  feed_qty = EXCLUDED.feed_qty, good_qty = EXCLUDED.good_qty, ng_qty = EXCLUDED.ng_qty,
  qc_covered_qty = EXCLUDED.qc_covered_qty, q_status = EXCLUDED.q_status,
  telemetry_status = EXCLUDED.telemetry_status, session_count = EXCLUDED.session_count,
  unclosed_count = EXCLUDED.unclosed_count, calc_version = EXCLUDED.calc_version,
  minor_stop_min = EXCLUDED.minor_stop_min, breakdown_min = EXCLUDED.breakdown_min,
  event_break_min = EXCLUDED.event_break_min, off_min = EXCLUDED.off_min,
  computed_at = now()`

	deleteOperatorsSQL = `DELETE FROM oee.daily_operator_snapshots WHERE snapshot_date = $1::date AND machine_code = $2`

	insertOperatorSQL = `
INSERT INTO oee.daily_operator_snapshots
  (snapshot_date, employee_id, part_no, process_name, machine_code, employee_name,
   session_count, lot_count, work_min, rated_work_min, total_qty, rated_qty, ideal_min,
   solo_lot_count, solo_feed_qty, solo_ng_qty,
   shared_lot_count, shared_est_feed_qty, shared_est_ng_qty, pending_qc_qty, calc_version)
VALUES ($1::date,$2,$3,$4,$5,NULLIF($6,''),$7,$8,$9::float8,$10::float8,$11,$12,$13::float8,
        $14,$15::float8,$16::float8,$17,$18::float8,$19::float8,$20,$21)`

	calendarSQL = `
SELECT m.shift_start, m.shift_end, m.break_min::float8,
       c.planned_min::float8, c.ot_min::float8, c.break_min::float8
FROM core.target_machines m
LEFT JOIN core.machine_calendar c ON c.machine_code = m.machine_code AND c.work_date = $2::date
WHERE m.machine_code = $1`

	claimSQL = `
WITH c AS (
  SELECT machine_code, production_date FROM oee.recompute_queue
  WHERE attempts < $2 AND (claimed_at IS NULL OR claimed_at < now() - make_interval(secs => $3))
  ORDER BY enqueued_at LIMIT $1
  FOR UPDATE SKIP LOCKED)
UPDATE oee.recompute_queue q
SET claimed_at = now(), attempts = q.attempts + 1
FROM c WHERE q.machine_code = c.machine_code AND q.production_date = c.production_date
RETURNING q.machine_code, q.production_date::text, q.generation`

	doneSQL = `
DELETE FROM oee.recompute_queue WHERE machine_code = $1 AND production_date = $2::date AND generation = $3`

	failSQL = `
UPDATE oee.recompute_queue SET last_error = left($4, 500)
WHERE machine_code = $1 AND production_date = $2::date AND generation = $3`
)

// Replace upserts the machine row and swaps all operator rows of the day in one
// transaction, so sessions that disappeared leave nothing behind.
func (s Snapshots) Replace(ctx context.Context, m snapshot.MachineDay, ops []snapshot.Operator) error {
	day, err := time.ParseInLocation(time.DateOnly, m.Day.Date, reconcile.Bangkok)
	if err != nil {
		return fmt.Errorf("machine day %q: %w", m.Day.Date, err)
	}
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck // no-op after commit

	t := m.Timeline
	if _, err := tx.Exec(ctx, upsertMachineSQL, day, m.Day.MachineCode,
		m.Calendar.PlannedMin, m.Calendar.OTMin, m.Calendar.BreakMin,
		t.ERPMin, t.RunMin, t.StopMin, t.UnknownMin, t.RunOutsideERPMin,
		m.TotalQty, m.IdealMin, m.RatedRunMin, m.UnratedQty,
		m.FeedQty, m.GoodQty, m.NGQty, m.QCCoveredQty, string(m.QCState), string(m.Telemetry),
		m.SessionCount, m.UnclosedCount, snapshot.CalcVersion,
		t.MinorStopMin, t.BreakdownMin, t.BreakMin, t.OffMin); err != nil {
		return fmt.Errorf("upsert machine snapshot: %w", err)
	}
	if _, err := tx.Exec(ctx, deleteOperatorsSQL, day, m.Day.MachineCode); err != nil {
		return fmt.Errorf("replace operator snapshots: %w", err)
	}
	for _, o := range ops {
		if _, err := tx.Exec(ctx, insertOperatorSQL, day, o.Key.EmployeeID, o.Key.PartNo, o.Key.ProcessName,
			o.Key.MachineCode, o.EmployeeName, o.SessionCount, o.LotCount, o.WorkMin, o.RatedWorkMin,
			o.TotalQty, o.RatedQty, o.IdealMin,
			o.Solo.LotCount, o.Solo.FeedQty, o.Solo.NGQty,
			o.SharedEstimate.LotCount, o.SharedEstimate.FeedQty, o.SharedEstimate.NGQty,
			o.PendingQCQty, snapshot.CalcVersion); err != nil {
			return fmt.Errorf("insert operator snapshot %s: %w", o.Key.EmployeeID, err)
		}
	}
	return tx.Commit(ctx)
}

// Calendars implements snapshot.Calendars.
type Calendars struct{ Pool *pgxpool.Pool }

var _ snapshot.Calendars = Calendars{}

// Calendar returns the planned time of a machine day: the machine_calendar row,
// else the machine's shift template. A day with no session time has none.
// Overtime defaults to ERP session time beyond the planned net time, which is an
// approximation until the owner confirms how OT is measured.
func (c Calendars) Calendar(ctx context.Context, day staging.MachineDay, tl reconcile.Timeline) (snapshot.Calendar, error) {
	d, err := time.ParseInLocation(time.DateOnly, day.Date, reconcile.Bangkok)
	if err != nil {
		return snapshot.Calendar{}, fmt.Errorf("machine day %q: %w", day.Date, err)
	}
	var shiftStart, shiftEnd pgtype.Time
	var breakMin float64
	var calPlanned, calOT, calBreak *float64
	if err := c.Pool.QueryRow(ctx, calendarSQL, day.MachineCode, d).
		Scan(&shiftStart, &shiftEnd, &breakMin, &calPlanned, &calOT, &calBreak); err != nil {
		return snapshot.Calendar{}, fmt.Errorf("load calendar of %s: %w", day.MachineCode, err)
	}

	var cal snapshot.Calendar
	switch {
	case calPlanned != nil:
		cal.PlannedMin = *calPlanned
		if calBreak != nil {
			cal.BreakMin = *calBreak
		}
	case tl.ERPMin > 0 || tl.RunOutsideERPMin > 0:
		shiftLen := float64(shiftEnd.Microseconds-shiftStart.Microseconds) / float64(time.Minute/time.Microsecond)
		cal.PlannedMin = max(0, shiftLen-breakMin)
		cal.BreakMin = breakMin
	}
	if calOT != nil {
		cal.OTMin = *calOT
	} else if cal.PlannedMin > 0 {
		cal.OTMin = max(0, tl.ERPMin-cal.PlannedMin)
	}
	return cal, nil
}

// Queue implements snapshot.Queue over oee.recompute_queue.
type Queue struct{ Pool *pgxpool.Pool }

var _ snapshot.Queue = Queue{}

func (q Queue) Claim(ctx context.Context, limit int) ([]snapshot.Task, error) {
	rows, err := q.Pool.Query(ctx, claimSQL, limit, MaxAttempts, ClaimTimeout.Seconds())
	if err != nil {
		return nil, fmt.Errorf("claim recompute tasks: %w", err)
	}
	defer rows.Close()
	var out []snapshot.Task
	for rows.Next() {
		var t snapshot.Task
		if err := rows.Scan(&t.Day.MachineCode, &t.Day.Date, &t.Generation); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// Done removes the entry only if no newer mark arrived while it was processed.
func (q Queue) Done(ctx context.Context, t snapshot.Task) error {
	_, err := q.Pool.Exec(ctx, doneSQL, t.Day.MachineCode, t.Day.Date, t.Generation)
	return err
}

func (q Queue) Fail(ctx context.Context, t snapshot.Task, cause error) error {
	_, err := q.Pool.Exec(ctx, failSQL, t.Day.MachineCode, t.Day.Date, t.Generation, cause.Error())
	return err
}
