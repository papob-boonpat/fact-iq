# FactIQ: Ingestion, Reconciliation and OEE Engine

Status: **design plus compiling skeleton**. Nothing connects to TodayERP,
PostgreSQL or MQTT yet.

| Deliverable                  | Where                                                                                                                                                                                                                                                 |
| :--------------------------- | :---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Migration SQL                | [0001_erp_ingestion.up.sql](../migrations/0001_erp_ingestion.up.sql), [down](../migrations/0001_erp_ingestion.down.sql), [0002_iot_devices.up.sql](../migrations/0002_iot_devices.up.sql). **Never executed**: no PostgreSQL on the authoring machine |
| Go packages and interfaces   | [cmd/worker](../cmd/worker/main.go), [internal/erp](../internal/erp), [internal/ingest](../internal/ingest)                                                                                                                                           |
| Checklist and test scenarios | sections 8 and 9                                                                                                                                                                                                                                      |

## 1. Confirm before implementing

Sample responses from TodayERP and the factory IoT box exist in the project
specs, leaving the following items to confirm or keep configurable because
items 1-6, 9, and 10 can change the schema or the figures.

| #   | Assumption / Locked Default                                                                                                                                                                                                                                                         | If wrong                                                                                                                                                                                                                    |
| :-- | :---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | :-------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| 1   | `job_no` (daily plans) holds the same value as `lot_no` (sessions)                                                                                                                                                                                                                  | Add a mapping; plans and `DUP_JOB` are re-keyed                                                                                                                                                                             |
| 2   | JSON field names match real samples (`work-sessions.php`, `quality-results.php`, `daily-plans.php`); envelope `{"data":[], "page", "limit", "total", "total_pages"}`; paging parameter `page`. Confirm whether TodaySoft has added persistent row `"id"` to all three endpoints     | Adjust types and `client.page`. `payload` keeps every raw row, so columns can be re-derived; deterministic SHA-256 fallback keys remain active until `"id"` is present                                                      |
| 3   | Standard cycle time comes from `part_standards`, else a plan field `std_ct_min`. `actual_ct_min` is stored but is **not** a standard                                                                                                                                                | Without a standard, P and operator "% of standard" cannot be computed                                                                                                                                                       |
| 4   | Planned time is the shift template on `target_machines` (overridable per day in `machine_calendar`). `planned_min` is **net of breaks**; `ot_min` is session time outside the shift. Defaults 08:00-17:00 with 60 min break are placeholders                                        | Availability changes                                                                                                                                                                                                        |
| 5   | `finish_qty`, `employee_id`, `part_no`, `process_name` are on work sessions                                                                                                                                                                                                         | Operator snapshots need another source                                                                                                                                                                                      |
| 6   | `from_date`/`to_date` filter on `started_at` (inclusive bounds)                                                                                                                                                                                                                     | Soft-delete scope must follow the real filter                                                                                                                                                                               |
| 7   | Authentication is a bearer token (`Authorization: Bearer <token>`) or `X-API-Key`                                                                                                                                                                                                   | Change `client.HTTP.get`                                                                                                                                                                                                    |
| 8   | Zone-less ERP times are Bangkok wall clock (`Asia/Bangkok`, `+07:00`)                                                                                                                                                                                                               |                                                                                                                                                                                                                             |
| 9   | Factory IoT box publishes **one consolidated topic per machine**: `jkb/bang_khun_thian/area01/G02/<McCode>/event` (flat JSON: `timestamp`, `macLan1`, `machineId`, `event`, `eventTime`, `partId`, `lotId`, `user`, `cause`). Ten `event` values form five On/Off state pairs (Power, Running, Minor Stop, Break Down, Planned Break). It replaces the old `Data` / `Event` / `ProductOK` / `ProductNG` / `Summary` topics, and there is **no periodic heartbeat** in the new stream. Machines resolve via `<McCode>` / `machineId` (`core.target_machines`), cross-checked with `macLan1` (`iot.machine_id_mapping`) | Adapt `ingest` parser, tracker and migration `0004`; confirm with the box vendor whether a heartbeat or state snapshot exists (see 4.A, risk R-1) |
| 10  | QC rows carry the same `part_no` and `process_name` as the production sessions, and every produced process gets its own QC. Confirm whether TodayERP records QC only under `"FQC"` or at lot level, and how rework (`งานแก้`) is encoded                                            | **Q disappears**: groups do not join, lots stay pending, then `OUT_OF_RANGE`. Add a configurable lot-level `(lot_no, part_no)` QC fallback if QC is recorded only at `"FQC"`. Check spelling, spacing and case in real data |

## 2. Differences from the current repository

| Topic                    | Existing                                                                         | This design                                                                                                                                                                                                                                |
| :----------------------- | :------------------------------------------------------------------------------- | :----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Sync frequency           | `plan.md` Phase 5: hourly                                                        | 3 times a day (06:30, 14:30, 22:30 Bangkok), as the new requirement says                                                                                                                                                                   |
| QC polling window        | 60 days                                                                          | **90 days** (`ERP_QC_WINDOW_DAYS=90`, configurable), reflecting real TodayERP QC delays of ~90-110 days                                                                                                                                    |
| IoT topic format         | Root topics `Data` and `Event`, `$share/factiq_workers/...`, heartbeat-driven `RUN/STOP/UNKNOWN` | Single topic filter `jkb/bang_khun_thian/area01/G02/+/event`; machine from `<McCode>`; five On/Off state pairs paired by `timestamp`; no heartbeat, so `UNKNOWN` comes from missing pairs, stale open states and gaps (section 4.A) |
| A01 types                | 5 codes including `NO_MC`; the requirement lists 4 rules                         | All 5 kept. Machine-filtered sessions cannot lack a machine, so `NO_MC` comes only from plan rows (if plans carry `machine_code`). The 64 `NO_MC` demo items cannot be reproduced from sessions; that would need an unfiltered audit fetch |
| `OVERLAP_MC` and merging |                                                                                  | Concurrent operators are both merged for time **and** listed for review                                                                                                                                                                    |
| QC status                | Three Thai labels in `domain.QCStatus`                                           | DB codes mapped by `reconcile.QCState.Label`. `OUT_OF_RANGE` = no QC after `ERP_QC_WINDOW_DAYS` (default 90 days) past production. Confirm what demo data means by "นอกช่วงรายงาน QC"                                                      |
| Stop time and A          | Demo data has `run + stop = planned + OT`: stop is measured over the plan window | `run + stop + unknown = erp`: stop is measured inside ERP sessions, and RUN outside any session does not count towards A. This changes M02 stop minutes and R01 `stop_min`. **Owner to decide**                                            |
| A02 for partial days     | No such state                                                                    | Snapshot `PARTIAL` shows as "รอผล QC"                                                                                                                                                                                                      |
| P denominator            | `oee` divides `IdealMin` by `RunMin`                                             | Needs `rated_run_min` (checklist 6.3), otherwise unrated output lowers P                                                                                                                                                                   |
| API data                 | `repository/memory`, one machine                                                 | Needs `repository/postgres`; `MachineRepository` has no machine or date parameters and must gain them                                                                                                                                      |
| On-demand sync           | `GET` routes must never change data                                              | The API's `GET` only reports missing days; the frontend then `POST`s a sync request                                                                                                                                                        |

