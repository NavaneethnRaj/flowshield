# 12 — Advanced Traffic Management (Phase 4)

This document describes the gateway's traffic management. It covers:
- endpoint-aware classification;
- hierarchical concurrency budgets;
- bounded queues and scheduling;
- layered and per-client rate limits;
- circuit breakers;
- the request lifecycle;
- protection policies;
- long-lived connections.

Decisions: [ADR-0015](../adr/0015-queue-scheduling.md) and
[ADR-0016](../adr/0016-client-identity-circuit-breaker-long-lived.md).

Code: `gateway/internal/{config,admission,queue,circuit,gateway}`.

## 1. Pipeline

```mermaid
flowchart LR
    A[Receive] --> B[Classify<br/>route → workload]
    B --> C{Validate<br/>& body limit}
    C -->|bad| R1[reject]
    C --> D{Circuit<br/>breaker}
    D -->|open| R2[503 circuit_open]
    D --> E{Rate limits<br/>global → app → route<br/>→ workload → client}
    E -->|empty| R3[429 rate_limited /<br/>client_rate_limited]
    E --> F{Long-lived?}
    F -->|yes| S{Stream slot}
    S -->|none| R4[503 stream_limit]
    S --> P[Proxy]
    F -->|no| G{Concurrency claims<br/>route → workload →<br/>budgets → app}
    G -->|free| P
    G -->|full, workload waits| Q[Bounded queue]
    G -->|full, no wait| R5[503 concurrency_limit]
    Q -->|granted| P
    Q -->|full / timeout / deadline| R6[503 queue_full /<br/>queue_timeout / deadline_exceeded]
    P --> Z[Release permit, feed<br/>controllers & breaker]
```

Cheap rejections come first. Nothing that will be rejected anyway takes a rate-limit token from
another scope (tokens are refunded), a queue slot or an upstream connection.

## 2. Endpoint-aware classification

A **route** matches when all of its conditions hold:

| Condition | Configuration | Notes |
|---|---|---|
| Method | `methods: [GET]` | Optional |
| Host | `hosts: [shop.example.com, "*.example.com"]` | Case-insensitive; port ignored |
| Path | `path_prefix: /api/` **or** `path: /api/events/{id}` | Templates: `{name}` is one segment, `{*}` / `{*name}` is the rest (last segment only) |
| Headers | `headers: {X-Tier: partner}` | Exact values. By default these are believed only when the TCP peer is a trusted proxy (`header_source: trusted_proxy`), so clients cannot choose their own workload. `header_source: any` is an explicit opt-out |

- **Path normalisation.** Matching uses the cleaned, decoded path, so dot segments and repeated
  slashes cannot bypass a route.
- **Templates.** A template matches segment by segment without allocating, and ignores a
  trailing slash.
- **Most specific route wins.** Routes are ranked by:
  1. host conditions (virtual hosts first; Phase 5, ADR-0017 §6);
  2. then literal path length;
  3. then exact template over prefix or catch-all;
  4. then more header conditions;
  5. then a method filter;
  6. then configuration order.

  Phase 4 ranked path length before hosts. It changed so that one application's host-less paths
  can never capture another application's hostname.

  Unmatched requests use the `default` route and the default workload (`limits.default_workload`).
- **Bounded metric cardinality.** Metric labels are route, workload and budget names from
  configuration (at most 1 000 routes, 256 workloads and 128 budgets) plus closed enumerations.
  Request paths, hosts, header values and client identities never become label values.
  `/status` reports header-condition names but not their values.

## 3. Hierarchical concurrency budgets

```mermaid
flowchart TB
    R1[route: orders] --> W1[workload: checkout]
    R2[route: payments] --> W1
    R3[route: catalog] --> W2[workload: browse]
    W1 -->|cost 2| B[budget: database]
    W2 -->|cost 1| B
    W1 --> U[application: upstream]
    W2 --> U
```

A request claims one unit of its route scope (if configured) and one unit of its workload scope
(if configured). It then claims `cost` units of each shared budget its workload lists, sorted by
name, and finally one unit of the application (upstream) scope.

- **All or nothing.** `admission.AcquireClaims` takes the claims in that fixed order. If any
  claim fails, everything already taken is rolled back. A `Permit` releases in reverse order
  exactly once, whatever the outcome.
- **Fixed or adaptive.** Every scope may be fixed (`max_concurrency`) or adaptive (a Phase 3
  `concurrency` block). An adaptive scope learns from the requests that held it.
- **Shared resources need explicit budgets.** Independently adaptive endpoint limits do **not**
  protect a shared downstream resource. Two endpoints that each look healthy can together
  saturate one database, so shared resources are modelled explicitly as budgets.
  `TestSharedBudgetEnforcedAcrossRoutesAndWorkloads` shows a budget of 4 binding while each route
  alone would allow 10.

## 4. Bounded queues and scheduling (ADR-0015)

- **One scheduler per gateway.** Each workload has one waiter list, bounded by
  `queue.max_length` (≤ 100 000). The gateway-wide `limits.queue.max_total` (default 10 000)
  caps all waiters together. A waiter is a small struct: request bodies stay unread in the
  client connection while the request waits.
