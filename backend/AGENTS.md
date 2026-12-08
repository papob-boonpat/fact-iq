# FactIQ Backend Rules (Go)

## Stack & Layout
- Go 1.27 (`go.mod`): `chi/v5`, `pgx/v5`, `paho.mqtt.golang`, `golang-jwt/jwt/v5`. Prefer stdlib + existing dependencies; avoid adding new libraries without a clear need.
- Entrypoints: `cmd/api`, `cmd/worker`, `cmd/migrate`.
- Packages under `internal/`: `auth`, `config`, `domain`, `erp`, `httpapi`, `ingest`, `oee`, `privacy`, `ratelimit`, `repository`, `service`.

## Conventions & Constraints
- **Database & Migrations:** Every schema change requires paired `.up.sql` and `.down.sql` files in `migrations/`. Always check existing migrations before writing SQL or mapping rows. For TimescaleDB hypertable queries, filter by timestamp bounds.
- **MQTT & External Calls:** `ingest` subscribes only to `jkb/bang_khun_thian/area01/G02/+/event` (machine from `<McCode>`, state pairs paired by payload `timestamp`); never the legacy `Data`, `Event`, `ProductOK`, `ProductNG`, `Summary` topics. Always pass `context.Context` with timeouts/cancellation for DB, MQTT, and TodayERP HTTP calls.
- **Security & Privacy:** Keep role-based masking (`internal/privacy`) and `admin`-only report export enforced on the server (`403` for `viewer`). Never log tokens, passwords, or raw secrets.

## Verification
After any Go code edit, run from `backend/`:
```bash
go test ./... && go vet ./...
```
