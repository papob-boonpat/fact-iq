// Package postgres holds the pgx implementations of the Layer 2 and Layer 3
// ports. Every statement names its schema; nothing relies on search_path.
package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"factiq/internal/erp/reconcile"
	"factiq/internal/erp/staging"
)

// Reconcile implements reconcile.Store.
type Reconcile struct{ Pool *pgxpool.Pool }

var _ reconcile.Store = Reconcile{}

const (
	loadSessionsSQL = `
SELECT erp_row_id, coalesce(lot_no,''), coalesce(part_no,''), coalesce(process_name,''),
       coalesce(machine_code,''), coalesce(employee_id,''), coalesce(employee_name,''),
       started_at, ended_at, finish_qty, note
FROM erp.erp_raw_work_sessions
WHERE machine_code = $1 AND NOT is_deleted AND started_at IS NOT NULL
  AND started_date BETWEEN $2::date - 1 AND $2::date + 1
ORDER BY started_at, erp_row_id`

	loadLotSessionsSQL = `
SELECT erp_row_id, coalesce(lot_no,''), coalesce(part_no,''), coalesce(process_name,''),
       coalesce(machine_code,''), coalesce(employee_id,''), coalesce(employee_name,''),
       started_at, ended_at, finish_qty, note
FROM erp.erp_raw_work_sessions
WHERE lot_no = ANY($1) AND NOT is_deleted AND started_at IS NOT NULL
ORDER BY started_at, erp_row_id`

	loadPlansSQL = `
SELECT erp_row_id, job_no, plan_date, coalesce(machine_code,''), coalesce(part_no,''),
       coalesce(process_name,''), planned_qty, std_ct_min::float8
FROM erp.erp_raw_daily_plans
WHERE job_no = ANY($1) AND NOT is_deleted`

	loadStandardsSQL = `
SELECT part_no, process_name, machine_code, valid_from::text, std_ct_min::float8
FROM core.part_standards
WHERE part_no = ANY($1) AND valid_from <= $2::date`

	// Intervals are split at Bangkok midnight, so one day either side bounds
	// the scan for the hypertable.
	loadStatesSQL = `
SELECT started_at, ended_at, state
FROM iot.machine_state_intervals
WHERE machine_code = $1 AND started_at >= $2 AND started_at < $3
ORDER BY started_at`

	readQualitySQL = `
SELECT lot_no, part_no, process_name, q_status, feed_qty, ng_qty, defect_rows, main_defect,
       feed_conflict, ng_incomplete, ng_over_feed
FROM oee.lot_quality_summaries WHERE lot_no = ANY($1)`

	upsertIssueSQL = `
INSERT INTO oee.a01_audit_issues AS t
  (issue_type, source_table, erp_row_id, related_row_ids, lot_no, machine_code,
   employee_id, employee_name, started_at, detail)
VALUES ($1,$2,$3,$4,NULLIF($5,''),NULLIF($6,''),NULLIF($7,''),NULLIF($8,''),$9,$10)
ON CONFLICT (issue_type, source_table, erp_row_id) DO UPDATE SET
  related_row_ids = EXCLUDED.related_row_ids, lot_no = EXCLUDED.lot_no,
  machine_code = EXCLUDED.machine_code, employee_id = EXCLUDED.employee_id,
  employee_name = EXCLUDED.employee_name, started_at = EXCLUDED.started_at,
  detail = EXCLUDED.detail, status = 'OPEN', resolved_at = NULL,
  last_detected_at = now()`

	// Rows of this day's scope that this run did not detect again. now() is the
	// transaction start, equal to the last_detected_at of every row just upserted.
	resolveIssuesSQL = `
UPDATE oee.a01_audit_issues
SET status = 'RESOLVED', resolved_at = now()
WHERE status = 'OPEN' AND last_detected_at < now() AND (
      (source_table = 'erp_raw_work_sessions' AND machine_code = $1
        AND (started_at AT TIME ZONE 'Asia/Bangkok')::date = $2::date)
   OR (source_table = 'erp_raw_daily_plans' AND lot_no = ANY($3)))`

	deleteLotsSQL = `DELETE FROM oee.production_lots WHERE production_date = $1::date AND machine_code = $2`

	insertLotSQL = `
INSERT INTO oee.production_lots
  (production_date, machine_code, lot_no, part_no, process_name, first_started_at, last_ended_at,
   session_count, unclosed_count, operator_count, planned_qty, plan_status, finish_qty,
   erp_min, run_min, rated_run_min, std_ct_min, ideal_min, q_status, qc_share, feed_qty, ng_qty)
VALUES ($1::date,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,
        $14::float8,$15::float8,$16::float8,$17::float8,$18::float8,$19,$20::float8,$21,$22)`

	insertContributionSQL = `
INSERT INTO oee.lot_operator_contributions
  (production_date, machine_code, lot_no, part_no, process_name, employee_id, session_count,
   work_min, rated_work_min, finish_qty, rated_qty, ideal_min, is_solo_lot, qc_share,
   alloc_feed_qty, alloc_ng_qty)
VALUES ($1::date,$2,$3,$4,$5,$6,$7,$8::float8,$9::float8,$10,$11,$12::float8,$13,
        $14::float8,$15::float8,$16::float8)`
)

