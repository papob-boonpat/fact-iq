BEGIN;

SELECT remove_retention_policy('iot.raw_machine_telemetry', if_exists => TRUE);

COMMIT;
