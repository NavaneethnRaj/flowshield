# Phase 4 — Completion Report

_Advanced traffic management and resilience. Completed 2026-12-17._

Plan: [`phase-4-plan.md`](phase-4-plan.md). Design: [`12-traffic-management.md`](../architecture/12-traffic-management.md).
Decisions: [ADR-0015](../adr/0015-queue-scheduling.md) (queues and scheduling) and
[ADR-0016](../adr/0016-client-identity-circuit-breaker-long-lived.md) (client identity, circuit
breakers, long-lived connections).

## 1. Implemented functionality

| Prompt section | Implementation |
|---|---|
| 1. Endpoint-aware classification | Routes match on method, host (`*.` wildcards), path prefix or **route template** (`/api/events/{id}`, `/files/{*}`), and explicitly configured header values (believed only from trusted proxies unless `header_source: any`). Routes map to **workload groups**. The most specific route wins. A configurable **default workload** catches unmatched requests. Metric labels are only configured names, so cardinality stays bounded. |
| 2. Hierarchical concurrency | Application (upstream), route, workload-group and **shared-resource budget** scopes, the last with weighted `cost`. `AcquireClaims` acquires route → workload → budgets (by name) → application, all or nothing with rollback. `Permit` releases in reverse order exactly once. Each scope is fixed or adaptive (Phase 3 controllers). |
| 3. Bounded queues | `internal/queue`: one scheduler with per-workload queues (FIFO, or opt-in LIFO). Bounds: `max_length` per queue, `max_total` overall, `max_wait`, plus request deadlines and cancellation. Scheduling: strict priority with aging and a **starvation guard**, weighted fair share among equal priorities, and skipping of heads that cannot use the freed capacity. Overflow is rejected (`queue_full`); `admission: reject` workloads never wait. Bodies are never read while waiting. A request is never forwarded twice when a grant races with cancellation. |
| 4. Rate limiting | Token buckets at gateway, application, route and workload level (rate and burst), with **refunds** when a later bucket rejects. **Per-client** buckets use the IP (IPv6 /64), or a header only from trusted proxies. The client table is bounded (sharded LRU, `max_clients`), idle entries expire, and keys are stored only as seeded hashes. |
| 5. Circuit breakers | `internal/circuit`: closed, open and half-open states; rolling window; minimum samples; failure-ratio threshold; recovery interval; a bounded number of trial requests. Manual `POST /circuits/{upstream}/reset` and `/open` (token required). Only upstream failures count; local load shedding never does. An opening circuit rejects that upstream's waiters. |
| 6. Request lifecycle | received → classified → queued → admitted → forwarded → completed / rejected / cancelled / timed_out, plus **failed** for upstream transport errors. Transitions are checked (`flowshield_lifecycle_violations_total`). Each request is counted once in `flowshield_requests_terminal_total`. Cleanup happens on every path. |
| 7. Policies | Named `policies` set the admission strategy, queue strategy and bounds, priority, weight, deadline, rate limit, client rate limit, concurrency algorithm and long-lived policy. Workloads reference a policy and may override any field. Priority is never inferred (the default is `normal`). Circuit-breaker settings are per upstream and in `limits`. |
| 8. Long-lived connections | WebSockets and `long_lived` workloads use stream slots (per workload or gateway-wide), take no concurrency permit, never queue, are cut off at `max_duration`, and are excluded from controller samples. |

**Supporting work:**
- **Admin:** `GET /queues` and `GET /circuits`; `/status` shows workloads, budgets and streams.
- **Reasons:** six new closed-enum rejection reasons.
- **Metrics:** queue events and waits, circuit state and transitions, client-table size and
  drops, terminal states.
- **Environment:** `FLOWSHIELD_ADMISSION`, `_QUEUE_MAX_LENGTH`, `_QUEUE_MAX_WAIT`,
  `_CLIENT_RATE_LIMIT_RPS` / `_BURST`, `_CLIENT_IDENTITY` and `_CIRCUIT_BREAKER`.
- **Demo backend:** a bounded SSE `/api/stream` endpoint.
- **Compose:** `./configs` mounted read-only; `GATEWAY_CONFIG_FILE` and the queue and breaker
  variables are passed through.
- **k6:** `priority` and `burst` scenarios, and `make compare-traffic`.

## 2. Architectural decisions

- **ADR-0015: one scheduler, per-workload queues.**
  - Decisions are atomic under one mutex, which is taken only when someone waits.
  - Dispatch order: priority with aging, then stride fairness, then oldest. Blocked heads are
    skipped.
  - The **starvation guard** sends every n-th grant (default 10) to the longest waiter.
  - Queueing is opt-in (`admission: reject` by default keeps Phase 3 behaviour). LIFO is
    opt-in only.
