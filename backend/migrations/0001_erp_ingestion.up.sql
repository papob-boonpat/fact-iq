-- FactIQ: ERP ingestion, reconciliation and OEE snapshots.
-- Target: PostgreSQL 16 + TimescaleDB >= 2.13 (uses by_range()).
-- Business dates are Asia/Bangkok dates. Timestamps are TIMESTAMPTZ.
-- Design notes: backend/docs/erp-ingestion-plan.md

BEGIN;

-- The extension stays in public; app objects live in schemas core, erp, iot and oee.
CREATE EXTENSION IF NOT EXISTS timescaledb WITH SCHEMA public;
CREATE SCHEMA IF NOT EXISTS core;
CREATE SCHEMA IF NOT EXISTS erp;
CREATE SCHEMA IF NOT EXISTS iot;
CREATE SCHEMA IF NOT EXISTS oee;

-- ---------------------------------------------------------------------------
-- Configuration
-- ---------------------------------------------------------------------------

CREATE TABLE core.target_machines (
    machine_code    TEXT PRIMARY KEY CHECK (machine_code <> ''),
    machine_name    TEXT NOT NULL DEFAULT '',
    process_name    TEXT NOT NULL DEFAULT '',
    is_active       BOOLEAN NOT NULL DEFAULT TRUE,
    backfill_from   DATE,                       -- NULL: probe ERP for the earliest session
    shift_start     TIME NOT NULL DEFAULT '08:00',
    shift_end       TIME NOT NULL DEFAULT '17:00',
    break_min       NUMERIC(7,2) NOT NULL DEFAULT 60 CHECK (break_min >= 0),
    heartbeat_timeout_sec INTEGER NOT NULL DEFAULT 90 CHECK (heartbeat_timeout_sec > 0),
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    CHECK (shift_end > shift_start)
);

-- Per-day override of the shift template (holiday, extra shift, approved OT).
-- planned_min is NET of breaks; break_min is informational.
CREATE TABLE core.machine_calendar (
    machine_code TEXT NOT NULL REFERENCES core.target_machines(machine_code),
    work_date    DATE NOT NULL,
    planned_min  NUMERIC(7,2) NOT NULL CHECK (planned_min >= 0),
    ot_min       NUMERIC(7,2) CHECK (ot_min >= 0),     -- NULL: derive from ERP sessions
    break_min    NUMERIC(7,2) NOT NULL DEFAULT 0 CHECK (break_min >= 0),
    PRIMARY KEY (machine_code, work_date)
);

-- Standard cycle time, the source of ideal_min. '' machine_code = any machine.
CREATE TABLE core.part_standards (
    part_no      TEXT NOT NULL,
    process_name TEXT NOT NULL,
    machine_code TEXT NOT NULL DEFAULT '',
    valid_from   DATE NOT NULL,
    std_ct_min   NUMERIC(12,6) NOT NULL CHECK (std_ct_min > 0),
    source       TEXT NOT NULL DEFAULT 'MANUAL' CHECK (source IN ('MANUAL', 'ERP')),
    PRIMARY KEY (part_no, process_name, machine_code, valid_from)
);

-- ---------------------------------------------------------------------------
-- Sync control
-- ---------------------------------------------------------------------------

CREATE TABLE erp.erp_sync_runs (
    run_id       BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    trigger_type TEXT NOT NULL CHECK (trigger_type IN ('BACKFILL','SCHEDULED','RECOVERY','MANUAL','ON_DEMAND')),
    machine_code TEXT,
    from_date    DATE,
    to_date      DATE,
    status       TEXT NOT NULL DEFAULT 'RUNNING' CHECK (status IN ('RUNNING','SUCCESS','PARTIAL','FAILED','ABANDONED')),
    rows_upserted     INTEGER NOT NULL DEFAULT 0,
    rows_soft_deleted INTEGER NOT NULL DEFAULT 0,
    lots_failed       INTEGER NOT NULL DEFAULT 0,
    error        TEXT,
    started_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    finished_at  TIMESTAMPTZ,
    CHECK (from_date IS NULL OR to_date IS NULL OR from_date <= to_date)
);
CREATE INDEX erp_sync_runs_recent_idx ON erp.erp_sync_runs (started_at DESC);

