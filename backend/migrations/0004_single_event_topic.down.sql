-- Reverts 0004. Rows that only exist in the new format are deleted, because
-- the old constraints cannot hold them.
BEGIN;

ALTER TABLE oee.daily_machine_oee_snapshots DROP CONSTRAINT IF EXISTS daily_machine_snap_time_identity;
-- Days written with event states no longer fit the old identity; they are
-- recomputed by the worker (-rebuild) after the downgrade.
DELETE FROM oee.daily_machine_oee_snapshots WHERE event_break_min > 0 OR off_min > 0;
ALTER TABLE oee.daily_machine_oee_snapshots
    DROP COLUMN minor_stop_min,
    DROP COLUMN breakdown_min,
    DROP COLUMN event_break_min,
    DROP COLUMN off_min,
    ADD CONSTRAINT daily_machine_oee_snapshots_time_check
        CHECK (abs(erp_min - run_min - stop_min - unknown_min) <= 0.05);

ALTER TABLE iot.machine_state_intervals DROP CONSTRAINT IF EXISTS machine_state_intervals_state_check;
DELETE FROM iot.machine_state_intervals WHERE state NOT IN ('RUN','STOP','UNKNOWN');
ALTER TABLE iot.machine_state_intervals
    DROP COLUMN part_id,
    DROP COLUMN lot_id,
    ADD CONSTRAINT machine_state_intervals_state_check CHECK (state IN ('RUN','STOP','UNKNOWN'));

DROP TABLE iot.machine_state_sessions;

DROP INDEX IF EXISTS iot.machine_state_events_cat_idx;
DROP INDEX IF EXISTS iot.machine_state_events_event_uq;
DELETE FROM iot.machine_state_events WHERE event_code IS NOT NULL OR state IS NULL;
ALTER TABLE iot.machine_state_events DROP CONSTRAINT IF EXISTS machine_state_events_state_check;
ALTER TABLE iot.machine_state_events
    DROP COLUMN event_code,
    DROP COLUMN state_category,
    DROP COLUMN transition,
    DROP COLUMN part_id,
    DROP COLUMN lot_id,
    DROP COLUMN event_user,
    DROP COLUMN cause,
    DROP COLUMN event_time,
    ALTER COLUMN state SET NOT NULL,
    ADD CONSTRAINT machine_state_events_state_check CHECK (state IN ('RUN','STOP','UNKNOWN')),
    ADD CONSTRAINT machine_state_events_pkey PRIMARY KEY (machine_code, observed_at);

ALTER TABLE iot.raw_machine_telemetry
    DROP COLUMN event_code,
    DROP COLUMN event_ts_ms,
    DROP COLUMN event_time,
    DROP COLUMN part_id,
    DROP COLUMN lot_id,
    DROP COLUMN event_user,
    DROP COLUMN reject_reason;

COMMIT;
