# FactIQ: Ingestion, Reconciliation and OEE Engine

Status: **design plus compiling skeleton**. Nothing connects to TodayERP,
PostgreSQL, Redis or MQTT yet.

| Deliverable | Where |
| :--- | :--- |
| Migration SQL | [0001_erp_ingestion.up.sql](../migrations/0001_erp_ingestion.up.sql), [down](../migrations/0001_erp_ingestion.down.sql). **Never executed**: no PostgreSQL on the authoring machine |
| Go packages and interfaces | [cmd/worker](../cmd/worker/main.go), [internal/erp](../internal/erp) |
| Checklist and test scenarios | sections 8 and 9 |

## 1. Confirm before implementing

No TodayERP sample response exists in the project, so these are assumptions.
Items 1-6 and 10 can change the schema or the figures.

| # | Assumption | If wrong |
| :--- | :--- | :--- |
| 1 | `job_no` (daily plans) holds the same value as `lot_no` (sessions) | Add a mapping; plans and `DUP_JOB` are re-keyed |
| 2 | JSON field names in `internal/erp/types.go`; envelope `{"data":[], "pagination":{"page","total_pages","total"}}`; paging parameter `page` | Adjust types and `client.page`. `payload` keeps every raw row, so columns can be re-derived |
| 3 | Standard cycle time comes from `part_standards`, else a plan field `std_ct_min`. `actual_ct_min` is stored but is **not** a standard | Without a standard, P and operator "% of standard" cannot be computed |
| 4 | Planned time is the shift template on `target_machines` (overridable per day in `machine_calendar`). `planned_min` is **net of breaks**; `ot_min` is session time outside the shift. Defaults 08:00-17:00 with 60 min break are placeholders | Availability changes |
| 5 | `finish_qty`, `employee_id`, `part_no`, `process_name` are on work sessions | Operator snapshots need another source |
| 6 | `from_date`/`to_date` filter on `started_at` | Soft-delete scope must follow the real filter |
| 7 | Authentication is a bearer token | Change `client.HTTP.get` |
| 8 | Zone-less ERP times are Bangkok wall clock | |
| 9 | IoT publishes to `factiq/v1/machines/{code}/state` with `{ts, state, reason, seq}` and a heartbeat | Adapt `telemetry` |
| 10 | QC rows carry exactly the same `part_no` and `process_name` as the production sessions, and every produced process gets its own QC | **Q disappears**: the groups do not join, lots stay pending, then `OUT_OF_RANGE`. If QC is recorded only for the final process, decide how earlier processes get Q. Check spelling, spacing and case in real data |

## 2. Differences from the current repository

| Topic | Existing | This design |
| :--- | :--- | :--- |
| Sync frequency | `plan.md` Phase 5: hourly | 3 times a day (06:30, 14:30, 22:30 Bangkok), as the new requirement says |
| A01 types | 5 codes including `NO_MC`; the requirement lists 4 rules | All 5 kept. Machine-filtered sessions cannot lack a machine, so `NO_MC` comes only from plan rows (if plans carry `machine_code`). The 64 `NO_MC` demo items cannot be reproduced from sessions; that would need an unfiltered audit fetch |
| `OVERLAP_MC` and merging | | Concurrent operators are both merged for time **and** listed for review |
| QC status | Three Thai labels in `domain.QCStatus` | DB codes mapped by `reconcile.QCState.Label`. `OUT_OF_RANGE` = no QC 60 days after production. The demo data may mean something else by "นอกช่วงรายงาน QC" (one such lot has a QC date); confirm |
| Stop time and A | Demo data has `run + stop = planned + OT`: stop is measured over the plan window | `run + stop + unknown = erp`: stop is measured inside ERP sessions, and RUN outside any session does not count towards A. This changes M02 stop minutes and R01 `stop_min`. **Owner to decide** |
| A02 for partial days | No such state | Snapshot `PARTIAL` shows as "รอผล QC" |
| P denominator | `oee` divides `IdealMin` by `RunMin` | Needs `rated_run_min` (checklist 6.3), otherwise unrated output lowers P |
| API data | `repository/memory`, one machine | Needs `repository/postgres`; `MachineRepository` has no machine or date parameters and must gain them |
| On-demand sync | `GET` routes must never change data | The API's `GET` only reports missing days; the frontend then `POST`s a sync request |