- **ADR-0016: identity, breakers and long-lived connections.**
  - Client identity is the IP; headers are believed only from trusted proxies.
  - The client table is bounded and idle entries expire.
  - **Circuit breakers are on by default** with conservative thresholds; only upstream
    failures count.
  - Long-lived connections use stream slots, not concurrency permits.
- **Retries (FR-DP-16)** are listed for Phase 4 in the requirements but are not in the Phase 4
  prompt, so they are deferred. The gateway still never retries.

## 3. Files created or modified

**Created:**
- `gateway/internal/queue/{queue,queue_test}.go`
- `gateway/internal/circuit/{breaker,breaker_test}.go`
- `gateway/internal/admission/clients.go`
- `gateway/internal/config/{traffic,template,traffic_test}.go`
- `gateway/internal/gateway/{workload,lifecycle,traffic_admin,traffic_test}.go`
- `load-tests/scenarios/{priority,burst}.js`
- `configs/bench/phase4-workloads.yaml`
- `docs/architecture/12-traffic-management.md`
- `docs/adr/{0015-queue-scheduling,0016-client-identity-circuit-breaker-long-lived}.md`
- `docs/phases/phase-4-{plan,completion}.md`
- `docs/benchmarks/results/2026-12-17T0541Z-phase4-compare/`

**Modified:**
- Gateway:
  - `admission/{limiter,tokenbucket,admission_test}.go`: weighted claims, release hook, refund
  - `config/{config,load,validate}.go`
  - `gateway/{gateway,handler,routes,reasons,upstream,gateway_test,bench_test}.go`
  - `telemetry/metrics.go`
- Demo backend: `src/demo_backend/app.py` and `tests/test_api.py` (`/api/stream`)
- Load tests: `load-tests/lib/common.js` (request headers) and `load-tests/analysis/compare.py`
  (Phase 4 configurations; unknown configurations are shown, never dropped)
- Scripts: `scripts/{compare,smoke-test}.sh`
- Environment: `compose.yaml`, `.env.example`, `Makefile`
- Docs:
  - `configs/gateway.example.yaml`
  - `README.md`, `DEVELOPMENT.md`, `CHANGELOG.md`, `PROJECT_STATUS.md`
  - `docs/architecture/{README,03-data-plane,08-performance-objectives,10-gateway,11-adaptive-concurrency}.md`
  - `docs/adr/README.md`
  - `docs/security/threat-model.md` (§4a)
  - `docs/phases/roadmap.md`

## 4. Test execution results

**`make test`:**

```
ok  	flowshield/gateway/internal/admission	1.135s
ok  	flowshield/gateway/internal/circuit	1.067s
ok  	flowshield/gateway/internal/config	1.083s
ok  	flowshield/gateway/internal/control	14.099s
ok  	flowshield/gateway/internal/gateway	6.330s
ok  	flowshield/gateway/internal/queue	1.229s
All checks passed!
56 passed in 2.16s
compose config: OK
checked 265 markdown files, 235 relative links, 22 mermaid blocks
docs-check: OK
```

The gateway steps run gofmt, `go vet` and `go test -race`. The demo backend runs 56 tests.

**Gateway test functions:** 118, of which 46 are new in Phase 4.

| File | Tests | What they cover |
|---|---:|---|
| `queue_test.go` | 11 | Fast path / no-wait; FIFO grant on release; overflow and global cap; max wait and deadline; priority then aging; weighted fairness (3:1 gives 27–33 of 40); blocked head skipped with rollback; `RejectWhere` / `Close`; LIFO eviction; **starvation guard** (0 → low gets 0 while high is backlogged; 5 → 8–12 of 50); **randomized stress**: 3 000 requests, hierarchical weighted claims, random cancellation, `RejectWhere`, under `-race`. Every `Admit` returns exactly one of permit or error, every limiter returns to 0, no waiters remain, no limit is exceeded |
| `breaker_test.go` | 9 | Minimum samples; opening on ratio with Retry-After countdown; ignored outcomes; window expiry; half-open close and reopen; a trial slot freed by an ignored outcome; stale trials after reset; manual open until reset; concurrent use with the trial bound |
| `admission_test.go` (+5) | 13 | Weighted all-or-nothing claims with rollback and release hook; refund ≤ burst; per-client burst and refill; table bounded at 256 of 10 000 clients and expiry; nil and race |
| `config/traffic_test.go` | 5 | Policy and override resolution; environment variables; 24 invalid configurations, each rejected for the intended reason; template parsing; shipped example and bench configs load |
| `gateway/traffic_test.go` | 16 | Classification matrix; spoofed-header refusal and bounded labels; shared budget across routes (4 units binding while routes allow 10); workload budget; queue admit, overflow, timeout and cancellation; workload deadline in queue and upstream; priority plus no-wait workload; client limits with untrusted and trusted identity; layered limits with refunds; circuit open → fast fail → half-open → closed; manual control with queued rejection; 401 and 403 for control; local rejections never trip the breaker; long-lived stream slots, `max_duration`, no samples; **mixed chaos** (3 000 requests: all terminal states reached, no leaks, incoming = terminal, no lifecycle violations, goroutines back to baseline); status and queues endpoints |