-- One checkpoint per resource and machine.
CREATE TABLE erp.erp_sync_state (
    resource            TEXT NOT NULL CHECK (resource IN ('work_sessions')),
    machine_code        TEXT NOT NULL REFERENCES core.target_machines(machine_code),
    backfill_from       DATE,
    backfill_next_month DATE CHECK (extract(day FROM backfill_next_month) = 1),
    backfill_done_at    TIMESTAMPTZ,
    last_success_at     TIMESTAMPTZ,   -- start time of the last fully successful auto/recovery run
    last_attempt_at     TIMESTAMPTZ,
    last_run_id         BIGINT REFERENCES erp.erp_sync_runs(run_id),
    consecutive_failures INTEGER NOT NULL DEFAULT 0,
    last_error          TEXT,
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (resource, machine_code)
);

-- Which machine days have ever been fetched; "no rows" differs from "never synced".
CREATE TABLE erp.erp_synced_days (
    machine_code TEXT NOT NULL REFERENCES core.target_machines(machine_code),
    work_date    DATE NOT NULL,
    synced_at    TIMESTAMPTZ NOT NULL,
    run_id       BIGINT NOT NULL REFERENCES erp.erp_sync_runs(run_id),
    PRIMARY KEY (machine_code, work_date)
);

-- Queue for manual and on-demand syncs, written by the API (POST only).
CREATE TABLE erp.erp_sync_requests (
    request_id   BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    kind         TEXT NOT NULL CHECK (kind IN ('MANUAL','ON_DEMAND')),
    machine_code TEXT NOT NULL REFERENCES core.target_machines(machine_code),
    from_date    DATE NOT NULL,
    to_date      DATE NOT NULL,
    status       TEXT NOT NULL DEFAULT 'QUEUED' CHECK (status IN ('QUEUED','RUNNING','DONE','FAILED')),
    requested_by TEXT NOT NULL,
    attempts     INTEGER NOT NULL DEFAULT 0,
    run_id       BIGINT REFERENCES erp.erp_sync_runs(run_id),
    error        TEXT,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    finished_at  TIMESTAMPTZ,
    CHECK (from_date <= to_date)
);
-- Identical requests that are still active collapse into one.
CREATE UNIQUE INDEX erp_sync_requests_active_uq
    ON erp.erp_sync_requests (machine_code, from_date, to_date)
    WHERE status IN ('QUEUED','RUNNING');
CREATE INDEX erp_sync_requests_queue_idx
    ON erp.erp_sync_requests (kind, created_at) WHERE status = 'QUEUED';

-- ---------------------------------------------------------------------------
-- Layer 1: raw ERP mirror. Plain tables on purpose: a hypertable would force
-- the time column into the unique key and break ON CONFLICT (erp_row_id).
-- payload holds the row exactly as received; typed columns are cleaned copies.
-- erp_row_id is the ERP "id", or "h:<sha256>" while ERP sends none.
-- ---------------------------------------------------------------------------

CREATE TABLE erp.erp_raw_work_sessions (
    erp_row_id    TEXT PRIMARY KEY CHECK (erp_row_id <> ''),
    machine_code  TEXT,
    lot_no        TEXT,
    job_no        TEXT,
    part_no       TEXT,
    part_name     TEXT,                 -- HTML entities decoded
    process_name  TEXT,
    employee_id   TEXT,
    employee_name TEXT,                 -- PII: mask in the service layer
    started_at    TIMESTAMPTZ,
    ended_at      TIMESTAMPTZ,          -- NULL = not clocked out
    started_date  DATE GENERATED ALWAYS AS ((started_at AT TIME ZONE 'Asia/Bangkok')::date) STORED,
    finish_qty    BIGINT,               -- NULL <> 0
    actual_ct_min NUMERIC(12,6),        -- NULL <> 0
    note          TEXT,                 -- '' stored as NULL
    payload       JSONB NOT NULL,
    payload_hash  TEXT NOT NULL,
    is_deleted    BOOLEAN NOT NULL DEFAULT FALSE,
    deleted_at    TIMESTAMPTZ,
    first_seen_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    last_seen_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    last_changed_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    last_seen_run_id BIGINT NOT NULL REFERENCES erp.erp_sync_runs(run_id)
);
CREATE INDEX erp_raw_ws_machine_date_idx  ON erp.erp_raw_work_sessions (machine_code, started_date) WHERE NOT is_deleted;
CREATE INDEX erp_raw_ws_machine_time_idx  ON erp.erp_raw_work_sessions (machine_code, started_at, ended_at) WHERE NOT is_deleted;
CREATE INDEX erp_raw_ws_lot_idx           ON erp.erp_raw_work_sessions (lot_no) WHERE NOT is_deleted;
CREATE INDEX erp_raw_ws_open_idx          ON erp.erp_raw_work_sessions (machine_code, started_date) WHERE ended_at IS NULL AND NOT is_deleted;

