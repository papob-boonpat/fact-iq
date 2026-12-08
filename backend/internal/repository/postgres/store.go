// Package postgres is the PostgreSQL implementation of the machine, operator and
// quality repositories. It reads the Layer 2 and Layer 3 tables that
// internal/erp fills; it never writes. Accounts are not stored here.
package postgres

import (
	"context"
	"fmt"
	"math"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"factiq/internal/domain"
	"factiq/internal/erp/reconcile"
	"factiq/internal/service"
)

// Store reads from the pool. It is safe for concurrent use.
type Store struct {
	Pool *pgxpool.Pool
	// Preferred lists machine codes that come first, in this order; the first
	// is the default machine. The rest follow alphabetically.
	Preferred []string
}

var (
	_ service.MachineRepository  = (*Store)(nil)
	_ service.OperatorRepository = (*Store)(nil)
	_ service.QualityRepository  = (*Store)(nil)
)

func New(pool *pgxpool.Pool, preferred []string) *Store {
	return &Store{Pool: pool, Preferred: preferred}
}

const (
	// listLimit bounds the row lists the screens and exports show.
	listLimit = 500
	// timelineDays is how many recent days the detail view offers.
	timelineDays = 60
	// paretoDays is the look-back of the stop-reason ranking.
	paretoDays = 90
)

var thaiMonths = [...]string{"ม.ค.", "ก.พ.", "มี.ค.", "เม.ย.", "พ.ค.", "มิ.ย.", "ก.ค.", "ส.ค.", "ก.ย.", "ต.ค.", "พ.ย.", "ธ.ค."}

func monthShort(month string) string {
	t, err := time.Parse("2006-01", month)
	if err != nil {
		return month
	}
	return thaiMonths[t.Month()-1]
}

func round1(v float64) float64 { return math.Round(v*10) / 10 }
func round2(v float64) float64 { return math.Round(v*100) / 100 }

// pct is good/feed as a percentage, nil without inspected pieces.
func pct(good, feed float64) *float64 {
	if feed <= 0 {
		return nil
	}
	v := round2(good / feed * 100)
	return &v
}

// ---------------------------------------------------------------- machines

