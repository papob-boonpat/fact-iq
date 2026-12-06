# FactIQ – iSmart OEE

OEE and operator-performance dashboard. React (TypeScript) frontend, Go API.
The delivery plan is in [plan.md](plan.md).

## Run locally

Backend (port 8080):

```bash
cd backend && go run ./cmd/api
```

Frontend (port 5173, proxies `/api` to the backend):

```bash
cd frontend && npm ci && npm run dev
```

Demo accounts: `admin` (sees names, can export reports) and `viewer` (names
masked, no report export). With `npm run dev`, the login screen shows the
password and prefills the form. A built frontend (`npm run build`) does neither;
for a closed demonstration, build it with:

```bash
cd frontend && VITE_DEMO_LOGIN=true npm run build
```

Infrastructure (TimescaleDB, Mosquitto) is defined in `docker-compose.yml`.
`DATA_STORE=postgres` makes the API read it; the worker (`cd backend && go run ./cmd/worker`)
ingests MQTT and syncs TodayERP. Worker settings (`ERP_*`, `MQTT_*`) are in
[.env.example](.env.example).

## Configuration

Settings come from environment variables; see [.env.example](.env.example).
In development the Go programs load the nearest `.env` (working directory or a parent) without overriding variables already set; with `APP_ENV=production` in the real environment they do not read it.

