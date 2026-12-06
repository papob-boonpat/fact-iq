BEGIN;

DROP VIEW IF EXISTS oee.v_monthly_machine_oee;
-- TimescaleDB refuses to drop a hypertable together with other objects.
DROP TABLE IF EXISTS iot.machine_state_intervals;
DROP TABLE IF EXISTS iot.machine_state_events;
DROP TABLE IF EXISTS
    oee.daily_operator_snapshots,
    oee.daily_machine_oee_snapshots,
    oee.recompute_queue,
    oee.lot_operator_contributions,
    oee.production_lots,
    oee.lot_quality_summaries,
    oee.a01_audit_issues,
    erp.erp_raw_quality_results,
    erp.erp_raw_daily_plans,
    erp.erp_raw_work_sessions,
    erp.erp_sync_requests,
    erp.erp_synced_days,
    erp.erp_sync_state,
    erp.erp_sync_runs,
    core.part_standards,
    core.machine_calendar,
    core.target_machines;

COMMIT;