## 3. Architecture

```
TodayERP ──► syncer ──► client + pool ──► staging (Layer 1) ─┐
MQTT ──► telemetry ──► Redis stream ──► state events/intervals ─┤
                                                               ▼
                                          recompute_queue (machine, date)
                                                               ▼
                                   reconcile (Layer 2) ──► snapshot (Layer 3) ──► cmd/api
```

```
backend/
  cmd/worker/            composition root and lifecycle
  internal/erp/          row types, null-safe decoding, fallback row ids
    client/              TodayERP HTTP client and pagination
    pool/                bounded worker pool (5-10)
    syncer/              triggers, chunking, checkpoints, lock, request queue
    staging/             raw upsert and soft-delete (SQL included)
    reconcile/           A01 rules, lot quality, interval merge, production lots
    snapshot/            machine and operator snapshots, dirty-queue processor
    telemetry/           MQTT events to state intervals
```

To add while implementing: `internal/erp/postgres` (all `Store`/`State`/`Queue`
ports), `internal/erp/redisbuf`, `internal/erp/mqtt`, `internal/repository/postgres`
for the API. Dependencies to add: `github.com/jackc/pgx/v5`,
`github.com/redis/go-redis/v9`, `github.com/eclipse/paho.golang`, a migration
tool such as `github.com/golang-migrate/migrate/v4`. Everything written so far
uses the standard library only.

Implemented already: optional-value decoding, fallback keys, HTTP pagination,
worker pool, month chunking, recovery range, snapshot-to-`DailyRecord` mapping,
the two orchestration loops (`Engine.Reconcile`, `Processor.ProcessBatch`) and
the Layer 1 and lot-quality SQL. Rules, consolidators, calculators and the pgx adapters
for Layers 2 and 3 (`internal/erp/postgres`) are implemented. Staging and syncer
adapters, the loop that drains `oee.recompute_queue`, and scheduling are still
**interfaces only** (Phase 5).

**Redis** holds the telemetry stream, a wake-up channel for new sync requests,
the shared ERP rate limit and the API's snapshot cache. Anything that must
survive (checkpoints, requests, dirty days) is in PostgreSQL.

## 4. Sync pipeline

### Triggers

| Trigger | Range | Checkpoint |
| :--- | :--- | :--- |
| Backfill | Earliest date to today, one calendar month per chunk, oldest first | `backfill_next_month` moves after a fully successful chunk |
| Scheduled / restart | `last_success_at - 7 days` to today, chunked by month if long | `last_success_at` = start of the successful run |
| Manual (admin) | Requested range | Does not move auto checkpoints |
| On demand | Missing days from `erp_synced_days` | Same |

Earliest date: `target_machines.backfill_from`; if empty, ask for the first page
of sessions sorted by `started_at` without `from_date` (confirm ERP allows it),
else `ERP_BACKFILL_START`. A newly added machine has no checkpoint and starts
with backfill, while others keep their schedule.

Priority: on demand, then scheduled, manual, backfill. The advisory lock is held
per chunk, so a long backfill does not block the others.

### One chunk

1. Fetch sessions for the machine and range, `limit=500`, until
   `page >= total_pages`.
2. Apply to `erp_raw_work_sessions`.
3. Lot array = distinct non-empty `lot_no` from step 1
   ∪ `PENDING_QC` lots produced in the past 60 days
   ∪ lots of sessions soft-deleted in step 2
   ∪ lots of open `DUP_JOB`/`NO_MC` issues.
   In a multi-machine run, deduplicate once across machines.