func dayWindow(day staging.MachineDay) (start, end time.Time, err error) {
	start, err = time.ParseInLocation(time.DateOnly, day.Date, reconcile.Bangkok)
	if err != nil {
		return start, end, fmt.Errorf("machine day %q: %w", day.Date, err)
	}
	return start, start.AddDate(0, 0, 1), nil
}

func scanSessions(rows pgx.Rows) ([]reconcile.Session, error) {
	defer rows.Close()
	var out []reconcile.Session
	for rows.Next() {
		var s reconcile.Session
		if err := rows.Scan(&s.RowID, &s.Key.LotNo, &s.Key.PartNo, &s.Key.ProcessName, &s.MachineCode,
			&s.EmployeeID, &s.EmployeeName, &s.StartedAt, &s.EndedAt, &s.FinishQty, &s.Note); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

// Load reads what one machine day needs: its sessions and their neighbours,
// every session of the lots involved, the plans, standards and machine states.
func (r Reconcile) Load(ctx context.Context, day staging.MachineDay) (reconcile.Input, error) {
	in := reconcile.Input{Day: day}
	start, end, err := dayWindow(day)
	if err != nil {
		return in, err
	}

	rows, err := r.Pool.Query(ctx, loadSessionsSQL, day.MachineCode, start)
	if err != nil {
		return in, fmt.Errorf("load sessions: %w", err)
	}
	if in.MachineSessions, err = scanSessions(rows); err != nil {
		return in, fmt.Errorf("load sessions: %w", err)
	}

	if lots := lotNumbers(in.MachineSessions); len(lots) > 0 {
		rows, err = r.Pool.Query(ctx, loadLotSessionsSQL, lots)
		if err != nil {
			return in, fmt.Errorf("load lot sessions: %w", err)
		}
		if in.LotSessions, err = scanSessions(rows); err != nil {
			return in, fmt.Errorf("load lot sessions: %w", err)
		}

		prows, err := r.Pool.Query(ctx, loadPlansSQL, lots)
		if err != nil {
			return in, fmt.Errorf("load plans: %w", err)
		}
		for prows.Next() {
			var p reconcile.Plan
			if err := prows.Scan(&p.RowID, &p.JobNo, &p.PlanDate, &p.MachineCode, &p.PartNo,
				&p.ProcessName, &p.PlannedQty, &p.StdCTMin); err != nil {
				prows.Close()
				return in, fmt.Errorf("load plans: %w", err)
			}
			in.Plans = append(in.Plans, p)
		}
		prows.Close()
		if err := prows.Err(); err != nil {
			return in, fmt.Errorf("load plans: %w", err)
		}
	}

	if parts := partNumbers(in.LotSessions); len(parts) > 0 {
		srows, err := r.Pool.Query(ctx, loadStandardsSQL, parts, start)
		if err != nil {
			return in, fmt.Errorf("load standards: %w", err)
		}
		for srows.Next() {
			var s reconcile.PartStandard
			if err := srows.Scan(&s.PartNo, &s.ProcessName, &s.MachineCode, &s.ValidFrom, &s.StdCTMin); err != nil {
				srows.Close()
				return in, fmt.Errorf("load standards: %w", err)
			}
			in.PartStandards = append(in.PartStandards, s)
		}
		srows.Close()
		if err := srows.Err(); err != nil {
			return in, fmt.Errorf("load standards: %w", err)
		}
	}

	trows, err := r.Pool.Query(ctx, loadStatesSQL, day.MachineCode, start.AddDate(0, 0, -1), end.AddDate(0, 0, 1))
	if err != nil {
		return in, fmt.Errorf("load machine states: %w", err)
	}
	defer trows.Close()
	for trows.Next() {
		var s reconcile.StateInterval
		if err := trows.Scan(&s.Start, &s.End, &s.State); err != nil {
			return in, fmt.Errorf("load machine states: %w", err)
		}
		in.States = append(in.States, s)
	}
	return in, trows.Err()
}

// RefreshQuality rewrites lot_quality_summaries of the lots from Layer 1, then
// drops groups that no longer exist. Both statements share one transaction, so
// now() is the same in the upsert's computed_at and the stale check.
func (r Reconcile) RefreshQuality(ctx context.Context, now time.Time, lotNos []string) ([]reconcile.LotQuality, error) {
	if len(lotNos) == 0 {
		return nil, nil
	}
	cutoff := now.Add(-reconcile.PendingLookback).In(reconcile.Bangkok)
	cutoff = time.Date(cutoff.Year(), cutoff.Month(), cutoff.Day(), 0, 0, 0, 0, reconcile.Bangkok)

	tx, err := r.Pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck // no-op after commit
	if _, err := tx.Exec(ctx, reconcile.UpsertLotQualitySQL, lotNos, cutoff); err != nil {
		return nil, fmt.Errorf("upsert lot quality: %w", err)
	}
	if _, err := tx.Exec(ctx, reconcile.DeleteStaleLotQualitySQL, lotNos); err != nil {
		return nil, fmt.Errorf("delete stale lot quality: %w", err)
	}
	rows, err := tx.Query(ctx, readQualitySQL, lotNos)
	if err != nil {
		return nil, err
	}
	var out []reconcile.LotQuality
	for rows.Next() {
		var q reconcile.LotQuality
		var state string
		if err := rows.Scan(&q.Key.LotNo, &q.Key.PartNo, &q.Key.ProcessName, &state, &q.FeedQty, &q.NGQty,
			&q.DefectRows, &q.MainDefect, &q.FeedConflict, &q.NGIncomplete, &q.NGOverFeed); err != nil {
			rows.Close()
			return nil, err
		}
		q.State = reconcile.QCState(state)
		out = append(out, q)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, tx.Commit(ctx)
}

// Save writes one machine day: issues (resolving those no longer found), and the
// production lots with their operator contributions.
func (r Reconcile) Save(ctx context.Context, res reconcile.Result) error {
	start, _, err := dayWindow(res.Day)
	if err != nil {
		return err
	}
	tx, err := r.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck // no-op after commit

	for _, is := range res.Issues {
		related := is.RelatedRowIDs
		if related == nil {
			related = []string{}
		}
		if _, err := tx.Exec(ctx, upsertIssueSQL, string(is.Type), is.SourceTable, is.RowID, related,
			is.LotNo, is.MachineCode, is.EmployeeID, is.EmployeeName, is.StartedAt, is.Detail); err != nil {
			return fmt.Errorf("upsert issue %s: %w", is.RowID, err)
		}
	}
	lots := make([]string, 0, len(res.Lots))
	for _, l := range res.Lots {
		lots = append(lots, l.Key.LotNo)
	}
	if _, err := tx.Exec(ctx, resolveIssuesSQL, res.Day.MachineCode, start, lots); err != nil {
		return fmt.Errorf("resolve issues: %w", err)
	}

	if _, err := tx.Exec(ctx, deleteLotsSQL, start, res.Day.MachineCode); err != nil {
		return fmt.Errorf("replace production lots: %w", err)
	}
	for _, l := range res.Lots {
		if _, err := tx.Exec(ctx, insertLotSQL, start, l.MachineCode, l.Key.LotNo, l.Key.PartNo, l.Key.ProcessName,
			l.FirstStartedAt, l.LastEndedAt, l.SessionCount, l.UnclosedCount, len(l.Operators),
			l.PlannedQty, l.PlanStatus, l.FinishQty, l.Time.ERPMin, l.Time.RunMin, l.RatedRunMin,
			l.StdCTMin, l.IdealMin, string(l.State), l.QCShare, l.FeedQty, l.NGQty); err != nil {
			return fmt.Errorf("insert production lot %s: %w", l.Key.LotNo, err)
		}
		for _, op := range l.Operators {
			if _, err := tx.Exec(ctx, insertContributionSQL, start, l.MachineCode, l.Key.LotNo, l.Key.PartNo,
				l.Key.ProcessName, op.EmployeeID, op.SessionCount, op.WorkMin, op.RatedWorkMin,
				op.FinishQty, op.RatedQty, op.IdealMin, op.Solo, op.QCShare, op.AllocFeedQty, op.AllocNGQty); err != nil {
				return fmt.Errorf("insert contribution %s/%s: %w", l.Key.LotNo, op.EmployeeID, err)
			}
		}
	}
	return tx.Commit(ctx)
}

func lotNumbers(sessions []reconcile.Session) []string {
	seen := map[string]bool{}
	var out []string
	for _, s := range sessions {
		if n := s.Key.LotNo; n != "" && !seen[n] {
			seen[n] = true
			out = append(out, n)
		}
	}
	return out
}

func partNumbers(sessions []reconcile.Session) []string {
	seen := map[string]bool{}
	var out []string
	for _, s := range sessions {
		if n := s.Key.PartNo; n != "" && !seen[n] {
			seen[n] = true
			out = append(out, n)
		}
	}
	return out
}
