-- Raw MQTT telemetry holds device payloads and is only needed to rebuild
-- machine_state_intervals, so keep 90 days. The curated intervals stay.
BEGIN;

SELECT add_retention_policy('iot.raw_machine_telemetry', INTERVAL '90 days', if_not_exists => TRUE);

COMMIT;