## 3. Architecture

```
TodayERP ──► syncer ──► client + pool ──► staging (Layer 1) ─┐
MQTT (G02/+/event) ──► validate ──► raw + events (one tx) ──► derive per machine ──► sessions + intervals ┤
                                                                ▼
                                           recompute_queue (machine, date)
                                                                ▼
                                    reconcile (Layer 2) ──► snapshot (Layer 3) ──► cmd/api
```

```
backend/
  cmd/worker/            composition root and lifecycle
  internal/erp/          row types, null/empty-string decoding, fallback row ids
    client/              TodayERP HTTP client and pagination
    pool/                bounded worker pool (5-10)
    syncer/              triggers, chunking, checkpoints, lock, request queue
    staging/             raw upsert and soft-delete (SQL included)
    reconcile/           A01 rules, lot quality, interval merge, production lots
    snapshot/            machine and operator snapshots, dirty-queue processor
    telemetry/           event-topic validator, device mapping, pairing engine, sessions and state intervals
```

To add while implementing: `internal/erp/postgres` (all `Store`/`State`/`Queue`/`Telemetry`
ports), `internal/erp/mqtt`, `internal/repository/postgres` for the API.
Dependencies to add: `github.com/jackc/pgx/v5`, `github.com/eclipse/paho.golang`,
a migration tool such as `github.com/golang-migrate/migrate/v4`. Everything written so far
uses the standard library only.

Implemented already: optional-value decoding, fallback keys, HTTP pagination,
worker pool, month chunking, recovery range, snapshot-to-`DailyRecord` mapping,
the two orchestration loops (`Engine.Reconcile`, `Processor.ProcessBatch`) and
the Layer 1 and lot-quality SQL. Rules, consolidators, calculators and the pgx adapters
for Layers 2 and 3 (`internal/erp/postgres`) are implemented. Staging and syncer
adapters, the loop that drains `oee.recompute_queue`, and scheduling are still
**interfaces only** (Phase 5).

**PostgreSQL / TimescaleDB** is the single durable store for all state (checkpoints,
sync requests, dirty days, raw/curated telemetry intervals, and pre-aggregated
snapshots—no Redis required). Bounded in-memory Go channels buffer MQTT telemetry
for 1–2s bulk flushes, PostgreSQL `LISTEN/NOTIFY` (with polling fallback) wakes
up new sync requests, an in-process token bucket enforces the ERP rate limit, and
Layer 3 snapshot tables serve sub-second dashboard queries directly.

## 4. Sync and Telemetry Pipelines

### 4.A IoT MQTT ingestion (single consolidated `event` topic)

**Topic and routing**

1. **Subscription:** `jkb/bang_khun_thian/area01/G02/+/event` (config `MQTT_TOPIC_FILTER`), QoS 1, persistent session, wrapped as `$share/<MQTT_SHARE_GROUP>/<filter>` when a share group is set. The `Data`, `Event`, `ProductOK`, `ProductNG` and `Summary` subscriptions are removed. Production and QC counts still come only from TodayERP.
2. **Machine from the topic:** `<McCode>` is the 5th topic level (`area01/G02` are fixed prefix levels; a topic with a different depth or prefix is dropped and counted). `<McCode>` must equal payload `machineId`; a mismatch is quarantined (`TOPIC_MISMATCH`), not guessed.
3. **Machine resolution:** `machineId` must exist in `core.target_machines` and be active. `macLan1` is cross-checked against `iot.machine_id_mapping`: unknown MAC on a known machine is accepted with a warning counter; a MAC mapped to a *different* machine is quarantined (`MAC_MISMATCH`). Anything unattributable is stored raw with `machine_code = NULL` and never reaches a timeline.
4. **No in-memory state, no shards:** a shared subscription gives no per-machine ordering across processes, so nothing is derived from arrival order. One transaction per batch appends the raw rows, inserts the events (`ON CONFLICT DO NOTHING`), then **re-derives each machine that got a new event** from `iot.machine_state_events` under `pg_advisory_xact_lock(hashtext(machine))`. `ingest.Derive` is a pure function used by the live path, the stale sweep and the rebuild, so a late, duplicate or re-ordered message gives the same result as a clean run. The Batcher (bounded channel, bulk insert, ack after commit) is unchanged.

**Payload validation (`ParseEvent`)**

All nine keys must be present; unknown extra keys are ignored but kept in `payload`.

| Field | Rule |
| :-- | :-- |
| `timestamp` | JSON integer, Unix epoch **ms**, > 0 and not more than `MaxClockSkew` (5 min) in the future. Authoritative time for pairing and durations |
| `macLan1` | non-empty string, `AA:BB:CC:DD:EE:FF` (case-insensitive, normalised upper-case) |
| `machineId` | non-empty string, equals topic `<McCode>` |
| `event` | exactly one of the ten values below (case-sensitive after trim); anything else is quarantined `UNKNOWN_EVENT` |
| `eventTime` | RFC 3339 with offset. Stored for audit; if it differs from `timestamp` by more than 2 s (`EventTimeTolerance`) it is flagged `TIME_DISAGREE` but `timestamp` still wins |
| `partId`, `lotId` | string; `""` becomes NULL (project rule: empty code is nil) |
| `user`, `cause` | string **or `null`**; `""`, `"**"` or whitespace become NULL (reuse `cleanCause`) |

