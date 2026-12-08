---
name: mqtt-erp-debug
description: >-
  Develop, test, or debug IoT Box MQTT ingestion (backend/internal/ingest) and
  TodayERP sync/reconciliation (backend/internal/erp). Use when working on
  machine telemetry, heartbeat status, or ERP data pipelines.
---

# MQTT & TodayERP Integration Workflow (FactIQ)

1. **Read the Source Spec First**
   - Read `factiq_phase_1_dev_spec.md` for the MQTT event payload shape (`jkb/bang_khun_thian/area01/G02/<McCode>/event`; design in `backend/docs/erp-ingestion-plan.md` section 4.A), TodayERP REST API structures, and Phase 1 pilot scope (`S-TW-21`, `S-CT-11`).
   - **Never** copy real IPs, usernames, or passwords from `.env` or `factiq_phase_1_dev_spec.md` into code, tests, or logs.

2. **Verify Scope & Mapping Rules**
   - Subscribe **only** to `jkb/bang_khun_thian/area01/G02/+/event`. Do not ingest legacy `Data`, `Event`, `ProductOK`, `ProductNG`, or `Summary` (production/QC counts come from TodayERP).
   - Pair On/Off events per state category by payload `timestamp` (Unix ms); no heartbeat exists, so never treat silence as a stop.
   - Device attribution must go through `machine_id_mapping` (`<McCode>` / `machineId` -> `target_machines.machine_code`, `macLan1` cross-check via `machine_id_mapping`); unmapped messages are stored raw with `machine_code = NULL`.

3. **Local Run & Verification**
   - Infra services (TimescaleDB, Redis, Mosquitto) are defined in `docker-compose.yml`.
   - Worker entrypoint is `backend/cmd/worker/main.go`.
   - Run unit tests and vet after edits: `cd backend && go test ./... && go vet ./...`