CREATE TABLE erp.erp_raw_daily_plans (
    erp_row_id    TEXT PRIMARY KEY CHECK (erp_row_id <> ''),
    job_no        TEXT NOT NULL,        -- deliberately NOT unique
    plan_date     DATE,
    machine_code  TEXT,
    part_no       TEXT,
    part_name     TEXT,
    process_name  TEXT,
    planned_qty   BIGINT,
    std_ct_min    NUMERIC(12,6),
    payload       JSONB NOT NULL,
    payload_hash  TEXT NOT NULL,
    is_deleted    BOOLEAN NOT NULL DEFAULT FALSE,
    deleted_at    TIMESTAMPTZ,
    first_seen_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    last_seen_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    last_changed_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    last_seen_run_id BIGINT NOT NULL REFERENCES erp.erp_sync_runs(run_id)
);
CREATE INDEX erp_raw_dp_job_idx  ON erp.erp_raw_daily_plans (job_no) WHERE NOT is_deleted;
CREATE INDEX erp_raw_dp_date_idx ON erp.erp_raw_daily_plans (plan_date) WHERE NOT is_deleted;

CREATE TABLE erp.erp_raw_quality_results (
    erp_row_id    TEXT PRIMARY KEY CHECK (erp_row_id <> ''),
    lot_no        TEXT NOT NULL,
    part_no       TEXT,
    part_name     TEXT,
    process_name  TEXT,
    defect_name   TEXT,
    feed_qty      BIGINT,               -- repeated on every defect row; never collapsed here
    ng_qty        BIGINT,
    recorded_on   TIMESTAMPTZ,
    payload       JSONB NOT NULL,
    payload_hash  TEXT NOT NULL,
    is_deleted    BOOLEAN NOT NULL DEFAULT FALSE,
    deleted_at    TIMESTAMPTZ,
    first_seen_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    last_seen_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    last_changed_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    last_seen_run_id BIGINT NOT NULL REFERENCES erp.erp_sync_runs(run_id)
);
CREATE INDEX erp_raw_qr_group_idx ON erp.erp_raw_quality_results (lot_no, part_no, process_name) WHERE NOT is_deleted;

-- ---------------------------------------------------------------------------
-- IoT telemetry (hypertables)
-- ---------------------------------------------------------------------------

CREATE TABLE iot.machine_state_events (
    machine_code TEXT NOT NULL,
    observed_at  TIMESTAMPTZ NOT NULL,     -- device clock
    state        TEXT NOT NULL CHECK (state IN ('RUN','STOP','UNKNOWN')),
    reason_code  TEXT,
    seq          BIGINT,
    received_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (machine_code, observed_at)
);
SELECT create_hypertable('iot.machine_state_events', by_range('observed_at', INTERVAL '7 days'));

-- Derived from events. Time not covered by any interval is UNKNOWN.
CREATE TABLE iot.machine_state_intervals (
    machine_code TEXT NOT NULL,
    started_at   TIMESTAMPTZ NOT NULL,
    ended_at     TIMESTAMPTZ NOT NULL,     -- open interval: last heartbeat seen
    state        TEXT NOT NULL CHECK (state IN ('RUN','STOP','UNKNOWN')),
    reason_code  TEXT,
    PRIMARY KEY (machine_code, started_at),
    CHECK (ended_at >= started_at)
);
SELECT create_hypertable('iot.machine_state_intervals', by_range('started_at', INTERVAL '30 days'));
CREATE INDEX machine_state_intervals_run_idx
    ON iot.machine_state_intervals (machine_code, started_at DESC, ended_at) WHERE state = 'RUN';

-- ---------------------------------------------------------------------------
-- Layer 2: audit
-- ---------------------------------------------------------------------------