func (s *Store) MachineCodes(ctx context.Context) ([]string, error) {
	rows, err := s.Pool.Query(ctx, `
SELECT machine_code FROM core.target_machines WHERE is_active
ORDER BY coalesce(array_position($1::text[], machine_code), 2147483647), machine_code`, s.Preferred)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

func (s *Store) Machine(ctx context.Context, code string) (domain.MachineInfo, error) {
	info := domain.MachineInfo{Code: code}
	err := s.Pool.QueryRow(ctx, `
SELECT m.machine_name, m.process_name,
       coalesce('ERP ' || min(w.started_date)::text || ' → ' || max(w.started_date)::text, 'ยังไม่มีข้อมูล ERP')
FROM core.target_machines m
LEFT JOIN erp.erp_raw_work_sessions w ON w.machine_code = m.machine_code AND NOT w.is_deleted
WHERE m.machine_code = $1
GROUP BY m.machine_name, m.process_name`, code).Scan(&info.Name, &info.Process, &info.DateRange)
	if err == pgx.ErrNoRows {
		return info, domain.ErrNotFound
	}
	return info, err
}

// DailyRecords maps the stored snapshots to the inputs of internal/oee. A day
// without telemetry contributes no time to A and P, and only a COMPLETE day
// offers a Q result.
func (s *Store) DailyRecords(ctx context.Context, code string) ([]domain.DailyRecord, error) {
	rows, err := s.Pool.Query(ctx, `
SELECT snapshot_date::text, to_char(snapshot_date, 'YYYY-MM'),
       planned_min::float8, ot_min::float8, erp_min::float8, run_min::float8, stop_min::float8,
       minor_stop_min::float8, breakdown_min::float8, event_break_min::float8,
       total_qty, ideal_min::float8, rated_run_min::float8, feed_qty, ng_qty, qc_covered_qty, q_status, telemetry_status
FROM oee.daily_machine_oee_snapshots
WHERE machine_code = $1 ORDER BY snapshot_date`, code)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []domain.DailyRecord{}
	for rows.Next() {
		var r domain.DailyRecord
		var planned, ot, erpMin, run, stop, minor, down, evBreak, ideal, rated float64
		var qty, coveredQty int64
		var feed, ng *int64
		var qState, telemetry string
		if err := rows.Scan(&r.Date, &r.Month, &planned, &ot, &erpMin, &run, &stop, &minor, &down, &evBreak, &qty, &ideal, &rated,
			&feed, &ng, &coveredQty, &qState, &telemetry); err != nil {
			return nil, err
		}
		covered := int(coveredQty)
		r.QCCoveredQty = &covered
		r.MCCode, r.Qty, r.QStatus = code, int(qty), domain.QCStatusPending
		r.MonthLabel = fmt.Sprintf("%s %s", monthShort(r.Month), r.Month[:4])
		if telemetry != "NONE" {
			r.PlannedMin, r.OTMin, r.ERPMin, r.RunMin, r.StopMin, r.IdealMin = planned, ot, erpMin, run, stop, ideal
			r.MinorStopMin, r.BreakdownMin, r.EventBreakMin = minor, down, evBreak
			r.RatedRunMin = &rated
		}
		switch qState {
		case "COMPLETE":
			if feed != nil && ng != nil {
				r.QStatus, r.QCReadyQty, r.DefectQty = domain.QCStatusComplete, int(*feed), int(*ng)
			}
		case "OUT_OF_RANGE":
			r.QStatus = domain.QCStatusOutOfRange
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// TimelineDates offers the recent days that have session time or output.
func (s *Store) TimelineDates(ctx context.Context, code string) ([]string, error) {
	rows, err := s.Pool.Query(ctx, `
SELECT snapshot_date::text FROM oee.daily_machine_oee_snapshots
WHERE machine_code = $1 AND (erp_min > 0 OR total_qty > 0)
ORDER BY snapshot_date DESC LIMIT $2`, code, timelineDays)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

func minuteOfDay(t, dayStart time.Time) int { return int(t.Sub(dayStart).Minutes()) }

func clock(min int) string { return fmt.Sprintf("%02d:%02d", min/60, min%60) }

func dayBounds(date string) (time.Time, time.Time, error) {
	start, err := time.ParseInLocation(time.DateOnly, date, reconcile.Bangkok)
	if err != nil {
		return start, start, &domain.InputError{Field: "date", Message: "รูปแบบวันที่ไม่ถูกต้อง ต้องเป็น YYYY-MM-DD"}
	}
	return start, start.AddDate(0, 0, 1), nil
}

// Timeline pairs the machine state bars with the ERP session bars of one day,
// both clipped to the Bangkok day.
func (s *Store) Timeline(ctx context.Context, code, date string) (domain.DayTimeline, error) {
	tl := domain.DayTimeline{MachineRow: []domain.GanttSegment{}, ERPRow: []domain.GanttSegment{}}
	start, end, err := dayBounds(date)
	if err != nil {
		return tl, err
	}

	rows, err := s.Pool.Query(ctx, `
SELECT started_at, ended_at, state, coalesce(reason_code, ''), coalesce(lot_id, '')
FROM iot.machine_state_intervals
WHERE machine_code = $1 AND started_at >= $2 AND started_at < $3 AND ended_at > $4
ORDER BY started_at`, code, start.AddDate(0, 0, -1), end, start)
	if err != nil {
		return tl, err
	}
	for rows.Next() {
		var a, b time.Time
		var state, reason, lot string
		if err := rows.Scan(&a, &b, &state, &reason, &lot); err != nil {
			rows.Close()
			return tl, err
		}
		if seg, ok := segment(a, b, start, end); ok {
			// The API keeps its three bands: run, stop and rest (grey).
			switch state {
			case "RUN":
				seg.State, seg.Label = domain.SegmentRun, "เดินเครื่อง"
			case "STOP", "IDLE", "MINOR_STOP", "BREAKDOWN":
				seg.State = domain.SegmentStop
				seg.Label = stopLabel(state, reason)
			case "PLANNED_BREAK":
				seg.State, seg.Label = domain.SegmentRest, "พักตามแผน"
			case "OFF":
				seg.State, seg.Label = domain.SegmentRest, "ปิดเครื่อง"
			default:
				seg.State, seg.Label = domain.SegmentRest, "ไม่มีข้อมูลสถานะเครื่อง"
			}
			if lot != "" {
				seg.Label += " · ล็อต " + lot
			}
			tl.MachineRow = append(tl.MachineRow, seg)
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return tl, err
	}

	srows, err := s.Pool.Query(ctx, `
SELECT started_at, ended_at, coalesce(lot_no, ''), coalesce(finish_qty, 0)
FROM erp.erp_raw_work_sessions
WHERE machine_code = $1 AND NOT is_deleted AND started_date = $2::date AND ended_at IS NOT NULL
ORDER BY started_at`, code, start)
	if err != nil {
		return tl, err
	}
	defer srows.Close()
	for srows.Next() {
		var a, b time.Time
		var lot string
		var qty int64
		if err := srows.Scan(&a, &b, &lot, &qty); err != nil {
			return tl, err
		}
		if seg, ok := segment(a, b, start, end); ok {
			seg.State, seg.Label = domain.SegmentERP, fmt.Sprintf("%s (%d ชิ้น)", lot, qty)
			tl.ERPRow = append(tl.ERPRow, seg)
		}
	}
	return tl, srows.Err()
}

// stopLabel names a stop band. A breakdown with no cause says so; it is never
// blamed on anyone.
func stopLabel(state, cause string) string {
	name := map[string]string{"IDLE": "เปิดเครื่องแต่ไม่เดิน", "MINOR_STOP": "หยุดสั้น", "BREAKDOWN": "เครื่องเสีย"}[state]
	if name == "" {
		name = "หยุดเครื่อง"
	}
	if state == "BREAKDOWN" || state == "MINOR_STOP" {
		if cause == "" {
			return name + " · ไม่ระบุสาเหตุ"
		}
		return name + " · " + cause
	}
	return name
}

// segment clips [a, b) to the day and expresses it in minutes from midnight.
func segment(a, b, dayStart, dayEnd time.Time) (domain.GanttSegment, bool) {
	if a.Before(dayStart) {
		a = dayStart
	}
	if b.After(dayEnd) {
		b = dayEnd
	}
	lo, hi := minuteOfDay(a.In(reconcile.Bangkok), dayStart), minuteOfDay(b.In(reconcile.Bangkok), dayStart)
	if hi <= lo {
		return domain.GanttSegment{}, false
	}
	return domain.GanttSegment{StartMin: lo, EndMin: hi, StartStr: clock(lo), EndStr: clock(hi)}, true
}

func (s *Store) ERPScans(ctx context.Context, code, date string) ([]domain.ERPScanRow, error) {
	start, _, err := dayBounds(date)
	if err != nil {
		return nil, err
	}
	rows, err := s.Pool.Query(ctx, `
SELECT started_at, ended_at, coalesce(employee_name, employee_id, ''), coalesce(lot_no, ''),
       coalesce(finish_qty, 0), concat_ws(' · ', nullif(part_no, ''), nullif(note, ''))
FROM erp.erp_raw_work_sessions
WHERE machine_code = $1 AND NOT is_deleted AND started_date = $2::date
ORDER BY started_at`, code, start)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []domain.ERPScanRow{}
	for rows.Next() {
		var a time.Time
		var b *time.Time
		var r domain.ERPScanRow
		var qty int64
		if err := rows.Scan(&a, &b, &r.Operator, &r.Lot, &qty, &r.Note); err != nil {
			return nil, err
		}
		r.Qty = int(qty)
		r.TimeRange = a.In(reconcile.Bangkok).Format("15:04") + " - ?"
		if b != nil {
			r.TimeRange = a.In(reconcile.Bangkok).Format("15:04") + " - " + b.In(reconcile.Bangkok).Format("15:04")
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// ParetoReasons ranks the stop reasons of the last paretoDays days.
func (s *Store) ParetoReasons(ctx context.Context, code string) ([]domain.ParetoReason, error) {
	rows, err := s.Pool.Query(ctx, `
SELECT coalesce(nullif(reason_code, ''), 'ไม่ระบุสาเหตุ'),
       round(sum(extract(epoch FROM (ended_at - started_at)) / 60))::int
FROM iot.machine_state_intervals
WHERE machine_code = $1 AND state IN ('STOP','MINOR_STOP','BREAKDOWN') AND started_at >= $2
GROUP BY 1 ORDER BY 2 DESC, 1 LIMIT 5`, code, time.Now().AddDate(0, 0, -paretoDays))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []domain.ParetoReason{}
	for rows.Next() {
		p := domain.ParetoReason{DataSource: domain.SourceReal}
		if err := rows.Scan(&p.Reason, &p.Minutes); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// MonthlyComparison compares ERP session time with machine run time, leaving
// out the days that have no telemetry.
func (s *Store) MonthlyComparison(ctx context.Context, code string) ([]domain.M03MonthlyRow, error) {
	rows, err := s.Pool.Query(ctx, `
SELECT to_char(snapshot_date, 'YYYY-MM'), sum(erp_min)::float8, sum(run_min)::float8
FROM oee.daily_machine_oee_snapshots
WHERE machine_code = $1 AND telemetry_status <> 'NONE'
GROUP BY 1 ORDER BY 1`, code)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []domain.M03MonthlyRow{}
	for rows.Next() {
		var m domain.M03MonthlyRow
		var erpMin, run float64
		if err := rows.Scan(&m.Month, &erpMin, &run); err != nil {
			return nil, err
		}
		m.ShortLabel = monthShort(m.Month)
		m.MonthLabel = m.ShortLabel + " " + m.Month[:4]
		m.ERPMin, m.RunMin = int(math.Round(erpMin)), int(math.Round(run))
		m.LostMin = m.ERPMin - m.RunMin
		if m.ERPMin > 0 {
			m.DiffPct = round1(float64(m.LostMin) / float64(m.ERPMin) * 100)
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// --------------------------------------------------------------- operators

// Operators sums the daily operator snapshots per operator, part and machine.
// Mode (A) quality uses single-operator lots; mode (B) adds the estimated share
// of shared lots. Lot counts are distinct lots, not a sum of daily counts.
func (s *Store) Operators(ctx context.Context, code string) ([]domain.OperatorRecord, error) {
	// Distinct lots per row, from the contributions: a lot that spans several
	// days counts once. Solo and shared count only lots that have a QC result.
	type lotCounts struct{ all, solo, shared int }
	lots := map[[4]string]lotCounts{}
	lrows, err := s.Pool.Query(ctx, `
SELECT employee_id, part_no, process_name, machine_code,
       count(DISTINCT lot_no),
       count(DISTINCT lot_no) FILTER (WHERE alloc_feed_qty IS NOT NULL AND is_solo_lot),
       count(DISTINCT lot_no) FILTER (WHERE alloc_feed_qty IS NOT NULL AND NOT is_solo_lot)
FROM oee.lot_operator_contributions
WHERE $1 = '' OR machine_code = $1
GROUP BY 1, 2, 3, 4`, code)
	if err != nil {
		return nil, err
	}
	for lrows.Next() {
		var k [4]string
		var c lotCounts
		if err := lrows.Scan(&k[0], &k[1], &k[2], &k[3], &c.all, &c.solo, &c.shared); err != nil {
			lrows.Close()
			return nil, err
		}
		lots[k] = c
	}
	lrows.Close()
	if err := lrows.Err(); err != nil {
		return nil, err
	}

	rows, err := s.Pool.Query(ctx, `
SELECT employee_id, coalesce(max(employee_name), employee_id), part_no, process_name, machine_code,
       sum(session_count), sum(work_min)::float8, sum(rated_work_min)::float8, sum(total_qty),
       sum(ideal_min)::float8,
       coalesce(sum(solo_feed_qty), 0)::float8, coalesce(sum(solo_ng_qty), 0)::float8,
       coalesce(sum(shared_est_feed_qty), 0)::float8, coalesce(sum(shared_est_ng_qty), 0)::float8
FROM oee.daily_operator_snapshots
WHERE $1 = '' OR machine_code = $1
GROUP BY employee_id, part_no, process_name, machine_code
ORDER BY employee_id, part_no, process_name, machine_code`, code)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []domain.OperatorRecord{}
	for rows.Next() {
		var o domain.OperatorRecord
		var rounds, qty int64
		var rated, soloFeed, soloNG, sharedFeed, sharedNG float64
		if err := rows.Scan(&o.ID, &o.Name, &o.SKU, &o.Process, &o.Machine, &rounds, &o.WorkMin, &rated, &qty,
			&o.IdealMin, &soloFeed, &soloNG, &sharedFeed, &sharedNG); err != nil {
			return nil, err
		}
		o.Rounds, o.Qty, o.RatedWorkMin = int(rounds), int(qty), &rated
		c := lots[[4]string{o.ID, o.SKU, o.Process, o.Machine}]
		o.Lots, o.SoloLots, o.SharedLots = c.all, c.solo, c.shared
		o.SoloQ = pct(soloFeed-soloNG, soloFeed)
		o.EstQ = pct((soloFeed+sharedFeed)-(soloNG+sharedNG), soloFeed+sharedFeed)
		out = append(out, o)
	}
	return out, rows.Err()
}

// ----------------------------------------------------------------- quality

var issueLabels = []struct {
	typ   domain.IssueType
	label string
}{
	{domain.IssueNoMachine, "ไม่มีรหัสเครื่อง"},
	{domain.IssueNoQtyNote, "ไม่มีจำนวนและไม่มีหมายเหตุ"},
	{domain.IssueNoOutTime, "ยังไม่ใส่เวลาออก"},
	{domain.IssueOverlapMC, "ลงเวลาซ้อนบนเครื่องเดียว"},
	{domain.IssueDuplicateJob, "JobNo ซ้ำในแผนผลิต"},
}

// DataIssues lists the open A01 issues of the machine, plus those that name no
// machine.
func (s *Store) DataIssues(ctx context.Context, code string) (domain.A01IssuesResponse, error) {
	resp := domain.A01IssuesResponse{Rows: []domain.DataIssueRow{}}

	counts := map[domain.IssueType]int{}
	crows, err := s.Pool.Query(ctx, `
SELECT issue_type, count(*) FROM oee.a01_audit_issues
WHERE status = 'OPEN' AND (machine_code = $1 OR machine_code IS NULL)
GROUP BY 1`, code)
	if err != nil {
		return resp, err
	}
	for crows.Next() {
		var t string
		var n int
		if err := crows.Scan(&t, &n); err != nil {
			crows.Close()
			return resp, err
		}
		counts[domain.IssueType(t)] = n
		resp.Total += n
	}
	crows.Close()
	if err := crows.Err(); err != nil {
		return resp, err
	}
	resp.Summaries = append(resp.Summaries, domain.IssueSummaryCard{IssueType: domain.FilterAll, Label: "รายการทั้งหมด", Count: resp.Total})
	for _, l := range issueLabels {
		resp.Summaries = append(resp.Summaries, domain.IssueSummaryCard{IssueType: l.typ, Label: l.label, Count: counts[l.typ]})
	}

	rows, err := s.Pool.Query(ctx, `
SELECT issue_id, issue_type, erp_row_id, coalesce(lot_no, '-'), coalesce(machine_code, '-'),
       coalesce(employee_name, employee_id, '-'), started_at, detail
FROM oee.a01_audit_issues
WHERE status = 'OPEN' AND (machine_code = $1 OR machine_code IS NULL)
ORDER BY started_at DESC NULLS LAST, issue_id DESC LIMIT $2`, code, listLimit)
	if err != nil {
		return resp, err
	}
	defer rows.Close()
	for rows.Next() {
		var r domain.DataIssueRow
		var id int64
		var typ string
		var at *time.Time
		if err := rows.Scan(&id, &typ, &r.ERPRowID, &r.Lot, &r.Machine, &r.Operator, &at, &r.Detail); err != nil {
			return resp, err
		}
		r.ID, r.IssueType = fmt.Sprintf("ISS-%05d", id), domain.IssueType(typ)
		if at != nil {
			r.StartedAt = at.In(reconcile.Bangkok).Format("2006-01-02 15:04")
		}
		resp.Rows = append(resp.Rows, r)
	}
	return resp, rows.Err()
}

// QCStatus lists the lots the machine produced with their QC state. Counts cover
// every lot; Rows the latest listLimit.
func (s *Store) QCStatus(ctx context.Context, code string) (domain.A02QCStatusResponse, error) {
	resp := domain.A02QCStatusResponse{Rows: []domain.QCLotRow{}}
	rows, err := s.Pool.Query(ctx, `
WITH lots AS (
  SELECT lot_no, part_no, process_name, max(production_date) AS last_date,
         coalesce(sum(finish_qty), 0) AS qty, max(operator_count) AS operators
  FROM oee.production_lots WHERE machine_code = $1
  GROUP BY 1, 2, 3)
SELECT l.lot_no, l.part_no, l.last_date::text, l.qty, l.operators,
       coalesce(q.q_status, 'PENDING_QC'), q.last_recorded_on, q.feed_qty, q.ng_qty, q.main_defect
FROM lots l
LEFT JOIN oee.lot_quality_summaries q USING (lot_no, part_no, process_name)
ORDER BY l.last_date DESC, l.lot_no
LIMIT $2`, code, listLimit)
	if err != nil {
		return resp, err
	}
	defer rows.Close()
	for rows.Next() {
		var r domain.QCLotRow
		var qty, ops int64
		var state string
		var recorded *time.Time
		var feed, ng *int64
		var defect *string
		if err := rows.Scan(&r.Lot, &r.SKU, &r.ProdDate, &qty, &ops, &state, &recorded, &feed, &ng, &defect); err != nil {
			return resp, err
		}
		r.Qty, r.Operators, r.QCRecorded, r.MainSymptom = int(qty), int(ops), "-", "-"
		switch reconcile.QCState(state) {
		case reconcile.QCComplete:
			r.Status = domain.QCStatusComplete
			if feed != nil && ng != nil {
				d := int(*ng)
				r.DefectQty, r.QualityPct = &d, pct(float64(*feed-*ng), float64(*feed))
			}
		case reconcile.QCOutOfRange:
			r.Status = domain.QCStatusOutOfRange
		default:
			r.Status = domain.QCStatusPending
		}
		if recorded != nil {
			day := recorded.In(reconcile.Bangkok)
			r.QCRecorded = day.Format(time.DateOnly)
			if prod, err := time.ParseInLocation(time.DateOnly, r.ProdDate, reconcile.Bangkok); err == nil {
				delay := int(day.Sub(prod).Hours() / 24)
				r.DelayDays = &delay
			}
		}
		if defect != nil {
			r.MainSymptom = *defect
		}
		resp.Rows = append(resp.Rows, r)
	}
	if err := rows.Err(); err != nil {
		return resp, err
	}

	crows, err := s.Pool.Query(ctx, `
SELECT coalesce(q.q_status, 'PENDING_QC'), count(*)
FROM (SELECT DISTINCT lot_no, part_no, process_name FROM oee.production_lots WHERE machine_code = $1) l
LEFT JOIN oee.lot_quality_summaries q USING (lot_no, part_no, process_name)
GROUP BY 1`, code)
	if err != nil {
		return resp, err
	}
	defer crows.Close()
	for crows.Next() {
		var state string
		var n int
		if err := crows.Scan(&state, &n); err != nil {
			return resp, err
		}
		switch reconcile.QCState(state) {
		case reconcile.QCComplete:
			resp.ReadyCount = n
		case reconcile.QCOutOfRange:
			resp.OutOfRangeCount = n
		default:
			resp.PendingCount = n
		}
	}
	return resp, crows.Err()
}
