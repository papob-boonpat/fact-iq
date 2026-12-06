package postgres

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"factiq/internal/erp"
	"factiq/internal/erp/reconcile"
	"factiq/internal/erp/staging"
)

// Staging implements staging.Store. Every method is one transaction: lock the
// rows already stored, upsert, soft-delete unseen rows of the exact scope (only
// for a complete fetch), then mark the affected machine days dirty.
type Staging struct{ Pool *pgxpool.Pool }

var _ staging.Store = Staging{}

const (
	lockPlansSQL   = `SELECT erp_row_id, payload_hash, is_deleted FROM erp.erp_raw_daily_plans WHERE erp_row_id = ANY($1) FOR UPDATE`
	lockQualitySQL = `SELECT erp_row_id, payload_hash, is_deleted FROM erp.erp_raw_quality_results WHERE erp_row_id = ANY($1) FOR UPDATE`

	// live (non-deleted) rows of a scope, for the deletion guard: fallback keys are not counted.
	countSessionsSQL = `SELECT count(*) FILTER (WHERE erp_row_id NOT LIKE 'h:%'), count(*) FILTER (WHERE erp_row_id NOT LIKE 'h:%' AND last_seen_run_id <> $4)
FROM erp.erp_raw_work_sessions WHERE machine_code = $1 AND started_date BETWEEN $2 AND $3 AND NOT is_deleted`
	countPlansSQL = `SELECT count(*) FILTER (WHERE erp_row_id NOT LIKE 'h:%'), count(*) FILTER (WHERE erp_row_id NOT LIKE 'h:%' AND last_seen_run_id <> $2)
FROM erp.erp_raw_daily_plans WHERE job_no = $1 AND NOT is_deleted`
	countQualitySQL = `SELECT count(*) FILTER (WHERE erp_row_id NOT LIKE 'h:%'), count(*) FILTER (WHERE erp_row_id NOT LIKE 'h:%' AND last_seen_run_id <> $2)
FROM erp.erp_raw_quality_results WHERE lot_no = $1 AND NOT is_deleted`

	lotsOfJobSQL = `SELECT DISTINCT lot_no FROM erp.erp_raw_work_sessions WHERE job_no = $1 AND lot_no IS NOT NULL AND NOT is_deleted`
)

type existing struct {
	hash    string
	deleted bool
}

func hashOf(payload []byte) string {
	sum := sha256.Sum256(payload)
	return hex.EncodeToString(sum[:])
}

// heldDeletion applies the deletion guard: refuse when a fetch would delete
// both more than MaxDeleteRows rows and more than MaxDeleteRatio of the scope.
func heldDeletion(live, doomed int) bool {
	return doomed > staging.MaxDeleteRows && float64(doomed) > staging.MaxDeleteRatio*float64(live)
}

// lockExisting reads the stored hash and deleted flag of the given row ids.
func lockExisting(ctx context.Context, tx pgx.Tx, sql string, ids []string) (map[string]existing, error) {
	rows, err := tx.Query(ctx, sql, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]existing{}
	for rows.Next() {
		var id string
		var e existing
		if err := rows.Scan(&id, &e.hash, &e.deleted); err != nil {
			return nil, err
		}
		out[id] = e
	}
	return out, rows.Err()
}

type dirtyDays map[staging.MachineDay]struct{}

func (d dirtyDays) add(machine string, t time.Time) {
	if machine != "" {
		d[staging.MachineDay{MachineCode: machine, Date: reconcile.DateOf(t)}] = struct{}{}
	}
}

func (d dirtyDays) list() []staging.MachineDay {
	out := make([]staging.MachineDay, 0, len(d))
	for k := range d {
		out = append(out, k)
	}
	slices.SortFunc(out, func(a, b staging.MachineDay) int {
		return strings.Compare(a.MachineCode+a.Date, b.MachineCode+b.Date)
	})
	return out
}

// markDirty enqueues days and the production days of lots in the same transaction.
func markDirty(ctx context.Context, tx pgx.Tx, days []staging.MachineDay, lots []string, reason string) error {
	b := &pgx.Batch{}
	for _, d := range days {
		b.Queue(staging.MarkDirtySQL, d.MachineCode, d.Date, reason)
	}
	if len(lots) > 0 {
		b.Queue(staging.MarkLotsDirtySQL, lots, reason)
	}
	if b.Len() == 0 {
		return nil
	}
	br := tx.SendBatch(ctx, b)
	defer br.Close()
	for range b.Len() {
		if _, err := br.Exec(); err != nil {
			return fmt.Errorf("mark dirty: %w", err)
		}
	}
	return br.Close()
}

