# Phase 4 — Implementation Plan: Advanced traffic management and resilience

_Written 2026-12-16, before implementation (AGENTS.md A.1)._

## 0. Inputs reviewed

- AGENTS.md, PROJECT_STATUS.md, the Phase 3 completion report and ADR index.
- ADR-0009 (bounded queues), ADR-0010 (conservative failure) and ADR-0014 (adaptive defaults).
- Architecture docs:
  - 03-data-plane §2–4: pipeline stages, sequence diagrams, shared budgets.
  - 07-core-interfaces §5–8: classifier, queue manager, rate limiter, circuit breaker.
  - 11-adaptive-concurrency.
- Threat model: T-01, T-09 and T-17.
- Requirements FR-DP-09 (queues), FR-DP-13 (keyed rate limits), FR-DP-14 (circuit breaker)
  and FR-DP-15 (shared budgets).
- Gateway code:
  - `admission` (atomic limiter and permit, token bucket);
  - `control` (per-scope controllers);
  - `gateway` (prefix classifier, pipeline, admin listener).

FR-DP-16 (retries) is listed for Phase 4 in the requirements but is **not part of the Phase 4
prompt**. The gateway still never retries (compliant). Retries stay deferred and are documented
as such.

## 1. Scope (from the phase prompt)

| # | Area | Deliverable |
|---|---|---|
| 1 | Classification | Match on method, host, path prefix or **route template** (`/api/events/{id}`, `/files/{*}`), and explicitly configured header values. Routes map to **workload groups**. A configurable **default workload** catches unmatched requests. Metric labels are only configured names. |
| 2 | Hierarchical budgets | Concurrency at application (upstream), route, workload-group and **shared-resource budget** level. Budgets take weighted units (`cost`). Acquisition is all-or-nothing with rollback. Each scope may be fixed or adaptive (Phase 3 controllers). |
| 3 | Bounded queues | One scheduler per gateway. Each workload has a FIFO (or opt-in LIFO) waiter queue bounded by `max_length`, plus a global cap. It honours `max_wait`, client cancellation and request deadlines. Scheduling uses strict priority with **aging** (starvation prevention) and **weighted fair share** among workloads of equal priority. Overflow gives `queue_full`; wait expiry gives `queue_timeout`. Workloads set to `admission: reject` never wait. Bodies are never read while a request waits. |
| 4 | Rate limiting | Token buckets at global, application, route and workload level, plus **per-client** buckets. Client identity is the connection IP, or a header only when the peer is a trusted proxy. Client state is bounded (sharded LRU with `max_clients`) and idle entries expire. On a later rejection, tokens already taken are refunded. |
| 5 | Circuit breakers | Per application (upstream): closed, open, half-open. Rolling window, minimum samples, failure-ratio threshold, `open_duration`, and a bounded number of half-open trial requests. Only upstream failures count (5xx set, timeouts, connect errors). `POST /circuits/{upstream}/reset` and `/open` on the admin listener require the token; mutations are disabled without one. |
| 6 | Request lifecycle | Explicit states: received → classified → (queued) → admitted → forwarded → completed / rejected / cancelled / timed_out, plus `failed` for upstream transport errors. Transitions are checked. Every terminal state releases every resource exactly once, and a terminal-state metric records it. |
| 7 | Policies | Named `policies` bundle the admission strategy, queue strategy, priority and weight, rate limits, deadline, concurrency algorithm and long-lived policy. Workloads reference a policy and may override it. Priority is never inferred from names; the default is `normal`. |
| 8 | Long-lived connections | WebSocket upgrades and workloads marked `long_lived` use a separate bounded stream limiter, never wait in the queue, enforce `max_duration`, and are excluded from controller samples so they cannot distort adaptive limits. |
| 9 | Tests | Mixed-cost, shared contention, priorities, queue saturation, cancellation races, failure and recovery, long-lived connections, memory stability. Also race tests, gateway integration tests, a smoke test and k6 scenarios. |

Out of scope: retries, control plane, dashboard, distributed state, config hot-reload (Phase 5),
and automatic per-class cost estimation.

## 2. Design summary

- **Admission order:**

  validate → classify → body limit → circuit → rate limits (global → app → route → workload →
  client) → concurrency (route → workload → budgets → app) → queue → proxy.

  This order follows 03-data-plane §2: cheap rejections first, and nothing that will be rejected
  anyway takes a queue slot.
- **Fast path stays lock-free.** When no request is waiting, admission is the existing CAS
  `AcquireAll`. The scheduler mutex is used only when waiters exist, when enqueuing, and when a
  release finds waiters (one atomic counter check).
- **Wake-ups:** permit release, a limit increase (controller), a waiter timeout and the 250 ms
  ticker (safety net). Hand-off happens under the scheduler mutex, so a waiter is either granted
  (and owns the permit) or removed (and owns nothing). A grant that races with cancellation is
  released immediately and never forwarded. Forwarding happens only from the single return path
  of `Admit`.
- **Scheduling:** strict priority (critical > high > normal > low) with aging. A waiter is
  promoted one level per `aging_interval` it has waited. Within a level, stride scheduling uses
  workload weights. A head waiter whose own scopes are full is skipped, so the scheduler stays
  work-conserving without breaking FIFO inside a workload.
- **Bounds:**
  - Configuration: ≤ 256 workloads, ≤ 128 budgets, ≤ 64 policies.
  - Queues: per-workload `max_length` ≤ 100 000, and a global `limits.queue.max_total`
    (default 10 000).
  - Per-client buckets: ≤ `max_clients` (default 100 000) across 64 shards, with idle expiry.
  - Circuit window: fixed 10 buckets.