Rejected messages are stored in `iot.raw_machine_telemetry` with `reject_reason` (so nothing is lost) and are acknowledged; they must not block the queue or be redelivered forever.

**Event vocabulary (5 pairs / 10 events)**

| Category (`state_category`) | On event | Off event |
| :-- | :-- | :-- |
| `POWER` | `Machine On` | `Machine Off` |
| `RUNNING` | `Machine Running On` | `Machine Running Off` |
| `MINOR_STOP` | `Machine Minor Stop On` | `Machine Minor Stop Off` |
| `BREAKDOWN` | `Machine Break Down On` | `Machine Break Down Off` |
| `PLANNED_BREAK` | `Machine Break On` | `Machine Break Off` |

**State model.** Each category is an independent On/Off flag, paired per machine and category by `timestamp` into **sessions** (`iot.machine_state_sessions`). Sessions are the audit record; **KPIs read the exclusive timeline** (`iot.machine_state_intervals`), resolved from the open flags by this priority (**owner to confirm, risk R-2**):

`OFF` (power off) > `PLANNED_BREAK` > `BREAKDOWN` > `MINOR_STOP` > `RUN` > `IDLE` (power on, nothing else on). No data covering a span = `UNKNOWN`.

Only `RUN` counts as runtime. `IDLE`, `MINOR_STOP` and `BREAKDOWN` are unplanned stop time. `PLANNED_BREAK` and `OFF` are reported separately and are never added to `stop_min`. A breakdown is now an explicit machine event, so it may be shown as "Breakdown"; a null `cause` is shown as "ไม่ระบุสาเหตุ" and never attributed to an operator.

**Pairing and edge cases** (all deterministic; the rebuild from raw events is the single source of truth)

| # | Case | Rule |
| :-- | :-- | :-- |
| P1 | Exact duplicate (same machine, `event`, `timestamp`; QoS 1 redelivery) | Raw table is append-only (COPY); `machine_state_events` has `ON CONFLICT DO NOTHING`, and a batch with no new event triggers no re-derivation |
| P2 | On while that category is already On (different `timestamp`) | Keep the earlier start; count `DUPLICATE_ON`; context (`partId`/`lotId`/`user`/`cause`) of the later message is still recorded on the event row |
| P3 | Off with no open On (orphan Off) | Record the event; the span before it is **not** invented: it stays `UNKNOWN`. A zero-length session (`started_at = ended_at = Off time`, `status = ORPHAN_OFF`) is kept so it can be counted |
| P4 | On never followed by Off (missing pair) | Stays open until closed by: (a) `Machine Off`, which closes every child category at its timestamp (`close_reason = POWER_OFF`); (b) the next day's ERP session end is **not** used; (c) `MQTT_MAX_OPEN_STATE_HOURS` (default 24) elapsed: synthetic close (`STALE_OPEN`), remainder `UNKNOWN`; (d) the same category's next Off |
| P5 | Out of order or late event | No reorder window: the machine is re-derived from the stored events, replaying from `MQTT_MAX_OPEN_STATE_HOURS` before the earliest new event (plus the last Power event before that) and rewriting from the interval that contains it. Result equals in-order delivery (test `TestDeriveSameResultForAnyDeliveryOrder`) |
| P6 | Same `timestamp`, different events (e.g. Running Off + Minor Stop On at the same ms) | Order by (`timestamp`, Off before On, then arrival sequence) so a hand-over never produces a negative or double-counted span |
| P7 | `partId` / `lotId` change mid-session | Every event carries current context. If it differs from the open interval's, the interval is **split at that `timestamp`** (same state, new part/lot); sessions keep their original start and store first/last context. Time is attributed to the lot that was active in each slice. `partId`/`lotId` NULL after non-NULL also splits |
| P8 | Cold start / worker restart | Open sessions and the open interval are reloaded from the database (`Restore`); never assume RUN/STOP across the downtime |
| P9 | Future or very old `timestamp` | Future beyond 5 min (`MaxClockSkew`): quarantine `CLOCK_SKEW`. Past timestamps are **never** replaced by the receive time: an offline box may replay a backlog, and it goes through P5 |
| P10 | `Machine Off` then `Running On` with no `Machine On` | Running wins evidence: power is treated as On from that instant (`IMPLIED_POWER_ON` counter), because the machine is demonstrably running |

**No heartbeat consequence.** The old 60-second `UNKNOWN` watchdog is removed: silence is normal for a machine that stays in one state for hours. `UNKNOWN` now means: before the first known event, orphan Off, stale open state (P4c), unattributable events, or a declared broker/worker outage window. Risk R-1: a dead box or cut network is indistinguishable from a quiet machine, so A may be overstated; mitigation is a vendor heartbeat / state snapshot, or cross-checking the ERP session end (a session closed in ERP while the machine still shows RUN raises an A01-style review item).

**Buffering and acknowledgement (unchanged).** Bounded channel, bulk insert every 1-2 s, MQTT QoS 1 ack only after the transaction commits; interval rebuild is idempotent.

### 4.B Database changes (migration `0004_single_event_topic`, paired up/down)

Additive over `0001`/`0002`; `iot.raw_machine_telemetry` keeps its 90-day retention and legacy `Data`/`Event` rows age out. Read the existing columns before writing the SQL.