4. Pool: for each lot fetch plans (`job_no`) and QC (`lot_no`) with no date
   filter; apply each lot in its own transaction.
5. Scheduled runs also re-fetch machine days of open session issues from the
   past 60 days (`OpenIssueDaysSQL`), so late ERP fixes are seen.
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

**Quality** is implemented once, in `reconcile.UpsertLotQualitySQL`. Group by `(lot_no, part_no, process_name)`; `feed_qty` once
(`MAX`, flag `feed_conflict` if rows disagree); `ng_qty` summed. No rows, no
`feed_qty`, or any `NULL` `ng_qty` means pending, with `ng_qty` stored `NULL`.
A row with `ng_qty = 0` is a real zero-defect result. A group with
`ng_qty > feed_qty` is flagged `ng_over_feed` and not treated as complete.

**Production date** is the Bangkok date of `started_at`. A session crossing
midnight stays whole on that date, so its time, output and QC share one
denominator. Merging sweeps the machine's timeline across days, so overlapping
sessions from different dates still count each minute once. (M02 may clip bars
at midnight for display.)

**Time.** `erp_min` is the union of session intervals. `run_min`, `stop_min` are
telemetry inside that union; the rest is `unknown_min`. Only `RUN` counts as
runtime. Running outside any session is kept as `run_outside_erp_min`. A minute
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

| Metric | Numerator | Denominator |
| :--- | :--- | :--- |
| A | `run_min` | `planned_min + ot_min` |
| P | `ideal_min` | `rated_run_min` |
| Q | `good_qty` | `feed_qty`, `COMPLETE` days only |
| Q coverage | `qc_covered_qty` | `total_qty` |
| Operator pieces/min | `total_qty` | `work_min` |
| Operator % of standard | `ideal_min` | `rated_work_min` |
| U04 (A) exact | `solo_feed - solo_ng` | `solo_feed` |
| U04 (B) estimated | `(solo + shared_est)` good | `(solo + shared_est)` feed |

- Always `SUM(num) / SUM(den)`; a zero or missing denominator gives no value.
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

| Screen | Source |
| :--- | :--- |
| M01, R01 | `daily_machine_oee_snapshots`, `v_monthly_machine_oee` |
| M02 | snapshot, `machine_state_intervals`, raw sessions |
| M03 | `erp_min` vs `run_min` |
| U01-U04 | `daily_operator_snapshots`, `lot_operator_contributions` |
| A01 | `a01_audit_issues` |
| A02 | `lot_quality_summaries`, `production_lots`; snapshot `q_status` for day counts |

## 7. Operations

- Settings: `DATABASE_URL`, `REDIS_URL`, `MQTT_URL`, `MQTT_USERNAME`,
  `MQTT_PASSWORD`, `ERP_BASE_URL`, `ERP_API_TOKEN`, `ERP_BACKFILL_START`,
  `ERP_SYNC_SCHEDULE`, `ERP_WORKERS` (5-10), `ERP_RATE_PER_SEC`.
- The bundled Mosquitto config allows anonymous clients. Add authentication and
  topic ACLs before connecting real devices.
- `employee_name` and `payload` hold personal data: restrict database roles, mask
  in `service`, set a retention period.
- Metrics: run duration and status, age of `last_success_at`, failed lots, held
  deletions, queue depth, telemetry lag.
- Alert when a machine has no successful sync for more than 12 hours.
- Compress and expire `machine_state_events`; keep intervals.

## 8. Implementation checklist

Each step depends on the ones above it.

**0. Contracts**
- [ ] 0.1 Get real responses of the three endpoints; settle section 1
- [ ] 0.2 Get shift times, standard cycle times, plan-duplicate policy

**1. Foundation**
- [ ] 1.1 Start TimescaleDB; apply the up migration, then down, then up again
- [ ] 1.2 Add pgx and a migration runner; worker config
- [ ] 1.3 Fixtures recorded from real responses, names anonymised