CREATE TABLE oee.a01_audit_issues (
    issue_id     BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    issue_type   TEXT NOT NULL CHECK (issue_type IN ('NO_MC','NO_QTY_NOTE','NO_OUT_TIME','OVERLAP_MC','DUP_JOB')),
    source_table TEXT NOT NULL CHECK (source_table IN ('erp_raw_work_sessions','erp_raw_daily_plans')),
    erp_row_id   TEXT NOT NULL,            -- the row to fix in TodayERP
    related_row_ids TEXT[] NOT NULL DEFAULT '{}',
    lot_no       TEXT,
    machine_code TEXT,
    employee_id  TEXT,
    employee_name TEXT,
    started_at   TIMESTAMPTZ,
    detail       TEXT NOT NULL,
    status       TEXT NOT NULL DEFAULT 'OPEN' CHECK (status IN ('OPEN','RESOLVED')),
    first_detected_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    last_detected_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    resolved_at  TIMESTAMPTZ,
    UNIQUE (issue_type, source_table, erp_row_id)
);
CREATE INDEX a01_open_type_idx    ON oee.a01_audit_issues (issue_type, started_at DESC) WHERE status = 'OPEN';
CREATE INDEX a01_open_machine_idx ON oee.a01_audit_issues (machine_code, started_at DESC) WHERE status = 'OPEN';
CREATE INDEX a01_open_lot_idx     ON oee.a01_audit_issues (lot_no) WHERE status = 'OPEN';

-- ---------------------------------------------------------------------------
-- Layer 2: curated. '' means "ERP sent none" in key columns.
-- ---------------------------------------------------------------------------

CREATE TABLE oee.lot_quality_summaries (
    lot_no        TEXT NOT NULL,
    part_no       TEXT NOT NULL DEFAULT '',
    process_name  TEXT NOT NULL DEFAULT '',
    q_status      TEXT NOT NULL CHECK (q_status IN ('COMPLETE','PENDING_QC','OUT_OF_RANGE')),
    feed_qty      BIGINT CHECK (feed_qty >= 0),    -- counted once per group
    ng_qty        BIGINT CHECK (ng_qty >= 0),      -- SUM over defect rows
    defect_rows   INTEGER NOT NULL DEFAULT 0,
    main_defect   TEXT,
    feed_conflict BOOLEAN NOT NULL DEFAULT FALSE,  -- rows disagreed on feed_qty; MAX used
    ng_incomplete BOOLEAN NOT NULL DEFAULT FALSE,  -- some row had NULL ng_qty
    ng_over_feed  BOOLEAN NOT NULL DEFAULT FALSE,  -- ng_qty > feed_qty: held as not complete
    first_recorded_on TIMESTAMPTZ,
    last_recorded_on  TIMESTAMPTZ,
    first_production_date DATE,
    last_production_date  DATE,
    computed_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (lot_no, part_no, process_name),
    -- Missing QC is never stored as zero defects.
    CHECK ((q_status = 'COMPLETE' AND feed_qty IS NOT NULL AND ng_qty IS NOT NULL AND ng_qty <= feed_qty)
        OR (q_status <> 'COMPLETE' AND ng_qty IS NULL))
);
CREATE INDEX lot_quality_pending_idx ON oee.lot_quality_summaries (last_production_date) WHERE q_status = 'PENDING_QC';

CREATE TABLE oee.production_lots (
    production_date DATE NOT NULL,          -- Bangkok date of session started_at
    machine_code    TEXT NOT NULL REFERENCES core.target_machines(machine_code),
    lot_no          TEXT NOT NULL,
    part_no         TEXT NOT NULL DEFAULT '',
    process_name    TEXT NOT NULL DEFAULT '',
    part_name       TEXT,
    first_started_at TIMESTAMPTZ NOT NULL,
    last_ended_at    TIMESTAMPTZ,
    session_count    INTEGER NOT NULL,
    unclosed_count   INTEGER NOT NULL DEFAULT 0,
    operator_count   INTEGER NOT NULL,
    planned_qty      BIGINT,                -- NULL = no plan row
    plan_status      TEXT NOT NULL CHECK (plan_status IN ('OK','MISSING','DUPLICATE_JOB')),
    finish_qty       BIGINT,                -- NULL = no session reported a quantity
    erp_min          NUMERIC(10,2) NOT NULL DEFAULT 0,  -- apportioned: sums to the machine day
    run_min          NUMERIC(10,2) NOT NULL DEFAULT 0,  -- apportioned: sums to the machine day
    rated_run_min    NUMERIC(10,2) NOT NULL DEFAULT 0,
    std_ct_min       NUMERIC(12,6),
    ideal_min        NUMERIC(12,2),         -- NULL = no standard cycle time
    q_status         TEXT NOT NULL CHECK (q_status IN ('COMPLETE','PENDING_QC','OUT_OF_RANGE')),
    qc_share         NUMERIC(9,8) CHECK (qc_share BETWEEN 0 AND 1),
    feed_qty         BIGINT,                -- allocated from lot_quality_summaries
    ng_qty           BIGINT,
    computed_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (production_date, machine_code, lot_no, part_no, process_name)
);
CREATE INDEX production_lots_lot_idx     ON oee.production_lots (lot_no, part_no, process_name);
CREATE INDEX production_lots_machine_idx ON oee.production_lots (machine_code, production_date);