- **`iot.raw_machine_telemetry`:** add `event_code`, `event_ts_ms`, `event_time`, `part_id`, `lot_id`, `event_user`, `reject_reason`. `observed_at` = the device `timestamp` (receive time for a rejected message). **Append-only with no unique index**: it is written with COPY, which has no `ON CONFLICT`, and de-duplication happens in `machine_state_events`. Keeps the 90-day retention.
- **`iot.machine_state_events`** (parsed, attributed events only; source of truth for rebuilds, **no retention**): `state` becomes nullable (legacy rows), add `event_code`, `state_category`, `transition`, `part_id`, `lot_id`, `event_user`, `cause`, `event_time`. The old primary key is replaced by unique index `(machine_code, observed_at, event_code)`, because two different events can share a millisecond (P6).
- **New `iot.machine_state_sessions`** (one row per On/Off pair): `machine_code`, `state_category`, `started_at`, `ended_at` (NULL while open), `status` (`OPEN`, `CLOSED`, `ORPHAN_OFF`, `SYNTHETIC_CLOSE`), `close_reason` (`OFF_EVENT`, `POWER_OFF`, `STALE_OPEN`, `REBUILD`), `start_part_id`, `start_lot_id`, `end_part_id`, `end_lot_id`, `start_user`, `end_user`, `cause`, `duration_sec` (stored on close). Hypertable on `started_at`; unique `(machine_code, state_category, started_at)`; `CHECK (ended_at IS NULL OR ended_at >= started_at)`.
- **`iot.machine_state_intervals`** (exclusive timeline, what Layer 2 reads): widen `state` to `RUN, IDLE, MINOR_STOP, BREAKDOWN, PLANNED_BREAK, OFF, UNKNOWN` (legacy `STOP` still allowed and counted as stop); add `part_id`, `lot_id`; the existing `reason_code` holds the `cause` of a BREAKDOWN / MINOR_STOP. **Every interval is cut at Bangkok midnight** (including the open one, which ends at the time of the last derivation), because Layer 2 scans only one day either side of a day; without a heartbeat a weekend `OFF` would otherwise be lost. Primary key stays `(machine_code, started_at)`.
- **`oee.daily_machine_oee_snapshots`:** add `minor_stop_min`, `breakdown_min`, `event_break_min`, `off_min` (all `NUMERIC(10,2) NOT NULL DEFAULT 0`, `>= 0`). `break_min` already exists (the scheduled calendar break), so the `PLANNED_BREAK` state is `event_break_min`. The identity check becomes `abs(erp_min - run_min - stop_min - event_break_min - off_min - unknown_min) <= 0.05` and `stop_min >= minor_stop_min + breakdown_min`. `CalcVersion` is 2. **Owner decision D-1:** whether planned-break and power-off minutes *inside* an ERP session stay out of the A denominator. Default: the A formula is unchanged and the new columns are informational.
- **Lot attribution:** `lot_id` on intervals lets M02/Pareto show stop reasons per lot; it is **not** used to replace ERP `lot_no` for production counts.
- **Rebuild:** `worker -rebuild-intervals CODE:YYYY-MM-DD` re-derives sessions and intervals from `iot.machine_state_events` from that date to now (events are not subject to the 90-day raw retention). The same derivation runs every minute as a **sweeper**, so open states grow with the clock and a state open longer than `MQTT_MAX_OPEN_STATE_HOURS` is closed as stale (`SYNTHETIC_CLOSE`) even when no message arrives.

**Aggregation alignment.** M02 Gantt: green = `RUN`, red = `IDLE`/`MINOR_STOP`/`BREAKDOWN` (tooltip names the type and `cause`), grey = `PLANNED_BREAK`/`OFF`/`UNKNOWN` (hatched for `UNKNOWN`). M02 Pareto groups stop minutes by `BREAKDOWN`/`MINOR_STOP` `cause`, with "ไม่ระบุสาเหตุ" for null. R01 gains `minor_stop_min`, `breakdown_min`, `break_min` columns. M01/M03 keep A and `run_min` unchanged; monthly figures stay `sum(numerator)/sum(denominator)`.

### ERP triggers

| Trigger             | Range                                                              | Checkpoint                                                 |
| :------------------ | :----------------------------------------------------------------- | :--------------------------------------------------------- |
| Backfill            | Earliest date to today, one calendar month per chunk, oldest first | `backfill_next_month` moves after a fully successful chunk |
| Scheduled / restart | `last_success_at - 7 days` to today, chunked by month if long      | `last_success_at` = start of the successful run            |
| Manual (admin)      | Requested range                                                    | Does not move auto checkpoints                             |
| On demand           | Missing days from `erp_synced_days`                                | Same                                                       |

Earliest date: `target_machines.backfill_from`; if empty, ask for the first page
of sessions sorted by `started_at` without `from_date` (confirm ERP allows it),
else `ERP_BACKFILL_START`. A newly added machine has no checkpoint and starts
with backfill, while others keep their schedule.

Priority: on demand, then scheduled, manual, backfill. The advisory lock is held
per chunk, so a long backfill does not block the others.

### One ERP chunk

1. Fetch sessions for the machine and range, `limit=500`, until
   `page >= total_pages`.
2. Apply to `erp_raw_work_sessions` (normalizing empty string `""` identifiers
   to `nil` and unescaping HTML entities in `part_name`).
3. Lot array = distinct non-empty `lot_no` from step 1
   ∪ `PENDING_QC` lots produced in the past `ERP_QC_WINDOW_DAYS` (default **90 days**)
   ∪ lots of sessions soft-deleted in step 2
   ∪ lots of open `DUP_JOB`/`NO_MC` issues.
   In a multi-machine run, deduplicate once across machines.
4. Pool: for each lot fetch plans (`job_no`) and QC (`lot_no`) with no date
   filter; apply each lot in its own transaction.
5. Scheduled runs also re-fetch machine days of open session issues from the
   past `ERP_QC_WINDOW_DAYS` (`OpenIssueDaysSQL`), so late ERP fixes are seen.
6. Only if every step succeeded: advance the checkpoint and write
   `erp_synced_days`. Otherwise the run is `PARTIAL`; applied lots stay.

Load estimate: two requests per lot at least. With 200 machines, set a request
rate limit agreed with the ERP owner; retry 429/5xx with exponential backoff and
jitter, honouring `Retry-After`; open a circuit after repeated failures.

### Soft-delete safety

- Only after a complete fetch (`client.ErrIncomplete` means upsert only).
- Only inside the queried scope: machine and inclusive date range, one job, or
  one lot. A failed lot query deletes nothing.
- A reappearing row is revived by the upsert.
- Large deletions are held (`staging.MaxDeleteRatio`, `MaxDeleteRows`).
- A session moved to a non-target machine disappears and is retired; moved
  between target machines it is updated and both days are recalculated. If the
  old machine syncs first, the row is briefly deleted until the new one syncs.

## 5. Layer 2 rules

**Quality** is implemented once, in `reconcile.UpsertLotQualitySQL`. Group by `(lot_no, part_no, process_name)`; `feed_qty` once (`MAX`, flag `feed_conflict` if rows disagree); `ng_qty` summed. No rows, no `feed_qty`, or any `NULL` `ng_qty` means pending, with `ng_qty` stored `NULL`. A row with `ng_qty = 0` is a real zero-defect result. A group with `ng_qty > feed_qty` is flagged `ng_over_feed` and not treated as complete. Lots still pending past `ERP_QC_WINDOW_DAYS` (default **90 days**) age into `OUT_OF_RANGE`.