- **Admission strategy:**
  - `admission: reject` (the default, which is the Phase 3 behaviour) rejects at once when a
    scope is full.
  - `admission: queue` waits up to `queue.max_wait` (default 250 ms) or the request deadline,
    whichever is earlier.
- **Lock-free fast path.** When nobody waits, admission is the CAS path. While waiters exist,
  queueable requests go through the scheduler, so newcomers cannot overtake them. Workloads that
  do not wait still try once directly.
- **Wake-ups:** permit release, a controller raising a limit, and a 250 ms ticker as a safety net.
- **Dispatch order.** Among queue heads, the scheduler picks:
  1. the lowest **effective priority level**, where `critical` = 0 … `low` = 3, minus one level
     per `aging_interval` (default 100 ms) that the queue's oldest waiter has waited;
  2. then the lowest **stride pass**, giving weighted fair share between workloads of equal
     level;
  3. then the oldest request.

  A head whose own scopes are full is skipped, so freed capacity always goes to someone who can
  use it.
- **Starvation guard.** Every `limits.queue.starvation_guard`-th grant (default every 10th) goes
  to the queue whose oldest waiter has waited longest, whatever its priority. Aging alone does
  not prevent starvation when the higher-priority queue is itself permanently backlogged,
  because its waiters age just as fast. The Phase 4 priority benchmark measured this: without
  the guard, batch got 46 of 38 526 requests; with it, 3 473 (≈ 10 % of capacity).
- **Queue strategy:** `fifo` (default) or `lifo` (opt-in; when full, the oldest waiter is
  evicted).
- **Cancellation safety.** Grants and removals happen under the scheduler mutex. A waiter is
  either granted (and owns the permit) or removed (and owns nothing). A grant that races with
  cancellation or timeout is released immediately and **never forwarded**. Forwarding happens
  only from the single return path of `Admit`.
- **Circuit and shutdown.** When a circuit opens, that upstream's waiters are rejected
  (`circuit_open`) instead of waiting out `max_wait`. On shutdown, waiters get
  `503 shutting_down`.
- **Queue time stays out of controller latency.** Controller RTT is measured from dispatch, so
  queueing never inflates the latency signal. Queue time has its own histogram,
  `flowshield_queue_wait_seconds{workload,outcome}`.

## 5. Rate limiting

| Level | Configuration | Reason code |
|---|---|---|
| Gateway (global) | `limits.rate_limit` | `rate_limited` |
| Application | `upstreams[].rate_limit` | `rate_limited` |
| Route | `routes[].rate_limit` | `rate_limited` |
| Workload | `rate_limit` in a workload or policy | `rate_limited` |
| Per client | `client_rate_limit` in a workload or policy | `client_rate_limited` |

- **Burst policy.** Every limit is a token bucket: `rps` sustained, `burst` capacity.
- **Refunds.** When a later bucket rejects, tokens taken by earlier buckets are refunded, so one
  scope's rejections never drain another scope's budget.
- **Client identity:**
  - **Default: `client_identity: ip`.** The identity is the TCP peer address. When the peer is
    a trusted proxy, it is instead the rightmost untrusted `X-Forwarded-For` hop. IPv6 addresses
    are aggregated to their /64, so one host cannot rotate addresses to evade its limit.
  - **Header identity: `client_identity: header:X-Client-Id`.** The header is believed only from
    a trusted proxy. From any other peer the IP is used. A spoofed header never creates new
    identities.
- **Bounded per-client state:**
  - at most `limits.max_clients` entries (default 100 000), split over 64 shards;
  - least-recently-used eviction when full;
  - entries idle longer than `client_idle_ttl` (5 min) expire through a sweep every 5 s.
  - Keys are hashed with a per-process seed, so raw identities are not stored.
  - Trade-off: an evicted client restarts with a full bucket.

## 6. Circuit breakers (ADR-0016)

There is one breaker per upstream, **enabled by default**. It can be disabled with
`circuit_breaker.enabled: false` or `FLOWSHIELD_CIRCUIT_BREAKER=false`.

| Setting | Default | Meaning |
|---|---|---|
| `window` | 10 s | Rolling window (10 buckets) |
| `min_requests` | 20 | No decision below this many counted requests |
| `failure_ratio` | 0.5 | Opens when failures ÷ requests ≥ ratio |
| `open_duration` | 5 s | Recovery interval before trial requests |
| `half_open_requests` | 3 | Trial requests; all must succeed to close; one failure reopens |
| `failure_statuses` | 502, 503, 504 | Upstream statuses counted as failures |

- **What counts as a failure:** upstream transport errors (connect, TLS, protocol, aborted
  response), timeouts, and the configured statuses.
- **What does not count:** gateway rejections (load shedding), client cancellations, client
  errors and 4xx. `TestLocalRejectionsDoNotTripCircuit` checks this.
- **Trial slots.** A trial whose request is rejected locally gives its slot back, so trials are
  never lost.
- **Open circuit.** Requests get `503 circuit_open` with `Retry-After` set to the remaining open
  time.
