# FactIQ – iSmart OEE (Project Rules)

OEE and operator-performance dashboard: Go API/Worker + React (TypeScript) frontend + PostgreSQL/TimescaleDB + MQTT (IoT Box) + TodayERP.

## Project Map
- `backend/` — Go 1.27 (`cmd/{api,migrate,worker}`, `internal/`, `migrations/`)
- `frontend/` — React 19 + TypeScript + Vite 8 + Tailwind CSS v4 (`src/{app,features,shared}`)
- `infra/` & `docker-compose.yml` — TimescaleDB, Redis, Mosquitto setup

## Reference Docs (Read on demand only)
- Auth, Session Cookie, CORS, Env vars -> `README.md`
- Phase 1 Pilot (`S-TW-21`, `S-CT-11`), MQTT payloads, TodayERP -> `factiq_phase_1_dev_spec.md` (gitignored, local only)
- Delivery roadmap -> `plan.md`

## Token & Search Hygiene (DO NOT READ)
- **Never** read, grep, or inspect `FactIQ – iSmart OEE-light.html` (~3.6 MB), `frontend/dist/`, `frontend/node_modules/`, or `frontend/package-lock.json` unless explicitly instructed by the user.

## Core Guardrails
- **Secrets:** Never copy credentials, tokens, or internal IPs/passwords from `.env` or `factiq_phase_1_dev_spec.md` into code, tests, docs, or `DEV_LOG.md`.
- **Auth & Security:** Preserve `HttpOnly` + `SameSite=Strict` session cookies (`factiq_session` / `__Host-factiq_session`), `CORS_ORIGIN` checks, rate limits (`backend/internal/httpapi/loginlimit.go`), and RBAC (`admin` vs `viewer` masking & export `403`). Never mutate state on `GET` routes.
- **Phase 1 Scope:** Pilot target machines are `S-TW-21` and `S-CT-11`. IoT MQTT subscribes only to `jkb/bang_khun_thian/area01/G02/+/event` (one consolidated per-machine event topic, 5 On/Off state pairs); production/QC counts come from TodayERP.
- **Read Before Write:** Always read the relevant files (including `backend/migrations/` before writing SQL/structs) rather than guessing column names or API shapes.
- **Verify Before Done:** Run the relevant test/lint/build commands after your final edit and report only observed results.

## Work Log Policy (`DEV_LOG.md`)
- **Do NOT** append task logs to `AGENTS.md` or `CLAUDE.md`.
- Update `DEV_LOG.md` **only** when completing a feature, fixing a non-trivial bug, changing DB schema/API contracts, or when explicitly asked.
- Keep entries brief: Date, Summary, Root Cause / Decision (why), and Next Steps. Never list every edited line (use `git log` for that).