**Production date** is the Bangkok date of `started_at`. A session crossing
midnight stays whole on that date, so its time, output and QC share one
denominator. Merging sweeps the machine's timeline across days, so overlapping
sessions from different dates still count each minute once. (M02 may clip bars
at midnight for display.)

**Time.** `erp_min` is the union of session intervals. Telemetry inside that
union is split by the exclusive interval state: `run_min` (`RUN`), `stop_min`
(`IDLE` + `MINOR_STOP` + `BREAKDOWN`, with `minor_stop_min` and `breakdown_min`
kept separately), `event_break_min` (`PLANNED_BREAK`), `off_min` (`OFF`); the rest is
`unknown_min`. Only `RUN` counts as runtime. Running outside any session is kept as `run_outside_erp_min`. A minute
shared by several lots is divided between them. Operators each get their own
full intervals.

**Unclosed sessions** contribute no time and no `ideal_min`; their output counts
in `total_qty` and `unrated_qty`.

**Plans.** All raw rows stay. When a job repeats, every row is listed in A01;
rows identical in date, machine, part, process and quantity count once, differing
rows are summed, and the lot is marked `DUPLICATE_JOB`. **Business owner to
confirm.** A plan row is matched on `job_no`, narrowed by part and process when
the plan has them.

**QC allocation.** A lot's feed and defects are split over its (date, machine)
rows by share of total `finish_qty`. If that total is 0 or unknown nothing is
allocated and the day is not `COMPLETE`.

**Issue lifecycle.** One row per `(type, table, erp_row_id)`; resolved when a
recalculation no longer finds it, reopened if it returns. `DUP_JOB` and
`OVERLAP_MC` must be resolved from the whole job or session pair, not only the
current day.

**Known limit.** Only target machines are fetched. If a lot also ran elsewhere,
its whole QC result lands on target sessions (ratios hold, quantities may exceed
output) and a "single-operator" lot may not be one. Decide whether to also fetch
sessions by `lot_no` for attribution.

## 6. Layer 3 formulas

| Metric                 | Numerator                  | Denominator                      |
| :--------------------- | :------------------------- | :------------------------------- |
| A                      | `run_min`                  | `planned_min + ot_min`           |
| P                      | `ideal_min`                | `rated_run_min`                  |
| Q                      | `good_qty`                 | `feed_qty`, `COMPLETE` days only |
| Q coverage             | `qc_covered_qty`           | `total_qty`                      |
| Operator pieces/min    | `total_qty`                | `work_min`                       |
| Operator % of standard | `ideal_min`                | `rated_work_min`                 |
| U04 (A) exact          | `solo_feed - solo_ng`      | `solo_feed`                      |
| U04 (B) estimated      | `(solo + shared_est)` good | `(solo + shared_est)` feed       |

- Always `SUM(num) / SUM(den)`; a zero or missing denominator gives no value.
- **Locked (code is the source of truth):** `A = run_min / (planned_min + ot_min)`
  with `planned_min` already net of scheduled breaks (never subtract breaks twice;
  `UNKNOWN` is in neither `run_min` nor `stop_min`). `P = ideal_min / rated_run_min`;
  sessions without `std_cycle_min` are left out of both, and `rated_run_min = 0`
  gives `null`. `Q` and full `OEE` exist only when `q_coverage = 100 %`; otherwise
  both are `null` and `OEE_AP = A x P` is shown. QC is always attributed to the
  production date (`started_at`), never `recorded_on`.
- `ideal_min = qty x std_ct_min`, for closed sessions with a standard.
- Days with `telemetry_status = NONE` are left out of A and P rather than
  counting as 0 %. `PARTIAL` days are shown with their unknown minutes.
- Operator efficiency is compared only within one part and process. A total
  across parts, if a screen needs it, may only be `% of standard`
  (`SUM(ideal)/SUM(rated work)`), never pieces per minute.
- Shares in mode (B) follow each operator's `finish_qty` in the lot, never equal
  division. Screens must label (B) "ประมาณการ".
- Period lot counts come from `lot_operator_contributions` (`COUNT(DISTINCT)`),
  not from summing daily counts.

| Screen   | Source                                                                         |
| :------- | :----------------------------------------------------------------------------- |
| M01, R01 | `daily_machine_oee_snapshots`, `v_monthly_machine_oee`                         |
| M02      | snapshot, `machine_state_intervals`, raw sessions                              |
| M03      | `erp_min` vs `run_min`                                                         |
| U01-U04  | `daily_operator_snapshots`, `lot_operator_contributions`                       |
| A01      | `a01_audit_issues`                                                             |
| A02      | `lot_quality_summaries`, `production_lots`; snapshot `q_status` for day counts |

## 7. Operations & Production Cloud (DigitalOcean)

- Settings: `DATABASE_URL`, `MQTT_URL`, `MQTT_USERNAME`, `MQTT_PASSWORD`,
  `MQTT_TOPIC_FILTER` (`jkb/bang_khun_thian/area01/G02/+/event`), `MQTT_SHARE_GROUP`,
  `MQTT_MAX_OPEN_STATE_HOURS` (`24`) (replaces `MQTT_TOPIC_DATA`, `MQTT_TOPIC_EVENT`, `MQTT_UNKNOWN_TIMEOUT_SEC`), `ERP_BASE_URL`, `ERP_API_TOKEN`,
  `ERP_BACKFILL_START`, `ERP_SYNC_SCHEDULE` (`06:30,14:30,22:30`),
  `ERP_QC_WINDOW_DAYS` (`90`), `ERP_WORKERS` (`5-10`), `ERP_RATE_PER_SEC`.