Chaos test terminal states from one run: completed 357, rejected 1 912, timed_out 588,
cancelled 136, failed 3. Total 3 000, equal to incoming.

**Integration:**
- `make test-integration`: **77 passed, 0 failed**. New checks: `/circuits` closed, `/queues`
  lists the default workload, terminal-state metric exported.
- `make test-standalone`: **8 passed, 0 failed**.
- `make diagrams-check`: OK.

## 5. Docker validation

- The gateway image was rebuilt through Compose for every benchmark configuration. The container
  was healthy each time, including with `GATEWAY_CONFIG_FILE=/etc/flowshield/bench/phase4-workloads.yaml`
  (configuration mounted read-only).
- Through Docker, both `X-Workload` classes were classified into their workloads (checked through
  `flowshield_requests_terminal_total`).
- The admin port is still unpublished. Control endpoints need the token.
- The development configuration was restored after the benchmarks (empty `GATEWAY_*` Phase 4
  variables mean built-in defaults).

## 6. Measured performance

All results are from the single-host reference environment: backend `/api/slow` with 16 workers
× 50 ms, which gives 320 req/s nominal capacity. The SLO is 500 ms and the client timeout is 2 s.
All runs use the gradient controller.

Each configuration ran each scenario once (n = 1), so these results show direction, not spread.

Raw data: [`2026-12-17T0541Z-phase4-compare/COMPARISON.md`](../benchmarks/results/2026-12-17T0541Z-phase4-compare/COMPARISON.md).

### 6.1 Goodput / offered load

| Scenario | No queue (Phase 3 default) | FIFO queue (256, 250 ms) | Priority workloads |
|---|---:|---:|---:|
| `burst` (0.5× for 4 s, 2.5× for 1 s; average 0.9×) | 67.3 % | **73.3 %** | 68.2 %¹ |
| `overload` (2× constant) | 45.4 %² | 48.7 % | 48.4 %¹ |
| `priority` (2× constant, 50/50 classes) | 48.4 % | 45.4 % | 48.6 % |

¹ These scenarios send no `X-Workload` header, so all their requests use the default workload,
which has no queue. They behave like the no-queue configuration.

² `overload` and `priority` offer the same load to the no-queue configuration. Their results
differ by 3 points (45.4 % and 48.4 %), which is the run-to-run spread at n = 1. The 45.4 %
run was the first run after a gateway start; its gateway CPU averaged 46 % against 22 %.

**Findings:**
- **The queue helps bursts:** +6 points, because short bursts wait about 250 ms instead of
  being rejected.
- **The queue does not help sustained overload.** It adds latency (success p50 341–409 ms
  against about 97 ms), and rejections arrive after `max_wait` (failed p50 about 251 ms) instead
  of at once (0.3 ms). Queueing is therefore opt-in and per workload.

### 6.2 Priority and starvation prevention (`priority` scenario, per class)

| Configuration | Interactive goodput (of its requests) | Batch goodput | Interactive success p99 |
|---|---:|---:|---:|
| No queue | 18 546 of 38 349 (48 %) | 18 624 of 38 451 (48 %) | 122 ms |
| FIFO queue (one queue for both classes) | 17 385 of 38 388 (45 %) | 17 450 of 38 413 (45 %) | 465 ms |
| Workloads, **without** starvation guard (first run) | 36 997 of 38 274 (**97 %**) | 46 of 38 526 (**0.1 %**) | 363 ms |
| Workloads, **with** starvation guard (every 10th grant) | 33 868 of 38 517 (**88 %**) | 3 473 of 38 283 (**9 %**) | 372 ms |

The first workloads run showed that **aging alone did not prevent starvation**. Both queues were
permanently backlogged, so their waiters aged at the same rate and batch kept losing. This is an
unintended-starvation case under the acceptance criteria.

