package reconcile

// Set-based statements for the pgx implementation of Store.
const (
	// $1 lot numbers, $2 out-of-range cut-off date. One row per group: feed_qty
	// once (MAX), ng_qty summed, and NULL ng_qty wherever QC is not complete.
	UpsertLotQualitySQL = `
WITH ws AS (
  SELECT lot_no, coalesce(part_no,'') AS part_no, coalesce(process_name,'') AS process_name,
         min(started_date) AS first_date, max(started_date) AS last_date
  FROM erp.erp_raw_work_sessions
  WHERE lot_no = ANY($1) AND NOT is_deleted
  GROUP BY 1,2,3
), qr AS (
  SELECT lot_no, coalesce(part_no,'') AS part_no, coalesce(process_name,'') AS process_name,
         max(feed_qty) AS feed_qty,
         sum(ng_qty)   AS ng_qty,
         count(*)      AS defect_rows,
         count(DISTINCT feed_qty) > 1 AS feed_conflict,
         bool_or(ng_qty IS NULL)      AS ng_incomplete,
         (array_agg(defect_name ORDER BY ng_qty DESC NULLS LAST, defect_name)
            FILTER (WHERE defect_name IS NOT NULL AND ng_qty > 0))[1] AS main_defect,
         min(recorded_on) AS first_recorded_on, max(recorded_on) AS last_recorded_on
  FROM erp.erp_raw_quality_results
  WHERE lot_no = ANY($1) AND NOT is_deleted
  GROUP BY 1,2,3
), merged AS (
  SELECT lot_no, part_no, process_name, ws.first_date, ws.last_date, qr.*,
         (qr.feed_qty IS NOT NULL AND NOT qr.ng_incomplete AND qr.ng_qty <= qr.feed_qty) IS TRUE AS complete,
         (qr.ng_qty > qr.feed_qty) IS TRUE AS ng_over_feed
  FROM ws FULL JOIN (SELECT lot_no AS l, part_no AS p, process_name AS pr,
                            feed_qty, ng_qty, defect_rows, feed_conflict, ng_incomplete,
                            main_defect, first_recorded_on, last_recorded_on FROM qr) qr
    ON qr.l = ws.lot_no AND qr.p = ws.part_no AND qr.pr = ws.process_name
)
INSERT INTO oee.lot_quality_summaries
  (lot_no, part_no, process_name, q_status, feed_qty, ng_qty, defect_rows, main_defect,
   feed_conflict, ng_incomplete, ng_over_feed, first_recorded_on, last_recorded_on,
   first_production_date, last_production_date)
SELECT coalesce(lot_no, l), coalesce(part_no, p), coalesce(process_name, pr),
       CASE WHEN complete THEN 'COMPLETE'
            WHEN last_date < $2::date THEN 'OUT_OF_RANGE'
            ELSE 'PENDING_QC' END,
       feed_qty,
       CASE WHEN complete THEN ng_qty END,
       coalesce(defect_rows, 0), main_defect,
       coalesce(feed_conflict, FALSE), coalesce(ng_incomplete, FALSE), ng_over_feed,
       first_recorded_on, last_recorded_on, first_date, last_date
FROM merged
ON CONFLICT (lot_no, part_no, process_name) DO UPDATE SET
  q_status = EXCLUDED.q_status, feed_qty = EXCLUDED.feed_qty, ng_qty = EXCLUDED.ng_qty,
  defect_rows = EXCLUDED.defect_rows, main_defect = EXCLUDED.main_defect,
  feed_conflict = EXCLUDED.feed_conflict, ng_incomplete = EXCLUDED.ng_incomplete,
  ng_over_feed = EXCLUDED.ng_over_feed,
  first_recorded_on = EXCLUDED.first_recorded_on, last_recorded_on = EXCLUDED.last_recorded_on,
  first_production_date = EXCLUDED.first_production_date,
  last_production_date = EXCLUDED.last_production_date, computed_at = now()`

	// $1 lot numbers. Run after UpsertLotQualitySQL in the same transaction to
	// drop groups that no longer exist in Layer 1.
	DeleteStaleLotQualitySQL = `
DELETE FROM oee.lot_quality_summaries WHERE lot_no = ANY($1) AND computed_at < now()`

	// $1 from, $2 to. Lots to re-query for late QC results.
	PendingQCLotsSQL = `
SELECT DISTINCT lot_no FROM oee.lot_quality_summaries
WHERE q_status = 'PENDING_QC' AND last_production_date BETWEEN $1 AND $2`

	// $1 cut-off date. Open issues are re-fetched so that a late fix in TodayERP
	// is picked up after the 7-day session window has passed.
	OpenIssueDaysSQL = `
SELECT DISTINCT machine_code, (started_at AT TIME ZONE 'Asia/Bangkok')::date
FROM oee.a01_audit_issues
WHERE status = 'OPEN' AND source_table = 'erp_raw_work_sessions' AND started_at >= $1`
)