// rowIDs assigns erp_row_id and collapses rows repeating an id inside one batch.
// Rows without an ERP id are keyed by identity, offered in payload-hash order.
func rowIDs[T any](rows []T, id func(T) erp.OptString, payload func(T) []byte, identity func(T) []string) (ids []string, kept []T, hashes []string) {
	order := make([]int, len(rows))
	for i := range order {
		order[i] = i
	}
	slices.SortStableFunc(order, func(a, b int) int {
		return strings.Compare(hashOf(payload(rows[a])), hashOf(payload(rows[b])))
	})
	var kb erp.KeyBuilder
	seen := map[string]bool{}
	for _, i := range order {
		r := rows[i]
		key := kb.Key(id(r), identity(r)...)
		if seen[key] {
			continue
		}
		seen[key] = true
		ids = append(ids, key)
		kept = append(kept, r)
		hashes = append(hashes, hashOf(payload(r)))
	}
	return ids, kept, hashes
}

func (s Staging) ApplyWorkSessions(ctx context.Context, sc staging.Scope, machineCode string, r erp.DateRange, rows []erp.WorkSession) (staging.Outcome, error) {
	ids, kept, hashes := rowIDs(rows, func(w erp.WorkSession) erp.OptString { return w.ID },
		func(w erp.WorkSession) []byte { return w.Payload }, erp.WorkSession.Identity)
	var out staging.Outcome

	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return out, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck // no-op after commit

	// Previous machine and date of every stored row, to dirty the old place too.
	type prev struct {
		machine, lot string
		date         *time.Time
		existing
	}
	old := map[string]prev{}
	{
		rs, err := tx.Query(ctx, staging.LockWorkSessionsSQL, ids)
		if err != nil {
			return out, fmt.Errorf("lock work sessions: %w", err)
		}
		for rs.Next() {
			var id string
			var machine, lot *string
			var date *time.Time
			var p prev
			if err := rs.Scan(&id, &machine, &date, &lot, &p.hash, &p.deleted); err != nil {
				rs.Close()
				return out, err
			}
			if machine != nil {
				p.machine = *machine
			}
			if lot != nil {
				p.lot = *lot
			}
			p.date = date
			old[id] = p
		}
		if err := rs.Err(); err != nil {
			return out, err
		}
	}

	days, lots := dirtyDays{}, map[string]bool{}
	b := &pgx.Batch{}
	for i, w := range kept {
		o, found := old[ids[i]]
		if !found || o.hash != hashes[i] || o.deleted {
			out.Changed++
			machine := deref(w.MachineCode.V)
			if w.StartedAt.V != nil {
				days.add(machine, *w.StartedAt.V)
				if w.EndedAt.V != nil && reconcile.DateOf(*w.EndedAt.V) != reconcile.DateOf(*w.StartedAt.V) {
					days.add(machine, *w.EndedAt.V) // crossed midnight
				}
			}
			if found && o.date != nil {
				days.add(o.machine, *o.date)
			}
			for _, lot := range []string{deref(w.LotNo.V), o.lot} {
				if lot != "" {
					lots[lot] = true
				}
			}
		}
		b.Queue(staging.UpsertWorkSessionSQL, ids[i], w.MachineCode.V, w.LotNo.V, w.JobNo.V, w.PartNo.V,
			w.PartName.Unescaped(), w.ProcessName.V, w.EmployeeID.V, w.EmployeeName.V, w.StartedAt.V, w.EndedAt.V,
			w.FinishQty.V, w.ActualCTMin.V, w.Note.V, jsonOrEmpty(w.Payload), hashes[i], sc.RunID)
	}
	if err := execBatch(ctx, tx, b, "upsert work sessions"); err != nil {
		return out, err
	}
	out.Upserted = len(kept)

	if sc.Complete {
		from, to := r.From.In(erp.Bangkok).Format(time.DateOnly), r.To.In(erp.Bangkok).Format(time.DateOnly)
		var live, doomed int
		if err := tx.QueryRow(ctx, countSessionsSQL, machineCode, from, to, sc.RunID).Scan(&live, &doomed); err != nil {
			return out, err
		}
		if heldDeletion(live, doomed) {
			out.DeletionHeld = true
		} else {
			rs, err := tx.Query(ctx, staging.SoftDeleteWorkSessionsSQL, machineCode, from, to, sc.RunID)
			if err != nil {
				return out, fmt.Errorf("soft delete work sessions: %w", err)
			}
			for rs.Next() {
				var id string
				var machine, lot *string
				var date *time.Time
				if err := rs.Scan(&id, &machine, &date, &lot); err != nil {
					rs.Close()
					return out, err
				}
				out.SoftDeleted++
				if machine != nil && date != nil {
					days.add(*machine, *date)
				}
				if lot != nil && *lot != "" {
					lots[*lot] = true
				}
			}
			if err := rs.Err(); err != nil {
				return out, err
			}
		}
	}

	out.DirtyDays = days.list()
	out.DirtyLots = sortedKeys(lots)
	if err := markDirty(ctx, tx, out.DirtyDays, out.DirtyLots, "ERP_SESSIONS"); err != nil {
		return out, err
	}
	return out, tx.Commit(ctx)
}

