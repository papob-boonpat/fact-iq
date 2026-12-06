-- FactIQ: IoT device mapping and raw telemetry (spec: factiq_phase_1_dev_spec.md).
-- Target: PostgreSQL 16 + TimescaleDB >= 2.13.

BEGIN;


-- Which machine a box belongs to. The box sends Product.MachineID and a MAC;
-- neither is guaranteed to equal the ERP mc_code, so the match is explicit.
-- A message from a device with no row here is stored raw and never attributed.
CREATE TABLE iot.machine_id_mapping (
    device_key   TEXT PRIMARY KEY CHECK (device_key <> ''),   -- MACLan1 or Product.MachineID
    key_kind     TEXT NOT NULL CHECK (key_kind IN ('MAC','MACHINE_ID')),
    machine_code TEXT NOT NULL REFERENCES core.target_machines(machine_code),
    note         TEXT,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- Every Data/Event message as received, attributed or not.
CREATE TABLE iot.raw_machine_telemetry (
    topic        TEXT NOT NULL,
    observed_at  TIMESTAMPTZ NOT NULL,       -- device clock (UTC epoch ms)
    received_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    device_mac   TEXT,
    device_machine_id TEXT,                  -- Product.MachineID / Log.MachineID as sent
    machine_code TEXT,                       -- NULL while the device is unmapped
    state        TEXT CHECK (state IN ('RUN','STOP')),   -- Event rows: NULL
    machine_cause TEXT,                      -- Event.Log.MachineCause
    machine_event TEXT,                      -- Event.Log.MachineEvent
    payload      JSONB NOT NULL
);
SELECT create_hypertable('iot.raw_machine_telemetry', by_range('observed_at', INTERVAL '7 days'));
CREATE INDEX raw_machine_telemetry_machine_idx ON iot.raw_machine_telemetry (machine_code, observed_at DESC);

COMMIT;