-- Operator share of each curated lot row; source of operator snapshots and of
-- distinct lot counts over a period.
CREATE TABLE oee.lot_operator_contributions (
    production_date DATE NOT NULL,
    machine_code    TEXT NOT NULL,
    lot_no          TEXT NOT NULL,
    part_no         TEXT NOT NULL DEFAULT '',
    process_name    TEXT NOT NULL DEFAULT '',
    employee_id     TEXT NOT NULL,
    session_count   INTEGER NOT NULL,
    work_min        NUMERIC(10,2) NOT NULL,   -- this operator's own intervals
    rated_work_min  NUMERIC(10,2) NOT NULL,
    finish_qty      BIGINT,
    rated_qty       BIGINT,
    ideal_min       NUMERIC(12,2),
    is_solo_lot     BOOLEAN NOT NULL,         -- one operator over the whole lot group
    qc_share        NUMERIC(9,8) CHECK (qc_share BETWEEN 0 AND 1),
    alloc_feed_qty  NUMERIC(14,4),            -- solo: exact; otherwise estimated
    alloc_ng_qty    NUMERIC(14,4),
    PRIMARY KEY (production_date, machine_code, lot_no, part_no, process_name, employee_id),
    FOREIGN KEY (production_date, machine_code, lot_no, part_no, process_name)
        REFERENCES oee.production_lots ON DELETE CASCADE
);
CREATE INDEX lot_operator_employee_idx ON oee.lot_operator_contributions (employee_id, production_date);

-- Machine days waiting for recalculation.
CREATE TABLE oee.recompute_queue (
    machine_code    TEXT NOT NULL,
    production_date DATE NOT NULL,
    generation      BIGINT NOT NULL DEFAULT 1,  -- bumped on every new mark
    reason          TEXT NOT NULL,
    enqueued_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    claimed_at      TIMESTAMPTZ,
    attempts        INTEGER NOT NULL DEFAULT 0,
    last_error      TEXT,
    PRIMARY KEY (machine_code, production_date)
);
CREATE INDEX recompute_queue_order_idx ON oee.recompute_queue (enqueued_at);

-- ---------------------------------------------------------------------------
-- Layer 3: snapshots. Numerators and denominators only, no percentages.
-- Plain tables: 200 machines x 365 days is about 73k rows a year.
-- ---------------------------------------------------------------------------

CREATE TABLE oee.daily_machine_oee_snapshots (
    snapshot_date DATE NOT NULL,
    machine_code  TEXT NOT NULL REFERENCES core.target_machines(machine_code),
    planned_min   NUMERIC(10,2) NOT NULL CHECK (planned_min >= 0),  -- net of breaks
    ot_min        NUMERIC(10,2) NOT NULL CHECK (ot_min >= 0),
    break_min     NUMERIC(10,2) NOT NULL CHECK (break_min >= 0),
    erp_min       NUMERIC(10,2) NOT NULL CHECK (erp_min >= 0),      -- union of sessions
    run_min       NUMERIC(10,2) NOT NULL CHECK (run_min >= 0),      -- RUN within sessions
    stop_min      NUMERIC(10,2) NOT NULL CHECK (stop_min >= 0),
    unknown_min   NUMERIC(10,2) NOT NULL CHECK (unknown_min >= 0),
    run_outside_erp_min NUMERIC(10,2) NOT NULL DEFAULT 0,
    total_qty     BIGINT NOT NULL DEFAULT 0,
    ideal_min     NUMERIC(12,2) NOT NULL DEFAULT 0,
    rated_run_min NUMERIC(10,2) NOT NULL DEFAULT 0,   -- P denominator
    unrated_qty   BIGINT NOT NULL DEFAULT 0,          -- no standard, or unclosed session
    feed_qty      BIGINT,                             -- NULL = no QC yet
    good_qty      BIGINT,
    ng_qty        BIGINT,
    qc_covered_qty BIGINT NOT NULL DEFAULT 0,         -- output belonging to lots with QC
    q_status      TEXT NOT NULL CHECK (q_status IN ('COMPLETE','PARTIAL','PENDING_QC','OUT_OF_RANGE','NO_OUTPUT')),
    telemetry_status TEXT NOT NULL CHECK (telemetry_status IN ('COMPLETE','PARTIAL','NONE')),
    session_count  INTEGER NOT NULL DEFAULT 0,
    unclosed_count INTEGER NOT NULL DEFAULT 0,
    calc_version   INTEGER NOT NULL,
    computed_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (snapshot_date, machine_code),
    CHECK ((feed_qty IS NULL AND good_qty IS NULL AND ng_qty IS NULL)
        OR (feed_qty IS NOT NULL AND ng_qty IS NOT NULL AND good_qty = feed_qty - ng_qty)),
    CHECK (abs(erp_min - run_min - stop_min - unknown_min) <= 0.05)
);
CREATE INDEX daily_machine_snap_machine_idx ON oee.daily_machine_oee_snapshots (machine_code, snapshot_date);

