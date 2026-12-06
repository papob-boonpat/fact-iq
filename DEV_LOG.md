# FactIQ — Development Log

> Record only milestones, completed features, significant bugs (root cause + fix), and design/schema decisions.
> Skip small tweaks (use `git log` instead) and never put credentials or secrets in this file.

## Format
```markdown
### YYYY-MM-DD — <Short Title>
- **Summary:** What was done / current status
- **Decision / Root Cause:** Why this approach was chosen, or the root cause of the problem
- **Next:** What to do next (if anything)
```

### 2026-12-06 — Split DB objects into per-area schemas (nothing in public)
- **Summary:** Edited `0001`/`0002` (up and down) so every table and view is created and referenced through a schema: `core` (target_machines, machine_calendar, part_standards, schema_migrations), `erp` (erp_* tables), `iot` (machine_id_mapping, raw_machine_telemetry, machine_state_events and machine_state_intervals, the last three being hypertables), `oee` (lot, audit, queue and snapshot tables, plus `v_monthly_machine_oee`). `cmd/migrate` keeps its version table at `core.schema_migrations`, and the queries in `internal/ingest/store.go` now use the `iot.`/`core.` prefixes. Applied 0001–0002 to an empty dev DB: 22 tables, 3 hypertables, pilot machines S-TW-21 and S-CT-11 seeded.
- **Decision / Root Cause:** App objects must not live in `public`. Every name is schema-qualified instead of relying on `search_path`, so it is explicit and does not affect other connections. The timescaledb extension stays in `public`. Edited 0001/0002 in place rather than adding a 0003, because the dev DB held no data.
- **Next:** Any database migrated with the old files must be reset first. External tools (psql, BI) need the schema prefix. Put new tables (0003 onward) in the schema that fits their area.