- **Broker & TLS Security:** The bundled Mosquitto config allows anonymous clients in local dev. Before connecting factory devices on DigitalOcean, enforce **MQTTS (TLS port `8883`)**, per-device credentials, and topic ACLs (each box publishes only to its own `jkb/bang_khun_thian/area01/G02/<McCode>/event`; workers subscribe read-only to `jkb/bang_khun_thian/area01/G02/+/event` via `$share/factiq_workers/...`).
- **Network & IP Whitelisting:** Confirm whether `jkb.todayerp.com` requires outbound IP whitelisting and bind a DigitalOcean Reserved IP to the Droplet before production cutover. Restrict Managed PostgreSQL + TimescaleDB to Private VPC access from the Droplet only.
- **Resilience & Self-Healing:** Configure Docker active healthchecks with an auto-heal watchdog (restarting hung containers within 30s), MQTT QoS 1 broker-side session persistence (acknowledging packets only after PostgreSQL bulk-insert commit) with idempotent interval reconstruction on worker restart, and automated daily backups / PITR on Managed PostgreSQL.
- **Privacy & Retention:** `employee_name` and `payload` hold personal data: restrict database roles, mask in `service`, and enforce a **90-day** TimescaleDB retention policy on raw telemetry (`iot.raw_machine_telemetry`) while retaining curated `machine_state_intervals`.
- **Metrics & Alerts:** Track run duration and status, age of `last_success_at`, failed lots, held deletions, queue depth, and telemetry lag. Alert when a machine has no successful sync for more than 12 hours or when a worker/broker healthcheck fails.

## 8. Implementation checklist

Each step depends on the ones above it.

**0. Contracts**

- [ ] 0.1 Confirm persistent `"id"` availability on TodayERP endpoints and settle section 1 (including `"FQC"` / lot-level QC fallback and rework encoding)
- [ ] 0.2 Get shift times, standard cycle times, plan-duplicate policy, and `iot_devices` (`MACLan1` / `Product.MachineID` -> `mc_code`) mapping table

**1. Foundation**

- [ ] 1.1 Start TimescaleDB; apply up migrations (`0001`, `0002` + 90-day raw telemetry retention policy), then down, then up again
- [x] 1.2 Add pgx and a migration runner; worker config
- [ ] 1.3 Fixtures recorded from real responses (`.../<McCode>/event` MQTT, all ten events, + 3 TodayERP endpoints), employee names anonymised

**2. Ingestion**

- [x] 2.1 Check `client` against fixtures; add retry, rate limit, circuit breaker
- [x] 2.2 `staging.Store` with pgx, including batch collapse, deletion hold, dirty marks
- [x] 2.3 `syncer.State`, `Locker`, `Requests`, `Pipeline` (with `ERP_QC_WINDOW_DAYS=90` pending-QC sweep and PostgreSQL `LISTEN/NOTIFY` wake-up)
- [x] 2.4 Backfill, scheduler (`06:30, 14:30, 22:30`), restart recovery, abandoned-run cleanup

**3. Telemetry** (rewritten for the single `.../<McCode>/event` topic)

- [x] 3.1-3.2 *(legacy, superseded)* `Data`/`Event` subscriber, `YYYY-MM-DD,HH:mm` parser, 60 s `UNKNOWN` watchdog. Keep the batcher, ack-after-commit and bulk insert; replace the rest
- [x] 3.3 Migration `0004_single_event_topic` up/down (section 4.B); verify up, down, up on TimescaleDB *(code written; not yet run against a database or broker)*
- [x] 3.4 Config: replace `MQTT_TOPIC_DATA/EVENT/UNKNOWN_TIMEOUT_SEC` with the settings in section 7; subscribe to `jkb/bang_khun_thian/area01/G02/+/event` (`$share` optional); drop other topics *(code written; not yet run against a database or broker)*
- [x] 3.5 `ParseEvent` v2: extract `<McCode>` from the topic, validate all nine fields, allow `null` only for `user`/`cause`, 10-value allowlist, quarantine with `reject_reason` (section 4.A) *(code written; not yet run against a database or broker)*
- [x] 3.6 Machine resolution (`machineId` vs topic vs `core.target_machines`; `macLan1` check against `iot.machine_id_mapping`); no shards or in-memory state (see 4.A item 4) *(code written; not yet run against a database or broker)*
- [x] 3.7 Pairing engine (`internal/ingest`): five categories, sessions, exclusive priority timeline, P1-P10 edge cases, `part_id`/`lot_id` interval split, advisory-locked rebuild from raw events; delete the heartbeat `Tracker.Sweep` path and the `Data` parser *(code written; not yet run against a database or broker)*
- [x] 3.8 Write sessions/intervals/events stores; seed open state on restart; stale-open sweeper (`MQTT_MAX_OPEN_STATE_HOURS`) *(code written; not yet run against a database or broker)*
- [x] 3.9 Layer 2/3: read the widened interval states, populate `minor_stop_min`, `breakdown_min`, `event_break_min`, `off_min`; keep `run_min` unchanged; update the snapshot check constraint and `oee` calculators *(code written; not yet run against a database or broker)*
- [x] 3.10 API/UI: M02 Gantt labels (state type, `cause`, lot) and Pareto by cause; R01 and the CSV export gain `minor_stop_min`, `breakdown_min`, `event_break_min`. The API keeps its run / stop / rest bands, so the frontend is unchanged apart from the `ComputedDailyOEE` type
- [ ] 3.11 Record fixtures from the real box for all ten events (anonymise `user`); confirm vendor heartbeat (R-1), priority order (R-2) and break/off treatment in A (D-1) with the owner
- [x] 3.12 Docs: `AGENTS.md`, `backend/AGENTS.md`, `plan.md` and the `mqtt-erp-debug` skill updated to the single event topic (plan-only change; no Go code changed yet)

**4. Layer 2**

- [x] 4.1 A01 rules and issue lifecycle
- [x] 4.2 Lot quality (`UpsertLotQualitySQL`) and daily ageing to `OUT_OF_RANGE` at `ERP_QC_WINDOW_DAYS` (90 days)
- [x] 4.3 `IntervalEngine` sweep
- [x] 4.4 `LotConsolidator`, standards, allocation

**5. Layer 3**

- [x] 5.1 `Calculator` for machines and operators; calendars
- [x] 5.2 `Queue` and `Processor` loop; full-rebuild command by `calc_version`
- [x] 5.3 Admin API/CSV import for `machine_calendar` (shifts/OT), `part_standards`, `target_machines`, and `iot_devices`, marking affected days dirty on edits
- [x] 5.4 Daily job: mark today and yesterday for every active machine, so open sessions age into `NO_OUT_TIME`

**6. API**

- [x] 6.1 Machine and date parameters in `service/ports.go`; `repository/postgres`
- [x] 6.2 `POST /api/v1/admin/sync` (admin) and `POST /api/v1/sync/requests` (range limit, per-user rate limit), `GET` status; return missing days with dashboard data
- [x] 6.3 Add `RatedRunMin` to `domain.DailyRecord`, `oee` and `types.ts`
- [ ] 6.4 U04 reads modes (A) and (B); add `erp_row_id` to A01 rows and CSV
- [ ] 6.5 In-process snapshot cache invalidation on snapshot replace

