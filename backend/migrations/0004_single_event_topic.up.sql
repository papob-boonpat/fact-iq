-- FactIQ: single consolidated MQTT event topic (jkb/bang_khun_thian/area01/G02/<McCode>/event).
-- Ten events form five On/Off pairs (Power, Running, Minor Stop, Break Down, Planned Break).
-- Legacy Data/Event rows stay readable; the 90-day retention on raw telemetry still applies.
-- Target: PostgreSQL 16 + TimescaleDB >= 2.13.

BEGIN;

-- Raw rows stay append-only (written with COPY, so no unique index here): the
-- message as received, accepted or rejected. event_ts_ms is the device's Unix ms.
ALTER TABLE iot.raw_machine_telemetry
    ADD COLUMN event_code    TEXT,
    ADD COLUMN event_ts_ms   BIGINT,
    ADD COLUMN event_time    TIMESTAMPTZ,
    ADD COLUMN part_id       TEXT,
    ADD COLUMN lot_id        TEXT,
    ADD COLUMN event_user    TEXT,
    ADD COLUMN reject_reason TEXT;

-- Parsed, attributed, de-duplicated events. This is the source of truth for
-- rebuilding sessions and intervals, and it has no retention policy.
ALTER TABLE iot.machine_state_events DROP CONSTRAINT IF EXISTS machine_state_events_pkey;
ALTER TABLE iot.machine_state_events DROP CONSTRAINT IF EXISTS machine_state_events_state_check;
ALTER TABLE iot.machine_state_events
    ALTER COLUMN state DROP NOT NULL,
    ADD COLUMN event_code     TEXT,
    ADD COLUMN state_category TEXT CHECK (state_category IN ('POWER','RUNNING','MINOR_STOP','BREAKDOWN','PLANNED_BREAK')),
    ADD COLUMN transition     TEXT CHECK (transition IN ('ON','OFF')),
    ADD COLUMN part_id        TEXT,
    ADD COLUMN lot_id         TEXT,
    ADD COLUMN event_user     TEXT,
    ADD COLUMN cause          TEXT,
    ADD COLUMN event_time     TIMESTAMPTZ,
    ADD CONSTRAINT machine_state_events_state_check
        CHECK (state IS NULL OR state IN ('RUN','STOP','UNKNOWN'));
-- Two different events may share a millisecond; the same event twice is a duplicate.
CREATE UNIQUE INDEX machine_state_events_event_uq
    ON iot.machine_state_events (machine_code, observed_at, event_code);
CREATE INDEX machine_state_events_cat_idx
    ON iot.machine_state_events (machine_code, state_category, observed_at DESC);

-- One row per On/Off pair of one category. Audit record; KPIs read the intervals.
CREATE TABLE iot.machine_state_sessions (
    machine_code   TEXT NOT NULL,
    state_category TEXT NOT NULL CHECK (state_category IN ('POWER','RUNNING','MINOR_STOP','BREAKDOWN','PLANNED_BREAK')),
    started_at     TIMESTAMPTZ NOT NULL,
    ended_at       TIMESTAMPTZ,             -- NULL while open
    status         TEXT NOT NULL CHECK (status IN ('OPEN','CLOSED','ORPHAN_OFF','SYNTHETIC_CLOSE')),
    close_reason   TEXT CHECK (close_reason IN ('OFF_EVENT','POWER_OFF','STALE_OPEN')),
    start_part_id  TEXT,
    start_lot_id   TEXT,
    end_part_id    TEXT,
    end_lot_id     TEXT,
    start_user     TEXT,
    end_user       TEXT,
    cause          TEXT,
    duration_sec   INTEGER,                 -- set on close
    PRIMARY KEY (machine_code, state_category, started_at),
    CHECK (ended_at IS NULL OR ended_at >= started_at)
);
SELECT create_hypertable('iot.machine_state_sessions', by_range('started_at', INTERVAL '30 days'));
CREATE INDEX machine_state_sessions_open_idx
    ON iot.machine_state_sessions (machine_code, started_at DESC) WHERE ended_at IS NULL;

-- The exclusive timeline (what Layer 2 reads). reason_code holds the cause of a
-- BREAKDOWN or MINOR_STOP. Legacy 'STOP' rows are still allowed.
ALTER TABLE iot.machine_state_intervals DROP CONSTRAINT IF EXISTS machine_state_intervals_state_check;
ALTER TABLE iot.machine_state_intervals
    ADD COLUMN part_id TEXT,
    ADD COLUMN lot_id  TEXT,
    ADD CONSTRAINT machine_state_intervals_state_check
        CHECK (state IN ('RUN','STOP','UNKNOWN','IDLE','MINOR_STOP','BREAKDOWN','PLANNED_BREAK','OFF'));

-- Time inside ERP sessions by event state. break_min already exists here (the
-- scheduled calendar break), so the PLANNED_BREAK state is event_break_min.
ALTER TABLE oee.daily_machine_oee_snapshots
    ADD COLUMN minor_stop_min  NUMERIC(10,2) NOT NULL DEFAULT 0 CHECK (minor_stop_min >= 0),
    ADD COLUMN breakdown_min   NUMERIC(10,2) NOT NULL DEFAULT 0 CHECK (breakdown_min >= 0),
    ADD COLUMN event_break_min NUMERIC(10,2) NOT NULL DEFAULT 0 CHECK (event_break_min >= 0),
    ADD COLUMN off_min         NUMERIC(10,2) NOT NULL DEFAULT 0 CHECK (off_min >= 0);

DO $$
DECLARE c TEXT;
BEGIN
    FOR c IN SELECT conname FROM pg_constraint
             WHERE conrelid = 'oee.daily_machine_oee_snapshots'::regclass AND contype = 'c'
               AND pg_get_constraintdef(oid) LIKE '%erp_min%unknown_min%'
    LOOP
        EXECUTE format('ALTER TABLE oee.daily_machine_oee_snapshots DROP CONSTRAINT %I', c);
    END LOOP;
END $$;
ALTER TABLE oee.daily_machine_oee_snapshots
    ADD CONSTRAINT daily_machine_snap_time_identity
        CHECK (abs(erp_min - run_min - stop_min - event_break_min - off_min - unknown_min) <= 0.05
               AND stop_min >= minor_stop_min + breakdown_min - 0.05);

COMMIT;
