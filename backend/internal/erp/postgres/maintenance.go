package postgres

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"factiq/internal/erp/reconcile"
	"factiq/internal/erp/snapshot"
)

// Maintenance holds the daily and on-demand queue jobs.
type Maintenance struct{ Pool *pgxpool.Pool }

// MaintenanceReport says what a Daily run queued.
type MaintenanceReport struct {
	RecentDays int64 // today and yesterday of every active machine
	AgedDays   int64 // production days of lots that pass the QC window
}

const (
	// $1 today, $2 yesterday: open sessions age into NO_OUT_TIME only when the day is recalculated.
	markRecentSQL = `
INSERT INTO oee.recompute_queue (machine_code, production_date, reason)
SELECT m.machine_code, d::date, 'DAILY'
FROM core.target_machines m, unnest(ARRAY[$1::date, $2::date]) AS d WHERE m.is_active
ON CONFLICT (machine_code, production_date) DO UPDATE SET
  generation = oee.recompute_queue.generation + 1, reason = EXCLUDED.reason, attempts = 0`

	// $1 first date still inside the QC window. Lots still PENDING_QC that were last
	// produced before it become OUT_OF_RANGE when their days are recalculated
	// (UpsertLotQualitySQL), which also updates the day snapshots.
	markAgedSQL = `
INSERT INTO oee.recompute_queue (machine_code, production_date, reason)
SELECT DISTINCT p.machine_code, p.production_date, 'QC_AGEING'
FROM oee.lot_quality_summaries q
JOIN oee.production_lots p USING (lot_no, part_no, process_name)
JOIN core.target_machines m ON m.machine_code = p.machine_code
WHERE q.q_status = 'PENDING_QC' AND q.last_production_date < $1::date
ON CONFLICT (machine_code, production_date) DO UPDATE SET
  generation = oee.recompute_queue.generation + 1, reason = EXCLUDED.reason, attempts = 0`

	// $1 calc version. Days computed by an older calculation.
	markRebuildSQL = `
INSERT INTO oee.recompute_queue (machine_code, production_date, reason)
SELECT machine_code, snapshot_date, 'REBUILD' FROM oee.daily_machine_oee_snapshots WHERE calc_version < $1
ON CONFLICT (machine_code, production_date) DO UPDATE SET
  generation = oee.recompute_queue.generation + 1, reason = EXCLUDED.reason, attempts = 0`
)

// Daily queues today and yesterday for every active machine and the days of
// lots that aged past qcWindowDays.
func (m Maintenance) Daily(ctx context.Context, now time.Time, qcWindowDays int) (MaintenanceReport, error) {
	today := now.In(reconcile.Bangkok)
	var rep MaintenanceReport
	tag, err := m.Pool.Exec(ctx, markRecentSQL, today.Format(time.DateOnly), today.AddDate(0, 0, -1).Format(time.DateOnly))
	if err != nil {
		return rep, err
	}
	rep.RecentDays = tag.RowsAffected()
	tag, err = m.Pool.Exec(ctx, markAgedSQL, today.AddDate(0, 0, -qcWindowDays).Format(time.DateOnly))
	if err != nil {
		return rep, err
	}
	rep.AgedDays = tag.RowsAffected()
	return rep, nil
}

// Rebuild queues every snapshot day computed with a calc_version below the given
// one (pass snapshot.CalcVersion + 1 to rebuild everything) and returns the count.
func (m Maintenance) Rebuild(ctx context.Context, below int) (int64, error) {
	if below <= 0 {
		below = snapshot.CalcVersion
	}
	tag, err := m.Pool.Exec(ctx, markRebuildSQL, below)
	return tag.RowsAffected(), err
}