| Variable | Used by | Default | Notes |
| :--- | :--- | :--- | :--- |
| `APP_ENV` | API | `development` | `development` or `production`; other values stop startup. `production` needs HTTPS, see [Sessions](#sessions) |
| `PORT` | API | `8080` | |
| `JWT_SECRET` | API | development value | Required in production, 32+ characters |
| `TOKEN_TTL` | API | `24h` | Token and session cookie lifetime, as a Go duration |
| `CORS_ORIGIN` | API | local dev origins | Comma-separated exact origins (`scheme://host[:port]`). A bare `*`, a missing scheme or a trailing slash stops startup; a wildcard such as `https://*.example.com` starts but never lets a `POST` through. Required in production; set it to the app's own address |
| `ALLOW_DEMO_DATA` | API | `false` | See [Production](#production) |
| `TRUSTED_PROXIES` | API | none | See [Behind a reverse proxy](#behind-a-reverse-proxy) |
| `DATA_STORE` | API | `memory` | `memory` serves the built-in demo data; `postgres` reads the `core`/`erp`/`iot`/`oee` tables through `DATABASE_URL`. Accounts stay the demo ones either way. Most endpoints take an optional `machine` query parameter (default: first active machine); `GET /api/v1/r01/export` also takes `format=csv` (default) or `xlsx` |
| `API_PROXY_TARGET` | Vite dev/preview | `http://localhost:8080` | |
| `VITE_DEMO_LOGIN` | Frontend build | off | Only `true` shows the demo login in a build; `npm run dev` shows it without this. Read from the shell or `frontend/.env*` |

## Production

With `APP_ENV=production` the API **refuses to start**, because its only data
store holds demo data and accounts with a public password. `ALLOW_DEMO_DATA=true`
overrides this, for a closed demonstration only.

Leaving the demo login out of a frontend build is **not** access control: the API
still accepts the demo accounts and their public password whenever it runs.

Users must reach a production setup over **HTTPS**, a closed demonstration
included: the session cookie is `Secure`, so over plain HTTP on a network address
the browser drops it and sign-in fails with a message saying so.

## Sessions

`POST /api/v1/auth/login` returns the user and puts the access token in a cookie.
The token is not in the response body, and page scripts cannot read it.

| Setting | Development | Production |
| :--- | :--- | :--- |
| Cookie name | `factiq_session` | `__Host-factiq_session` |
| Attributes | `HttpOnly`, `SameSite=Strict`, `Path=/` | the same, plus `Secure` |
| Lifetime | `TOKEN_TTL` | `TOKEN_TTL` |

- `POST /api/v1/auth/logout` removes the cookie. If it fails, the app says the
  user is still signed in.
- The frontend and API must share one origin as the browser sees it (a reverse
  proxy, as the Vite proxy does in development). CORS does not allow other origins
  to send the cookie.
- A `POST` sent by a browser from another website gets `403`, unless its origin
  is in `CORS_ORIGIN`. `GET` routes are not checked, so they must never change
  data.
- Over plain HTTP on a network address, the API can only compare the `Origin`
  header with `Host`. The proxy must then pass the browser's `Host` on (nginx:
  `proxy_set_header Host $http_host;`), or `CORS_ORIGIN` must list the app's
  address. The Vite proxy passes it on when the API is local.
- Tools and scripts keep the cookie (`curl -c` and `-b`), or send the token from
  the `Set-Cookie` header as `Authorization: Bearer <token>`, which takes
  precedence over the cookie.

## Security behaviour

| Control | Rule |
| :--- | :--- |
| Login attempts per client address | 20 per minute (IPv6 grouped by /64) |
| Failed logins per account | 10 per 15 minutes; a successful login clears them |
| Concurrent password checks | Half the CPUs; a login waiting over 5s gets `503` |
| Report export | `admin` only (`403` otherwise), derived from the role |

Limit violations return `429` with `Retry-After`. Values are in
`backend/internal/httpapi/loginlimit.go`.

Known limits:

- Users behind one NAT, or on one IPv6 LAN (normally a single /64), also share
  one client limit, so a shift change could hit it.
- Counters are in memory, per API process, and reset on restart.
- Anyone who knows a username can lock it for up to 15 minutes.
- Tokens are not stored on the server. Signing out removes the cookie, but a copy
  of the token works until `TOKEN_TTL` ends; changing `JWT_SECRET` ends all
  sessions.
- Cookies belong to a host name, not a port: in development, other servers on
  `localhost` receive the session cookie too.
- `viewer` can still read the report preview (operator names masked), and the
  A01 CSV is built in the browser from data the user can already see.

### Behind a reverse proxy

By default the client address is the connection's address and forwarding headers
are ignored, so behind a proxy all users share one client limit. To fix that:

1. Make the proxy append the caller to `X-Forwarded-For` (or replace the
   header). In nginx:

   ```nginx
   proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
   ```

2. Set `TRUSTED_PROXIES` to the proxy's address as the API sees it, for example
   `TRUSTED_PROXIES=10.0.0.2`. It takes comma-separated addresses or CIDR ranges;
   list every proxy in a chain. Invalid entries stop startup, as do `/0` and a
   range with host bits set such as `10.0.0.5/8`.
3. Check the request log: `remote_addr` is the proxy and `client_addr` should be
   the user.

**Never list a range that also contains user machines** (such as `10.0.0.0/8` on
a factory network): anyone in it could forge the header and dodge the client
limit. Trusting `127.0.0.1` likewise trusts every process on the API host.

**Never list the address of the Vite dev or preview proxy.** As configured here
it forwards a browser's own `X-Forwarded-For` unchanged.

The header is read from the right, up to the first address that is not a trusted
proxy. `X-Real-IP` and `Forwarded` are not read.

## Sync and administration

| Endpoint | Who | Purpose |
| :--- | :--- | :--- |
| `GET /api/v1/sync/status` | signed in | Last sync and missing days for a machine and month |
| `POST /api/v1/sync/requests` | signed in | Ask for fresh ERP data of a short range (5 per user per 10 minutes) |
| `POST /api/v1/admin/sync` | `admin` | Queue a manual sync of a long range |
| `/api/v1/admin/{machines,calendar,part-standards,devices}` | `admin` | Master data; calendar and part-standards also take `POST .../import` (CSV) |

These need `DATA_STORE=postgres` (`501` otherwise); a `viewer` gets `403`.

## Request validation

An omitted or empty parameter selects the default. A value that breaks these
rules returns `400` with `{"error": "..."}`.

| Input | Endpoints | Accepted values |
| :--- | :--- | :--- |
| `month` | M01 overview, R01 report and export | `YYYY-MM`. A month without data returns no rows (export: `400`); see [Reports](#reports-r01) |
| `date` | M02 detail | One of `available_dates` in the response |
| `issue_type` | A01 issues | `ALL`, `NO_MC`, `NO_QTY_NOTE`, `NO_OUT_TIME`, `OVERLAP_MC`, `DUP_JOB` |
| `dataset` | R01 report and export | `oee_daily`, `erp_scans`, `operators`, `data_issues`, `qc_lots` |
| `sku`, `mc` | U01 operators | Any value; an unknown one matches nothing |
| Login body | Login | One JSON object; username (128 bytes max) and password (256 max) required |

## Reports (R01)

| `dataset` | One row per | Month selects by | Rows in the demo data |
| :--- | :--- | :--- | :--- |
| `oee_daily` | machine day | record month | 2026-08 to 2026-10 |
| `erp_scans` | ERP scan round | scan date | three days in 2026-09 only |
| `operators` | operator | **nothing** (see below) | six operators |
| `data_issues` | data issue | `started_at` | 7 sample rows of the 115 counted, all 2026-10 |
| `qc_lots` | production lot | `prod_date` | 8 sample lots of the 24 counted |

Operator figures are totals with no date, so `operators` returns them for any
well-formed month, and its file name ends in `_all` instead of the month.

`/api/v1/r01/report` returns `columns` (`name`, `numeric`) and `rows` (one string
per column, empty for a missing value). The preview shows those cells and
`/api/v1/r01/export` writes them, with `columns[].name` as the CSV header.
`completeness` is present for `oee_daily` only; `note` says what the rows do not
cover. Operator names are masked for users who may not see them. In the CSV, text
that a spreadsheet would read as a formula is prefixed with `'`.

## Backend layout

```
backend/
  cmd/api/              composition root, server lifecycle
  internal/
    config/             environment parsing and validation
    domain/             entities and JSON contract (no internal dependencies)
    oee/                pure OEE and operator-rate calculations
    privacy/            PDPA masking
    auth/               password verification, access tokens
    ratelimit/          in-memory fixed-window limiter
    service/            use cases and repository interfaces
    repository/memory/  demo data implementing those interfaces
    httpapi/            router, middleware, handlers, CSV encoding
```

Dependencies point inward: `httpapi` → `service` → `domain`. To move to a
database, add a package under `repository/` that implements the interfaces in
`service/ports.go` and wire it in `cmd/api/main.go`.

PII masking is applied in `service`, so a new data store cannot bypass it.

## Frontend layout

See [frontend/README.md](frontend/README.md).

## Checks

```bash
cd backend && gofmt -l . && go vet ./... && go test ./...
```

```bash
cd frontend && npm run lint && npm run build
```