**2. Ingestion**
- [ ] 2.1 Check `client` against fixtures; add retry, rate limit, circuit breaker
- [ ] 2.2 `staging.Store` with pgx, including batch collapse, deletion hold, dirty marks
- [ ] 2.3 `syncer.State`, `Locker`, `Requests`, `Pipeline`
- [ ] 2.4 Backfill, scheduler, restart recovery, abandoned-run cleanup

**3. Telemetry**
- [ ] 3.1 MQTT subscriber with manual acknowledgement and reconnect
- [ ] 3.2 Redis stream consumer; `IntervalBuilder`; rebuild and dirty marks

**4. Layer 2**
- [x] 4.1 A01 rules and issue lifecycle
- [ ] 4.2 Lot quality (`UpsertLotQualitySQL`) and daily ageing to `OUT_OF_RANGE`
- [x] 4.3 `IntervalEngine` sweep
- [x] 4.4 `LotConsolidator`, standards, allocation

**5. Layer 3**
- [x] 5.1 `Calculator` for machines and operators; calendars
- [ ] 5.2 `Queue` and `Processor` loop; full-rebuild command by `calc_version`
- [ ] 5.3 Mark dirty on edits to calendars, standards and machine settings
- [ ] 5.4 Daily job: mark today and yesterday for every active machine, so open sessions age into `NO_OUT_TIME`

**6. API**
- [x] 6.1 Machine and date parameters in `service/ports.go`; `repository/postgres`
- [ ] 6.2 `POST /api/v1/admin/sync` (admin) and `POST /api/v1/sync/requests` (range limit, per-user rate limit), `GET` status; return missing days with dashboard data
- [ ] 6.3 Add `RatedRunMin` to `domain.DailyRecord`, `oee` and `types.ts`
- [ ] 6.4 U04 reads modes (A) and (B); add `erp_row_id` to A01 rows and CSV
- [ ] 6.5 Cache invalidation on snapshot replace

**7. Verification**
- [ ] 7.1 Compare one pilot month with a hand calculation on both machines
- [ ] 7.2 Load test with 200 synthetic machines, one year: p95 dashboard query under 1 s
- [ ] 7.3 Kill the worker mid-backfill and mid-chunk; stop the broker and database

## 9. Test scenarios

U = unit, I = integration (real TimescaleDB/Redis/Mosquitto, stub ERP server).

### Decoding and client

| ID | | Scenario | Expected |
| :--- | :--- | :--- | :--- |
| D1 | U | `finish_qty`/`feed_qty`/`ng_qty`/`actual_ct_min`: `0`, `"0"`, `null`, `""`, absent | zero, zero, nil, nil, nil |
| D2 | U | Quantity `"12.00"`, `"12.5"`, `"abc"` | 12; error; error |
| D3 | U | `ended_at` empty, `0000-00-00 00:00:00`, zone-less, RFC 3339 | nil, nil, Bangkok, as given |
| D4 | U | `part_name` with `&amp;`, `&quot;`, Thai numeric entities | decoded once; payload unchanged |
| D5 | U | Missing id; same row with changed `ended_at`; two identical rows; reordered pages | same key; two keys; stable |
| D6 | U | `total_pages` 0, 1, 3; exactly 500 and 501 rows | all rows, no extra request |
| D7 | U | 500 on page 2; error JSON with status 200; total changes; short count; endless pages | `ErrIncomplete` |
| D8 | U | Pool with 200 jobs: peak concurrency, one error, one panic, cancel | at most 10; others finish |
| D9 | U | Month chunks across year end, leap February, single day, UTC input near midnight | inclusive, no gap or overlap |

### Sync and Layer 1

