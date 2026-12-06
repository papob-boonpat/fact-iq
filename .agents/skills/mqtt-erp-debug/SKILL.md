---
name: mqtt-erp-debug
description: >-
  Develop, test, or debug IoT Box MQTT ingestion (backend/internal/ingest) and
  TodayERP sync/reconciliation (backend/internal/erp). Use when working on
  machine telemetry, heartbeat status, or ERP data pipelines.
---

# MQTT & TodayERP Integration Workflow (FactIQ)

1. **Read the Source Spec First**
   - Read `factiq_phase_1_dev_spec.md` for exact MQTT payload shapes (`Data` and `Event` topics), TodayERP REST API structures, and Phase 1 pilot scope (`S-TW-21`, `S-CT-11`).
   - **Never** copy real IPs, usernames, or passwords from `.env` or `factiq_phase_1_dev_spec.md` into code, tests, or logs.

2. **Verify Scope & Mapping Rules**
   - Subscribe **only** to `Data` and `Event` MQTT topics. Do not ingest `ProductOK`, `ProductNG`, or `Summary` (production/QC counts come from TodayERP).
   - Device attribution must go through `machine_id_mapping` (`MACLan1` or `Product.MachineID` -> `target_machines.machine_code`); unmapped messages are stored raw with `machine_code = NULL`.

3. **Local Run & Verification**
   - Infra services (TimescaleDB, Redis, Mosquitto) are defined in `docker-compose.yml`.
   - Worker entrypoint is `backend/cmd/worker/main.go`.
   - Run unit tests and vet after edits: `cd backend && go test ./... && go vet ./...`