- **Metrics:**
  - existing: incoming, rejections, completed;
  - per workload: queue length and wait histograms;
  - circuit state and transitions;
  - per-client rejections as counts only (no client identity in labels);
  - lifecycle terminal states.
- **Fallback (ADR-0010):**
  - Circuit `open` rejects visibly.
  - Missing telemetry keeps the Phase 3 behaviour.
  - When a circuit opens, waiters for that upstream are rejected (`circuit_open`) instead of
    waiting out their timeout.

## 3. Configuration (backward compatible)

```yaml
limits:
  default_workload: default          # unmatched requests (auto-created with defaults if absent)
  queue: { max_total: 10000, aging_interval: 100ms }
  client_identity: { source: ip }    # ip | header:<Name> (header believed only from trusted proxies)
  max_clients: 100000
  client_idle_ttl: 5m
policies:
  - name: interactive
    admission: queue                 # queue | reject
    queue: { strategy: fifo, max_length: 200, max_wait: 250ms }
    priority: high                   # critical | high | normal | low
    weight: 1
    deadline: 2s
    rate_limit: { rps: 500, burst: 100 }
    client_rate_limit: { rps: 20, burst: 40 }
budgets:
  - { name: database, max_concurrency: 8 }   # or concurrency: {algorithm: gradient, ...}
workloads:
  - name: checkout
    policy: interactive
    max_concurrency: 32
    budgets: [{ name: database, cost: 1 }]
  - name: events
    long_lived: { max_streams: 500, max_duration: 30m }
upstreams:
  - name: app
    url: http://app:8000
    rate_limit: { rps: 2000, burst: 400 }
    circuit_breaker: { enabled: true, window: 10s, min_requests: 20, failure_ratio: 0.5,
                       open_duration: 5s, half_open_requests: 3, failure_statuses: [502, 503, 504] }
routes:
  - name: event-detail
    path: /api/events/{id}           # template; or path_prefix
    methods: [GET]
    hosts: [shop.example.com]
    headers: { X-Client-Tier: partner }
    workload: checkout
```

Phase 2/3 configurations keep working unchanged: `path_prefix` routes, route `max_concurrency`
and route `rate_limit`. Without workloads, every request uses the default workload, whose default
policy is `admission: reject` (Phase 3 behaviour, no queue). Queueing is opt-in.

## 4. Implementation steps

1. `config`: new types, policy resolution, defaults, validation (bounds, references, template
   syntax), environment variables for the default workload's queue (`FLOWSHIELD_QUEUE_*`).
2. `admission`:
   - weighted limiter acquire (`cost` units);
   - `Permit` gains release hooks;
   - token-bucket `Refund`;
   - `ClientLimiter` (sharded, bounded, expiring).
3. `classify` (in `gateway`): compiled matchers ranked by specificity, then configuration order.
4. `queue` package: scheduler, waiters, priority and aging, stride fairness, LIFO/FIFO,
   cancellation and deadlines, `RejectWhere`.
5. `circuit` package: breaker state machine with an injected clock.
6. `gateway`:
   - pipeline integration;
   - lifecycle state machine;
   - long-lived handling;
   - deadlines;
   - metrics;
   - admin endpoints (`/queues`, `/circuits`, reset/open);
   - status.
7. Demo backend: `/api/stream` (bounded SSE) for long-lived tests.
8. Compose: optional config file mount (`GATEWAY_CONFIG_FILE`) and a Phase 4 example
   configuration for the benchmarks.
9. Tests:
   - unit tests for every package, with injected time and no sleeps in algorithm tests;
   - randomized permit-leak and queue-invariant stress under `-race`;
   - gateway integration tests (httptest upstreams);
   - smoke test checks;
   - k6 scenarios `priority` (high/low under overload) and `shared-budget`;
   - a sustained-overload memory check.
10. Docs:
    - `12-traffic-management.md`;
    - ADR-0015 (scheduler and queueing policy) and ADR-0016 (client identity and circuit
      breaker defaults);
    - threat model updates;
    - gateway docs and example config;
    - status, changelog and completion report.

## 5. Risks

| Risk | Mitigation |
|---|---|
| Lost wake-ups or a grant to a departed waiter | All hand-offs happen under one mutex; ticker safety net; randomized race tests with invariant checks |
| Scheduler lock contention under overload | Fast path lock-free; the lock is held only for O(workloads) work per release |
| Queueing hides overload from controllers | RTT excludes queue time by construction; queue wait is a separate metric; `max_wait` is bounded |
| Priority starvation | Aging plus bounded `max_wait`; tests prove low priority progresses under constant high load |
| Spoofed client identity | Header identity only from trusted proxies; default is the connection IP |
| Circuit flapping | Minimum samples, half-open trial cap, open duration |
| Config complexity | Policies, defaults and validation that report every error; old configs unchanged |

## 6. Acceptance mapping

| Criterion | Evidence planned |
|---|---|
| Endpoint-level protection functions correctly | Classifier and integration tests; k6 mixed/priority |
| Shared concurrency budgets are enforced | Budget tests (two routes, one budget) and the k6 shared-budget scenario |
| Queues remain bounded | Queue unit tests, overflow integration tests, memory check |
| Scheduling prevents unintended starvation | Aging and fairness unit tests; k6 priority scenario |
| Circuit breakers recover correctly | State machine tests; failure → recovery integration test |
| Permits are never leaked | Randomized stress test asserting in-flight and queue length return to 0 |
| Resource consumption bounded | Client-table, queue and memory tests; sustained-overload `docker stats` |
| Race-detection and integration tests pass | `make test`, `make test-integration`, `make test-standalone` |