**7. Verification & Production Rollout**

- [ ] 7.1 Compare one pilot month with a hand calculation on both machines (`S-TW-21`, `S-CT-11`)
- [ ] 7.2 Load test with 200 synthetic machines, one year: p95 dashboard query under 1 s
- [ ] 7.3 Kill the worker mid-backfill and mid-chunk; stop the broker and database (verify auto-heal and QoS 1 redelivery recovery)
- [ ] 7.4 Provision DigitalOcean Droplet + Managed PostgreSQL/TimescaleDB (VPC, Cloud Firewall, MQTTS `8883`, HTTPS `443`, daily backups) and verify outbound IP with TodayERP

## 9. Test scenarios

U = unit, I = integration (real TimescaleDB/Mosquitto, stub ERP server).

### Decoding and client

| ID  |     | Scenario                                                                                                                       | Expected                                                    |
| :-- | :-- | :----------------------------------------------------------------------------------------------------------------------------- | :---------------------------------------------------------- |
| D1  | U   | `finish_qty`/`feed_qty`/`ng_qty`/`actual_ct_min`: `0`, `"0"`, `null`, `""`, absent; string IDs `machine_code`/`lot_no` as `""` | zero, zero, nil, nil, nil; `""` sanitized to nil            |
| D2  | U   | Quantity `"12.00"`, `"12.5"`, `"abc"`                                                                                          | 12; error; error                                            |
| D3  | U   | `ended_at` empty, `0000-00-00 00:00:00`, zone-less, RFC 3339; MQTT `eventTime` `"2026-12-07T18:22:22+07:00"`                   | nil, nil, Bangkok, as given; parsed with offset, equals `timestamp` instant |
| D4  | U   | `part_name` with `&amp;`, `&quot;`, Thai numeric entities                                                                      | decoded once; payload unchanged                             |
| D5  | U   | Missing id; same row with changed `ended_at`; two identical rows; reordered pages                                              | same key; two keys; stable                                  |
| D6  | U   | `total_pages` 0, 1, 3; exactly 500 and 501 rows                                                                                | all rows, no extra request                                  |
| D7  | U   | 500 on page 2; error JSON with status 200; total changes; short count; endless pages                                           | `ErrIncomplete`                                             |
| D8  | U   | Pool with 200 jobs: peak concurrency, one error, one panic, cancel                                                             | at most 10; others finish                                   |
| D9  | U   | Month chunks across year end, leap February, single day, UTC input near midnight                                               | inclusive, no gap or overlap                                |
| D10 | U   | Topic `.../G02/<McCode>/event` vs payload `machineId` equal / different; wrong depth or prefix; legacy `Data`/`Event`/`ProductOK` topics; unmapped or conflicting `macLan1` | accepted; `TOPIC_MISMATCH` quarantine; dropped; not subscribed; warn / `MAC_MISMATCH` |

### Sync and Layer 1

| ID  |     | Scenario                                                                  | Expected                                                  |
| :-- | :-- | :------------------------------------------------------------------------ | :-------------------------------------------------------- |
| S1  | I   | Apply the same response twice                                             | no new rows, no dirty marks                               |
| S2  | I   | Row disappears, then reappears                                            | soft-deleted, then revived                                |
| S3  | I   | Incomplete fetch missing rows                                             | nothing deleted                                           |
| S4  | I   | Range sync with older rows outside it                                     | outside rows untouched                                    |
| S5  | I   | Empty complete response for 100 stored rows                               | deletion held, alert                                      |
| S6  | I   | Same id on two pages                                                      | one row, no SQL error                                     |
| S7  | I   | Three plan rows with one `job_no`; five defect rows with equal `feed_qty` | all stored                                                |
| S8  | I   | Hash-keyed row, next response has real id                                 | one live row                                              |
| S9  | I   | Backfill killed after month 3; restart                                    | resumes at month 4                                        |
| S10 | I   | One lot query fails in a chunk                                            | run `PARTIAL`, checkpoint unmoved                         |
| S11 | I   | Down 20 days, restart                                                     | reads from `last_success_at - 7d`                         |
| S12 | I   | QC appears 85 days after production (within 90-day window)                | pending lot re-queried; production day updated, not today |
| S13 | I   | No QC after 91 days (`ERP_QC_WINDOW_DAYS=90`)                             | `OUT_OF_RANGE`; manual sync can still complete it         |
| S14 | I   | Scheduled and manual runs at once; two identical on-demand posts          | serialised; one request                                   |
| S15 | I   | Open session fixed in ERP 20 days later                                   | re-fetched, issue resolved                                |

### Layer 2

| ID  |     | Scenario                                                                                            | Expected                                                               |
| :-- | :-- | :-------------------------------------------------------------------------------------------------- | :--------------------------------------------------------------------- |
| R1  | U   | Open session started today, and yesterday                                                           | none; `NO_OUT_TIME`                                                    |
| R2  | U   | Sessions touching, overlapping, nested, three-way, other machine                                    | touching and other machine not flagged; each involved row listed       |
| R3  | U   | `finish_qty` 0 without note; with note; blank-string note; null quantity; open session              | flagged; not; flagged; flagged; not                                    |
| R4  | U   | Duplicate `job_no`, identical and differing quantities                                              | all rows listed; count once vs sum                                     |
| R5  | I   | Feed 1000 on 4 defect rows with ng 1,2,3,4                                                          | feed 1000, ng 10                                                       |
| R6  | I   | No QC rows; one null `ng_qty`; conflicting feed; explicit ng 0; ng above feed                       | pending; pending; MAX and flag; complete; flagged, not complete        |
| R7  | U   | Two operators 08:00-12:00 and 10:00-14:00, same machine                                             | ERP 360 min; operators 240 each                                        |
| R8  | U   | RUN/STOP/gap inside sessions; RUN outside                                                           | only RUN counted; run+stop+unknown = erp                               |
| R9  | U   | Session 22:00-02:00 plus next-day session 01:00-05:00                                               | 420 min total; 01-02 on first date                                     |
| R10 | U   | Lot over two days and two machines, odd split of 7 defects                                          | shares add to 7                                                        |
| R11 | U   | Lot total finish 0 or null                                                                          | nothing allocated, day not complete                                    |
| R12 | U   | Part without standard beside one with                                                               | unrated excluded from P both sides                                     |
| R13 | I   | QC `process_name` differs from the session only by spacing or case (or `"FQC"` fallback if enabled) | normalised or matched via section 1 item 10 rule, not silently pending |
| R14 | U   | A lot also run on a second machine                                                                  | its time is absent from this machine's `erp_min`; QC is still shared   |

