package staging

// Statements for the pgx implementation of Store. Within one transaction:
// lock the existing rows, upsert, soft-delete, enqueue dirty days.

const (
	LockWorkSessionsSQL = `
SELECT erp_row_id, machine_code, started_date, lot_no, payload_hash, is_deleted
FROM erp.erp_raw_work_sessions WHERE erp_row_id = ANY($1) FOR UPDATE`

	UpsertWorkSessionSQL = `
INSERT INTO erp.erp_raw_work_sessions AS t
  (erp_row_id, machine_code, lot_no, job_no, part_no, part_name, process_name,
   employee_id, employee_name, started_at, ended_at, finish_qty, actual_ct_min,
   note, payload, payload_hash, last_seen_run_id)
VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17)
ON CONFLICT (erp_row_id) DO UPDATE SET
  machine_code = EXCLUDED.machine_code, lot_no = EXCLUDED.lot_no,
  job_no = EXCLUDED.job_no, part_no = EXCLUDED.part_no,
  part_name = EXCLUDED.part_name, process_name = EXCLUDED.process_name,
  employee_id = EXCLUDED.employee_id, employee_name = EXCLUDED.employee_name,
  started_at = EXCLUDED.started_at, ended_at = EXCLUDED.ended_at,
  finish_qty = EXCLUDED.finish_qty, actual_ct_min = EXCLUDED.actual_ct_min,
  note = EXCLUDED.note, payload = EXCLUDED.payload,
  last_changed_at = CASE WHEN t.payload_hash <> EXCLUDED.payload_hash OR t.is_deleted
                         THEN now() ELSE t.last_changed_at END,
  payload_hash = EXCLUDED.payload_hash,
  is_deleted = FALSE, deleted_at = NULL,
  last_seen_at = now(), last_seen_run_id = EXCLUDED.last_seen_run_id`

	UpsertDailyPlanSQL = `
INSERT INTO erp.erp_raw_daily_plans AS t
  (erp_row_id, job_no, plan_date, machine_code, part_no, part_name,
   process_name, planned_qty, std_ct_min, payload, payload_hash, last_seen_run_id)
VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12)
ON CONFLICT (erp_row_id) DO UPDATE SET
  job_no = EXCLUDED.job_no, plan_date = EXCLUDED.plan_date,
  machine_code = EXCLUDED.machine_code, part_no = EXCLUDED.part_no,
  part_name = EXCLUDED.part_name, process_name = EXCLUDED.process_name,
  planned_qty = EXCLUDED.planned_qty, std_ct_min = EXCLUDED.std_ct_min,
  payload = EXCLUDED.payload,
  last_changed_at = CASE WHEN t.payload_hash <> EXCLUDED.payload_hash OR t.is_deleted
                         THEN now() ELSE t.last_changed_at END,
  payload_hash = EXCLUDED.payload_hash,
  is_deleted = FALSE, deleted_at = NULL,
  last_seen_at = now(), last_seen_run_id = EXCLUDED.last_seen_run_id`

	UpsertQualityResultSQL = `
INSERT INTO erp.erp_raw_quality_results AS t
  (erp_row_id, lot_no, part_no, part_name, process_name, defect_name,
   feed_qty, ng_qty, recorded_on, payload, payload_hash, last_seen_run_id)
VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12)
ON CONFLICT (erp_row_id) DO UPDATE SET
  lot_no = EXCLUDED.lot_no, part_no = EXCLUDED.part_no,
  part_name = EXCLUDED.part_name, process_name = EXCLUDED.process_name,
  defect_name = EXCLUDED.defect_name, feed_qty = EXCLUDED.feed_qty,
  ng_qty = EXCLUDED.ng_qty, recorded_on = EXCLUDED.recorded_on,
  payload = EXCLUDED.payload,
  last_changed_at = CASE WHEN t.payload_hash <> EXCLUDED.payload_hash OR t.is_deleted
                         THEN now() ELSE t.last_changed_at END,
  payload_hash = EXCLUDED.payload_hash,
  is_deleted = FALSE, deleted_at = NULL,
  last_seen_at = now(), last_seen_run_id = EXCLUDED.last_seen_run_id`

	// $1 machine, $2 from, $3 to (inclusive), $4 run id.
	SoftDeleteWorkSessionsSQL = `
UPDATE erp.erp_raw_work_sessions
SET is_deleted = TRUE, deleted_at = now(), last_changed_at = now()
WHERE machine_code = $1 AND started_date BETWEEN $2 AND $3
  AND last_seen_run_id <> $4 AND NOT is_deleted
RETURNING erp_row_id, machine_code, started_date, lot_no`

	// $1 job_no, $2 run id.
	SoftDeleteDailyPlansSQL = `
UPDATE erp.erp_raw_daily_plans
SET is_deleted = TRUE, deleted_at = now(), last_changed_at = now()
WHERE job_no = $1 AND last_seen_run_id <> $2 AND NOT is_deleted
RETURNING erp_row_id`

	// $1 lot_no, $2 run id.
	SoftDeleteQualityResultsSQL = `
UPDATE erp.erp_raw_quality_results
SET is_deleted = TRUE, deleted_at = now(), last_changed_at = now()
WHERE lot_no = $1 AND last_seen_run_id <> $2 AND NOT is_deleted
RETURNING erp_row_id`

	// $1 machine, $2 date, $3 reason.
	MarkDirtySQL = `
INSERT INTO oee.recompute_queue (machine_code, production_date, reason)
VALUES ($1, $2, $3)
ON CONFLICT (machine_code, production_date) DO UPDATE SET
  generation = recompute_queue.generation + 1, reason = EXCLUDED.reason, attempts = 0`

	// $1 lot numbers, $2 reason. Marks the PRODUCTION days of those lots.
	MarkLotsDirtySQL = `
INSERT INTO oee.recompute_queue (machine_code, production_date, reason)
SELECT DISTINCT w.machine_code, w.started_date, $2::text
FROM erp.erp_raw_work_sessions w
JOIN core.target_machines m USING (machine_code)
WHERE w.lot_no = ANY($1) AND w.started_date IS NOT NULL AND NOT w.is_deleted
ON CONFLICT (machine_code, production_date) DO UPDATE SET
  generation = recompute_queue.generation + 1, reason = EXCLUDED.reason, attempts = 0`
)