CREATE TABLE oee.daily_operator_snapshots (
    snapshot_date DATE NOT NULL,
    employee_id   TEXT NOT NULL,
    part_no       TEXT NOT NULL DEFAULT '',
    process_name  TEXT NOT NULL DEFAULT '',
    machine_code  TEXT NOT NULL REFERENCES core.target_machines(machine_code),
    employee_name TEXT,
    session_count INTEGER NOT NULL,
    lot_count     INTEGER NOT NULL,
    work_min      NUMERIC(10,2) NOT NULL,
    rated_work_min NUMERIC(10,2) NOT NULL,
    total_qty     BIGINT NOT NULL,
    rated_qty     BIGINT NOT NULL,
    ideal_min     NUMERIC(12,2) NOT NULL,
    -- (A) exact: lots with a single operator
    solo_lot_count INTEGER NOT NULL DEFAULT 0,
    solo_feed_qty  NUMERIC(14,4),
    solo_ng_qty    NUMERIC(14,4),
    -- (B) estimated: shared lots split by output share. B = solo + shared_est.
    shared_lot_count    INTEGER NOT NULL DEFAULT 0,
    shared_est_feed_qty NUMERIC(14,4),
    shared_est_ng_qty   NUMERIC(14,4),
    pending_qc_qty BIGINT NOT NULL DEFAULT 0,
    calc_version   INTEGER NOT NULL,
    computed_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (snapshot_date, employee_id, part_no, process_name, machine_code),
    CHECK ((solo_feed_qty IS NULL) = (solo_ng_qty IS NULL)),
    CHECK ((shared_est_feed_qty IS NULL) = (shared_est_ng_qty IS NULL))
);
CREATE INDEX daily_operator_snap_emp_idx     ON oee.daily_operator_snapshots (employee_id, snapshot_date);
CREATE INDEX daily_operator_snap_part_idx    ON oee.daily_operator_snapshots (part_no, process_name, snapshot_date);
CREATE INDEX daily_operator_snap_machine_idx ON oee.daily_operator_snapshots (machine_code, snapshot_date);

-- Monthly roll-up: sums only. Mirrors oee.Aggregate: Q uses COMPLETE days only,
-- and days without telemetry are left out of A and P.
CREATE VIEW oee.v_monthly_machine_oee AS
SELECT machine_code,
       date_trunc('month', snapshot_date)::date AS month,
       count(*) FILTER (WHERE (telemetry_status <> 'NONE' AND planned_min + ot_min > 0)
                           OR total_qty > 0)                          AS work_days,
       count(*) FILTER (WHERE q_status = 'COMPLETE')                          AS qc_complete_days,
       count(*) FILTER (WHERE q_status <> 'COMPLETE' AND total_qty > 0)       AS pending_days,
       sum(run_min)               FILTER (WHERE telemetry_status <> 'NONE')   AS a_num,
       sum(planned_min + ot_min)  FILTER (WHERE telemetry_status <> 'NONE')   AS a_den,
       sum(ideal_min)             FILTER (WHERE telemetry_status <> 'NONE')   AS p_num,
       sum(rated_run_min)         FILTER (WHERE telemetry_status <> 'NONE')   AS p_den,
       sum(good_qty)              FILTER (WHERE q_status = 'COMPLETE')        AS q_num,
       sum(feed_qty)              FILTER (WHERE q_status = 'COMPLETE')        AS q_den,
       sum(total_qty)                                                         AS total_qty,
       sum(erp_min)                                                           AS erp_min,
       sum(run_min)                                                           AS run_min
FROM oee.daily_machine_oee_snapshots
GROUP BY machine_code, date_trunc('month', snapshot_date);

-- Pilot machines.
INSERT INTO core.target_machines (machine_code) VALUES ('S-TW-21'), ('S-CT-11')
ON CONFLICT DO NOTHING;

COMMIT;