### Layer 3 and telemetry

| ID  |     | Scenario                                                                   | Expected                                                                                 |
| :-- | :-- | :------------------------------------------------------------------------- | :--------------------------------------------------------------------------------------- |
| L1  | U   | Days 100/100 and 100/300                                                   | A = 50 %, not 66.7 %                                                                     |
| L2  | U   | Zero denominators; pending day                                             | no value; Q and OEE nil, A x P present                                                   |
| L3  | U   | Day with one complete and one pending lot                                  | `PARTIAL`, coverage below 1                                                              |
| L4  | U   | No telemetry                                                               | `NONE`, excluded from A and P                                                            |
| L5  | U   | Solo lot; shared lot 300/100 output, 8 defects                             | A: solo only; B: 6 and 2; never 4 and 4                                                  |
| L6  | U   | One operator, two parts                                                    | two rows                                                                                 |
| L7  | I   | Session removed                                                            | operator row disappears                                                                  |
| L8  | I   | New mark while a day is being processed                                    | processed again                                                                          |
| L9  | I   | Duplicate, late and out-of-order `event` messages across two consumers | same sessions and intervals as in-order delivery                                         |
| L10 | I   | Quiet machine 8 h in RUN (no events); stale open state past `MQTT_MAX_OPEN_STATE_HOURS`; database down 10 min; worker killed before DB flush | RUN stays RUN while open; synthetic close then `UNKNOWN`; no events lost; QoS 1 redelivered, P1 dedupes |
| L11 | I   | Monthly view against `oee.Aggregate` on the same rows                      | A, Q, `work_days`, `pending_days` equal; P too once 6.3 lands                            |
| L12 | I   | Migration up, down, up                                                     | succeeds                                                                                 |

### Single-topic event ingestion (new)

**Validation**

| ID  |     | Scenario                                                                                                   | Expected                                                         |
| :-- | :-- | :--------------------------------------------------------------------------------------------------------- | :--------------------------------------------------------------- |
| V1  | U   | The sample payload (`Machine Break Off`, `user` and `cause` null)                                           | parsed; `PLANNED_BREAK` / `OFF` transition; nulls kept as NULL  |
| V2  | U   | Each of the nine keys missing in turn                                                                      | nine quarantines, `reject_reason` names the field               |
| V3  | U   | `user` / `cause` = `null`, `""`, `"**"`, `"abc"`; `partId` / `lotId` = `""`                                 | NULL, NULL, NULL, `"abc"`; NULL                                  |
| V4  | U   | `timestamp` as string, float, 0, negative, 13-digit vs 10-digit (seconds), > 5 min future                  | reject unless 13-digit positive integer within skew             |
| V5  | U   | `eventTime` zone-less, malformed, differing from `timestamp` by 1 s / 10 s                                  | reject; reject; accepted; `TIME_DISAGREE`, `timestamp` used    |
| V6  | U   | `event` with other case, trailing space, `"Machine Break"`, `"Machine Pause On"`                            | trimmed match only; otherwise `UNKNOWN_EVENT`                    |

**One case per event (all ten) + pairing**

| ID  |     | Scenario                                                                                                   | Expected                                                         |
| :-- | :-- | :--------------------------------------------------------------------------------------------------------- | :--------------------------------------------------------------- |
| E1  | U   | Table-driven: each of the 10 `event` values for one machine                                                | maps to the right (`category`, `transition`)                     |
| E2  | U   | Each category On then Off 10 min later                                                                     | one session per category, `duration_sec = 600`                   |
| E3  | U   | Power On, Running On, Running Off, Power Off                                                               | intervals `IDLE`, `RUN`, `IDLE`, then `OFF`; sum = span          |
| E4  | U   | Priority: Running On + Minor Stop On; + Break Down On; + Break On; Power Off while others open             | `MINOR_STOP`; `BREAKDOWN`; `PLANNED_BREAK`; `OFF`, children closed `POWER_OFF` |
| E5  | U   | Break Down On with `cause = null`, then `cause = "ไฟตก"`                                                    | both stored; Pareto shows "ไม่ระบุสาเหตุ" and the cause          |
| P1t | U   | Exact duplicate message (same machine, event, `timestamp`)                                                  | one raw row, no state change                                     |
| P2t | U   | Running On twice, 1 min apart                                                                              | one session from the first; `DUPLICATE_ON` = 1                   |
| P3t | U   | Running Off with nothing open; after a restart with no history                                             | `ORPHAN_OFF`; preceding span `UNKNOWN`, not RUN                  |
| P4t | U   | Minor Stop On with no Off; then Power Off; then (separate) 24 h passes                                      | closed by `POWER_OFF`; closed `STALE_OPEN` then `UNKNOWN`        |
| P5t | I   | Same 20 events shuffled (also split over two transactions), with a 1-hour-late event                               | identical sessions/intervals after rebuild                       |
| P6t | U   | Running Off and Minor Stop On at the same millisecond (both orders of arrival)                              | same result, no negative or overlapping span                     |
| P7t | U   | `lotId` changes from `PN1` to `PN2` on a Running On/Off; `partId` null after non-null                       | RUN interval split at that `timestamp`; session keeps first/last |
| P8t | I   | Worker restart mid-session, then Off arrives                                                                | session closed with the original start; no gap                   |
| P10t| U   | Running On while Power is Off                                                                              | power implied On; `IMPLIED_POWER_ON` = 1                         |
| K1  | I   | Day with RUN 300, IDLE 20, MINOR_STOP 10, BREAKDOWN 30, PLANNED_BREAK 60, OFF 60, UNKNOWN 0 inside ERP    | `run_min` 300; `stop_min` 60 (10 / 30 broken out); `event_break_min` 60; `off_min` 60; identity within 0.05 |
| K2  | I   | A for the day in K1 and for a month of such days                                                           | `run_min / (planned + ot)`; month = sum / sum, never mean of %   |