func (s Staging) ApplyDailyPlans(ctx context.Context, sc staging.Scope, jobNo string, rows []erp.DailyPlan) (staging.Outcome, error) {
	ids, kept, hashes := rowIDs(rows, func(p erp.DailyPlan) erp.OptString { return p.ID },
		func(p erp.DailyPlan) []byte { return p.Payload }, erp.DailyPlan.Identity)
	return s.applySimple(ctx, sc, jobNo, ids, hashes, len(kept), lockPlansSQL, countPlansSQL, staging.SoftDeleteDailyPlansSQL, "ERP_PLANS",
		func(b *pgx.Batch, i int) {
			p := kept[i]
			var planDate *time.Time
			if p.PlanDate.V != nil {
				d := p.PlanDate.V.In(erp.Bangkok)
				d = time.Date(d.Year(), d.Month(), d.Day(), 0, 0, 0, 0, time.UTC)
				planDate = &d
			}
			b.Queue(staging.UpsertDailyPlanSQL, ids[i], jobNo, planDate, p.MachineCode.V, p.PartNo.V, p.PartName.Unescaped(),
				p.ProcessName.V, p.PlannedQty.V, p.StdCTMin.V, jsonOrEmpty(p.Payload), hashes[i], sc.RunID)
		},
		func(ctx context.Context, tx pgx.Tx) ([]string, error) { // a job's plans change every lot that ran it
			return queryStrings(ctx, tx, lotsOfJobSQL, jobNo)
		})
}

func (s Staging) ApplyQualityResults(ctx context.Context, sc staging.Scope, lotNo string, rows []erp.QualityResult) (staging.Outcome, error) {
	ids, kept, hashes := rowIDs(rows, func(q erp.QualityResult) erp.OptString { return q.ID },
		func(q erp.QualityResult) []byte { return q.Payload }, erp.QualityResult.Identity)
	return s.applySimple(ctx, sc, lotNo, ids, hashes, len(kept), lockQualitySQL, countQualitySQL, staging.SoftDeleteQualityResultsSQL, "ERP_QC",
		func(b *pgx.Batch, i int) {
			q := kept[i]
			b.Queue(staging.UpsertQualityResultSQL, ids[i], lotNo, q.PartNo.V, q.PartName.Unescaped(), q.ProcessName.V,
				q.DefectName.V, q.FeedQty.V, q.NGQty.V, q.RecordedOn.V, jsonOrEmpty(q.Payload), hashes[i], sc.RunID)
		},
		func(context.Context, pgx.Tx) ([]string, error) { return []string{lotNo}, nil })
}

// applySimple is the shared body of plans and quality results: both are scoped
// by one key (job or lot) and only dirty lots, not machine days directly.
func (s Staging) applySimple(ctx context.Context, sc staging.Scope, scopeKey string, ids, hashes []string, n int,
	lockSQL, countSQL, deleteSQL, reason string, queue func(*pgx.Batch, int), lotsOf func(context.Context, pgx.Tx) ([]string, error)) (staging.Outcome, error) {
	var out staging.Outcome
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return out, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck // no-op after commit

	old, err := lockExisting(ctx, tx, lockSQL, ids)
	if err != nil {
		return out, fmt.Errorf("lock rows: %w", err)
	}
	b := &pgx.Batch{}
	for i := range n {
		if o, ok := old[ids[i]]; !ok || o.hash != hashes[i] || o.deleted {
			out.Changed++
		}
		queue(b, i)
	}
	if err := execBatch(ctx, tx, b, "upsert rows"); err != nil {
		return out, err
	}
	out.Upserted = n

	if sc.Complete {
		var live, doomed int
		if err := tx.QueryRow(ctx, countSQL, scopeKey, sc.RunID).Scan(&live, &doomed); err != nil {
			return out, err
		}
		if heldDeletion(live, doomed) {
			out.DeletionHeld = true
		} else {
			deleted, err := queryStrings(ctx, tx, deleteSQL, scopeKey, sc.RunID)
			if err != nil {
				return out, fmt.Errorf("soft delete rows: %w", err)
			}
			out.SoftDeleted = len(deleted)
		}
	}
	if out.Changed > 0 || out.SoftDeleted > 0 {
		lots, err := lotsOf(ctx, tx)
		if err != nil {
			return out, err
		}
		out.DirtyLots = lots
		if err := markDirty(ctx, tx, nil, lots, reason); err != nil {
			return out, err
		}
	}
	return out, tx.Commit(ctx)
}

func execBatch(ctx context.Context, tx pgx.Tx, b *pgx.Batch, what string) error {
	if b.Len() == 0 {
		return nil
	}
	br := tx.SendBatch(ctx, b)
	for range b.Len() {
		if _, err := br.Exec(); err != nil {
			br.Close()
			return fmt.Errorf("%s: %w", what, err)
		}
	}
	return br.Close()
}

func queryStrings(ctx context.Context, tx pgx.Tx, sql string, args ...any) ([]string, error) {
	rs, err := tx.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	defer rs.Close()
	var out []string
	for rs.Next() {
		var v string
		if err := rs.Scan(&v); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rs.Err()
}

func sortedKeys(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	slices.Sort(out)
	return out
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// jsonOrEmpty keeps the NOT NULL payload column valid for rows built in tests.
func jsonOrEmpty(b []byte) []byte {
	if len(b) == 0 {
		return []byte("{}")
	}
	return b
}