| ID | | Scenario | Expected |
| :--- | :--- | :--- | :--- |
| S1 | I | Apply the same response twice | no new rows, no dirty marks |
| S2 | I | Row disappears, then reappears | soft-deleted, then revived |
| S3 | I | Incomplete fetch missing rows | nothing deleted |
| S4 | I | Range sync with older rows outside it | outside rows untouched |
| S5 | I | Empty complete response for 100 stored rows | deletion held, alert |
| S6 | I | Same id on two pages | one row, no SQL error |
| S7 | I | Three plan rows with one `job_no`; five defect rows with equal `feed_qty` | all stored |
| S8 | I | Hash-keyed row, next response has real id | one live row |
| S9 | I | Backfill killed after month 3; restart | resumes at month 4 |
| S10 | I | One lot query fails in a chunk | run `PARTIAL`, checkpoint unmoved |
| S11 | I | Down 20 days, restart | reads from `last_success_at - 7d` |
| S12 | I | QC appears 45 days after production | pending lot re-queried; production day updated, not today |
| S13 | I | No QC after 61 days | `OUT_OF_RANGE`; manual sync can still complete it |
| S14 | I | Scheduled and manual runs at once; two identical on-demand posts | serialised; one request |
| S15 | I | Open session fixed in ERP 20 days later | re-fetched, issue resolved |

### Layer 2

| ID | | Scenario | Expected |
| :--- | :--- | :--- | :--- |
| R1 | U | Open session started today, and yesterday | none; `NO_OUT_TIME` |
| R2 | U | Sessions touching, overlapping, nested, three-way, other machine | touching and other machine not flagged; each involved row listed |
| R3 | U | `finish_qty` 0 without note; with note; blank-string note; null quantity; open session | flagged; not; flagged; flagged; not |
| R4 | U | Duplicate `job_no`, identical and differing quantities | all rows listed; count once vs sum |
| R5 | I | Feed 1000 on 4 defect rows with ng 1,2,3,4 | feed 1000, ng 10 |
| R6 | I | No QC rows; one null `ng_qty`; conflicting feed; explicit ng 0; ng above feed | pending; pending; MAX and flag; complete; flagged, not complete |
| R7 | U | Two operators 08:00-12:00 and 10:00-14:00, same machine | ERP 360 min; operators 240 each |
| R8 | U | RUN/STOP/gap inside sessions; RUN outside | only RUN counted; run+stop+unknown = erp |
| R9 | U | Session 22:00-02:00 plus next-day session 01:00-05:00 | 420 min total; 01-02 on first date |
| R10 | U | Lot over two days and two machines, odd split of 7 defects | shares add to 7 |
| R11 | U | Lot total finish 0 or null | nothing allocated, day not complete |
| R12 | U | Part without standard beside one with | unrated excluded from P both sides |
| R13 | I | QC `process_name` differs from the session only by spacing or case | normalised or flagged once section 1 item 10 is settled, not silently pending |
| R14 | U | A lot also run on a second machine | its time is absent from this machine's `erp_min`; QC is still shared |

### Layer 3 and telemetry

| ID | | Scenario | Expected |
| :--- | :--- | :--- | :--- |
| L1 | U | Days 100/100 and 100/300 | A = 50 %, not 66.7 % |
| L2 | U | Zero denominators; pending day | no value; Q and OEE nil, A x P present |
| L3 | U | Day with one complete and one pending lot | `PARTIAL`, coverage below 1 |
| L4 | U | No telemetry | `NONE`, excluded from A and P |
| L5 | U | Solo lot; shared lot 300/100 output, 8 defects | A: solo only; B: 6 and 2; never 4 and 4 |
| L6 | U | One operator, two parts | two rows |
| L7 | I | Session removed | operator row disappears |
| L8 | I | New mark while a day is being processed | processed again |
| L9 | I | Duplicate, late and out-of-order MQTT messages | same intervals |
| L10 | I | Heartbeat lost 10 min; database down 10 min | UNKNOWN gap; no events lost |
| L11 | I | Monthly view against `oee.Aggregate` on the same rows | A, Q, `work_days`, `pending_days` equal; P too once 6.3 lands |
| L12 | I | Migration up, down, up | succeeds |
