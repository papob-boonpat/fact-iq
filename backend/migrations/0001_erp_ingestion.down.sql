BEGIN;

DROP VIEW IF EXISTS v_monthly_machine_oee;
-- TimescaleDB refuses to drop a hypertable together with other objects.
DROP TABLE IF EXISTS machine_state_intervals;
DROP TABLE IF EXISTS machine_state_events;
DROP TABLE IF EXISTS
    daily_operator_snapshots,
    daily_machine_oee_snapshots,
    recompute_queue,
    lot_operator_contributions,
    production_lots,
    lot_quality_summaries,
    a01_audit_issues,
    erp_raw_quality_results,
    erp_raw_daily_plans,
    erp_raw_work_sessions,
    erp_sync_requests,
    erp_synced_days,
    erp_sync_state,
    erp_sync_runs,
    part_standards,
    machine_calendar,
    target_machines;

COMMIT;