- **Manual control.** `POST /circuits/{upstream}/open` holds the circuit open until it is reset.
  `POST /circuits/{upstream}/reset` closes it. Both are on the admin listener, require the
  bearer token, and are refused with `403 admin_token_required` when no token is configured.
- **Observability.** `GET /circuits` returns snapshots.
  `flowshield_circuit_state{upstream,state}` and
  `flowshield_circuit_transitions_total{upstream,from,to,reason}` are exported, and every
  transition is logged.

## 7. Request lifecycle

```mermaid
stateDiagram-v2
    [*] --> received
    received --> classified
    classified --> queued
    classified --> admitted
    queued --> admitted
    admitted --> forwarded
    forwarded --> completed
    classified --> rejected
    queued --> rejected
    admitted --> rejected
    forwarded --> rejected
    classified --> cancelled
    queued --> cancelled
    admitted --> cancelled
    forwarded --> cancelled
    classified --> timed_out
    queued --> timed_out
    admitted --> timed_out
    forwarded --> timed_out
    admitted --> failed
    forwarded --> failed
```

- **`failed`** is an addition to the prompt's list. It covers upstream transport failures that
  are not timeouts (connect, TLS, protocol, aborted response).
- **`completed`** means the upstream answered, whatever the status.
- **Transitions are checked.** An illegal one is counted in
  `flowshield_lifecycle_violations_total` and never panics the request path. The first terminal
  state wins.
- **Each request is counted once** in `flowshield_requests_terminal_total{route,workload,state}`.
- **Cleanup is tied to terminal states.** Every terminal path:
  - releases the permit (deferred, including on the reverse proxy's abort panic);
  - records the breaker outcome or returns the trial slot;
  - removes the waiter.

  `TestNoLeaksUnderMixedChaos` drives 3 000 requests through queues, budgets, deadlines, client
  timeouts, aborted and failing upstream responses. It asserts:
  - every scope returns to 0 in flight;
  - no waiters remain;
  - incoming equals terminal;
  - there are no lifecycle violations;
  - goroutines return to the baseline.

## 8. Protection policies

`policies` are named bundles. Workloads reference one with `policy:` and may override any field.

| Field | Values (default) |
|---|---|
| `admission` | `reject` (default), `queue` |
| `queue` | `strategy: fifo/lifo`, `max_length` (128), `max_wait` (250 ms) |
| `priority` | `critical`, `high`, `normal` (default), `low` |
| `weight` | 1–1000 (1): fair share among equal priority |
| `deadline` | Total time in the gateway including queueing (none: upstream `request_timeout`) |
| `rate_limit`, `client_rate_limit` | Token buckets |
| `concurrency` | A Phase 3 controller for the workload scope (fixed, aimd, gradient) |
| `long_lived` | `max_streams`, `max_duration` (see §9) |

Business importance is **never inferred** from route or endpoint names. Every workload is
`normal` unless configured otherwise. Circuit-breaker settings live on upstreams (and the
`limits` default), because they describe an application, not a workload.

## 9. Long-lived connections

**Which requests are long-lived:** WebSocket upgrades (when `server.allow_websocket` is set) and
requests of workloads with `long_lived`.

**What changes for them:**
- They take a **stream slot**: the workload's `max_streams`, or the gateway-wide
  `limits.long_lived.max_streams` (default 1 000).
- They take no concurrency permit, because a stream held for an hour would pin an adaptive limit.
- They never queue.
- They end after `max_duration` (default 1 h).
- They are excluded from controller samples, because a stream's duration is not a latency signal.

Rejection: `503 stream_limit`.

## 10. Configuration example

See [`configs/gateway.example.yaml`](../../configs/gateway.example.yaml).

Environment shortcuts for the default workload:
- `FLOWSHIELD_ADMISSION`
- `FLOWSHIELD_QUEUE_MAX_LENGTH`
- `FLOWSHIELD_QUEUE_MAX_WAIT`
- `FLOWSHIELD_CLIENT_RATE_LIMIT_RPS` / `_BURST`
- `FLOWSHIELD_CLIENT_IDENTITY`
- `FLOWSHIELD_CIRCUIT_BREAKER`

## 11. Limitations

- **Head-of-line blocking within a workload.** Only a queue's head is considered. If a workload
  mixes routes with different scopes, a blocked head delays waiters behind it whose scopes are
  free. Put such routes in separate workloads.
- **Priority is not strict.** With both classes backlogged, the guard gives lower priorities
  about 1/`starvation_guard` of grants, so interactive got 88 % of its requests through instead
  of 97 % in the benchmark. Set `starvation_guard: 0` for strict priority (lower classes may
  then starve). Aging (100 ms per level) also lets a `low` waiter reach `high` after 200 ms
  when high-priority waiters are younger.
- **Per-instance state.** Queues, budgets, client buckets and breakers are per gateway instance
  (Phase 8).
- **Costs are configured.** Budget costs are not estimated automatically.
- **Retries** (FR-DP-16) are not implemented. The gateway never retries.
- **Fairness is between workloads,** not between clients inside a workload. Per-client fairness
  inside a queue is not implemented; per-client rate limits are the tool for that.