The starvation guard was added (ADR-0015), unit-tested and the scenario rerun. Batch now
receives about 10 % of capacity while interactive keeps most of it. Both runs are kept as
`workloads/priority-no-guard` and `workloads/priority`.

### 6.3 Queue wait bound (PO-5, client side)

Queue rejections arrived close to the 250 ms `max_wait`:

| Run | Failed p50 | Failed p99 |
|---|---:|---:|
| queue / burst | 250.8 ms | 252.9 ms |
| queue / overload | 250.9 ms | 252.0 ms |
| workloads / priority (with guard) | 250.7 ms | 251.5 ms |
| workloads / priority (without guard) | 250.8 ms | 251.8 ms |
| **queue / priority** | 251.0 ms | **326.9 ms** |

The queue / priority run misses the `max_wait + 10 ms` bound at p99. The cause is not isolated.
That run had the highest gateway CPU (81 % max) and includes client-side time under load.
PO-5 is recorded as partly verified.

### 6.4 Resources

| Measure | Range across all 10 runs |
|---|---|
| Gateway memory, max | 62–80 MiB (container limit 256 MiB) |
| Gateway CPU, average | 19–46 % |

There is no growth with queueing or with the many-client tests. A 1-hour soak (PO-3) was not run.
Memory stability is backed by the bounded-structure tests and the chaos test (goroutines return
to the baseline).

### 6.5 Excluded run

The first no-queue `priority` run tagged requests with names the analyser ignores (it counts only
names starting with `/api`), so its report showed 0 requests. The scenario was fixed and the run
repeated. The mislabelled run directory was deleted, because it holds no usable analysis.

## 7. Security considerations

See threat model §4a.
- **Per-client limits:**
  - spoofed identity headers from untrusted peers are ignored;
  - IPv6 is aggregated to /64;
  - the client table is bounded;
  - raw identities are not stored.
- **Header-based classification** is trusted only from proxies by default.
- **Metrics and status** never contain paths, header values or client identities.
- **Control endpoints** (`/circuits/*/reset|open`) exist only on the admin listener, need the
  token (401 with a wrong one), and are refused with 403 when no token is configured.
- **No hidden fail-open:** no fail-open path was added. Open circuits and full queues reject
  visibly with closed-enum reasons.

## 8. Known limitations

- **Priority is not strict by default.** The guard gives lower classes about 10 % while they are
  backlogged. `starvation_guard: 0` restores strict priority, and with it the starvation risk.
- **Head-of-line blocking inside a workload** that mixes routes with different scopes (12 §11).
- **Queueing adds latency under sustained overload** and delays rejections by up to `max_wait`.
  Use it for bursty workloads.
- **PO-5 missed once** (p99 326.9 ms against the 260 ms bound); the cause is not isolated.
- **n = 1 per run; single host; no soak run.**
- **Retries are not implemented** (FR-DP-16 is deferred; not in the Phase 4 prompt).
- **Breaking defaults:** circuit breakers are on; WebSockets use stream slots.
- **All state is per gateway instance** (Phase 8).

## 9. Acceptance criteria

| Criterion | Status |
|---|---|
| Endpoint-level protection functions correctly | **Met.** Classification matrix, route, workload and budget tests, smoke test |
| Shared concurrency budgets are enforced | **Met.** `TestSharedBudgetEnforcedAcrossRoutesAndWorkloads`, weighted claims test |
| Queues remain bounded | **Met.** Overflow and global cap tests, stress test, k6 runs (`queue_full` rejections) |
| Configured scheduling policies prevent unintended starvation | **Met after a fix.** The benchmark found starvation; the guard was added. Unit test plus rerun: batch 0.1 % → 9 % |
| Circuit breakers recover correctly | **Met.** State-machine tests; open → half-open → closed integration test; manual reset |
| Concurrency permits are never leaked | **Met.** Queue stress (3 000) and gateway chaos (3 000): all scopes return to 0 |
| Resource consumption remains bounded | **Met** for configured bounds and the measured runs (≤ 80 MiB). A long soak is not done (PO-3, Phase 7) |
| Race-detection and integration tests pass | **Met.** `go test -race` for all packages; 77/77 smoke checks; 8/8 standalone |

## 10. Readiness for Phase 5

Ready. Phase 5 (control plane) can distribute the Phase 4 configuration model: policies,
workloads, budgets, routes, breakers. The gateway validates it with hard bounds and reports every
error.

Points for Phase 5:
- **Hot reload (FR-DP-18):** the scheduler, client tables and breakers carry state that a
  reload must preserve or drain.
- **One schema for both sides:** the gateway's YAML validation should become the shared schema
  for the control plane.

Phase 5 starts only from the `phase5` prompt file.
