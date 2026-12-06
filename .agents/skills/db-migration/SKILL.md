---
name: db-migration
description: >-
  Create and verify PostgreSQL / TimescaleDB SQL migrations in backend/migrations/
  and update corresponding Go repository/domain structs. Use when adding or modifying
  database tables, indexes, or hypertables.
---

# Database Migration Workflow (FactIQ)

1. **Inspect Existing Migrations First**
   - List and read existing files in `backend/migrations/` (`0001_...`, `0002_...`) to see the next version number and conventions.
   - Check `backend/internal/repository/` and `backend/internal/domain/` for affected structs/queries.

2. **Create Paired Migration Files**
   - Create `backend/migrations/<NNNN>_<snake_case_name>.up.sql` and `.down.sql`.
   - Wrap DDL in `BEGIN; ... COMMIT;`.
   - For time-series tables on TimescaleDB (>= 2.13), use `SELECT create_hypertable('<table>', by_range('<time_col>', INTERVAL '7 days'));` and add a `(machine_code, <time_col> DESC)` index where applicable.
   - Remember `backend/cmd/migrate` intentionally has **no** `down` subcommand (`.down.sql` is only run manually).

3. **Update Go Layer & Verify**
   - Update `backend/internal/domain/` and `backend/internal/repository/` to match exact column names and nullability.
   - Check migration status (if DB is running): `cd backend && go run ./cmd/migrate status`
   - Apply pending migrations (when appropriate): `cd backend && go run ./cmd/migrate`
   - Run tests: `cd backend && go test ./... && go vet ./...`
