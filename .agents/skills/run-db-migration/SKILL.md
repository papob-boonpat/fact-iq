---
name: run-db-migration
description: >-
  Apply and verify existing pending PostgreSQL / TimescaleDB migrations in
  backend/migrations/ using backend/cmd/migrate without creating new migration
  files. Use when the user asks to run, apply, or check the status of current
  database migrations.
---

# Run Current Database Migrations (FactIQ)

Use this workflow to apply or inspect **existing** migrations in `backend/migrations/`. Do **not** create new `.up.sql` or `.down.sql` files in this workflow.

## 1. Pre-flight Checks

1. Verify `timescaledb` is running (if using local Docker):
   ```bash
   docker compose ps timescaledb
   ```
   If it is not running, start it:
   ```bash
   docker compose up -d timescaledb
   ```
2. Ensure `.env` (or the shell environment) defines `DATABASE_URL` and `TARGET_MACHINES` (required by `config.LoadWorker()` in `backend/cmd/migrate`). Never print or log `.env` credentials.

## 2. Check Migration Status

Run from `backend/`:
```bash
cd backend && go run ./cmd/migrate status
```
- Lists each `*.up.sql` file as `applied` or `PENDING` against `core.schema_migrations` without modifying the database.
- If all migrations are already `applied`, stop and report that the database is up to date.

## 3. Apply Pending Migrations

Run from `backend/`:
```bash
cd backend && go run ./cmd/migrate
```
- `cmd/migrate` acquires `pg_advisory_lock(7461001)`, executes each pending `*.up.sql` in filename order, and records it in `core.schema_migrations`.
- `cmd/migrate` intentionally has **no** `down` subcommand. Never run `*.down.sql` files unless the user explicitly asks to roll back and confirms data loss.

## 4. Verify

Re-run the status check to confirm no migrations remain `PENDING`:
```bash
cd backend && go run ./cmd/migrate status
```
