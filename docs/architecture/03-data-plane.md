# 03 — Data Plane Architecture and Request Lifecycle

Status: **Baseline (Phase 0)** · Last reviewed: 2026-12-16

## 1. Design principles

1. **Everything in memory, nothing blocking.** Admission decisions read only
   in-process state: atomics, mutex-protected small structures, and an immutable
   configuration snapshot behind an atomic pointer (ADR-0006, ADR-0007).
2. **Fail fast, never wait forever.** Every wait has a deadline from the
   request context, the class's maximum queue wait, or the gateway timeouts.
3. **Bounded everything.** Connections, header bytes, body bytes, queue
   length, rate-limit keys, metric label values (ADR-0009).
4. **Reject explicitly.** A rejected request receives a deterministic status
   code, a `Retry-After` header where meaningful, and an
   `X-FlowShield-Reject-Reason` header. Rejections are counted by reason.
5. **The destination is never client-controlled.** The upstream comes from
   configuration only (see the threat model, T-03/T-04).
6. **Explainable adaptation.** Limit changes are emitted as decision events
   containing `old`, `new`, `algorithm`, `signal` and `reason`.

## 2. Request pipeline

Stages run in order. Cheap checks come first, so that hostile or excess traffic
is discarded before it uses scarce resources (queue slots, upstream connections).

| # | Stage | Possible outcome | Status on reject | Reason code |
|---|---|---|---|---|
| 1 | Listener limits (max conns, header size, read-header timeout) | close / 431 / 408 | 431, 408 | `header_too_large`, `client_timeout` |
| 2 | Request validation (method allowlist, no `CONNECT`, absolute-form URI host must match or is ignored) | reject | 400, 405 | `invalid_request` |
| 3 | Header sanitization (hop-by-hop, untrusted `X-Forwarded-*`, `Forwarded`) | continue | — | — |
| 4 | Classification → `Class{id, idempotent, priority, weight, limits}` | continue | — | — |
| 5 | Body size check (`Content-Length` and streaming limit) | reject | 413 | `body_too_large` |
| 6 | Circuit breaker check (per upstream) | reject if open | 503 + `Retry-After` | `circuit_open` |
| 7 | Rate limiter (per key, per class) | reject | 429 + `Retry-After` | `rate_limited` |
| 8 | Admission controller: try to acquire a concurrency slot (class → shared budget → upstream) | admit / enqueue / reject | 503 + `Retry-After` | `concurrency_limit`, `queue_full` |
| 9 | Queue wait (bounded, max wait, cancellation-aware) | admit / reject | 503 + `Retry-After` | `queue_timeout`, `client_cancelled` |
| 10 | Proxy to upstream (streaming, upstream timeouts) | response / error | 502, 504 | `upstream_error`, `upstream_timeout` |
| 11 | Release slot with outcome sample → concurrency controller, capacity estimator, circuit breaker | — | — | — |
| 12 | Telemetry (non-blocking) | — | — | — |

**Why the circuit breaker and rate limiter run before admission:** a request that
will be rejected anyway must not take a queue slot or delay a request that
could succeed. Rate-limited clients therefore cannot fill the queue (threat T-09).

**Why the body size check runs after classification:** body limits MAY differ per
class (for example, upload endpoints).

## 3. Request lifecycle — sequence diagrams

### 3.1 Admitted request (fast path)

```mermaid
sequenceDiagram
    autonumber
    participant C as Client
    participant L as Listener/limits
    participant K as Classifier
    participant B as Circuit breaker
    participant R as Rate limiter
    participant A as Admission controller
    participant P as Reverse proxy
    participant U as Upstream
    participant T as Telemetry
    C->>L: HTTP request
    L->>L: enforce header/conn limits, sanitize headers
    L->>K: request metadata
    K-->>L: Class{id, idempotent, priority}
    L->>B: Allow(upstream)?
    B-->>L: yes (closed)
    L->>R: Allow(key, class)?
    R-->>L: yes
    L->>A: Admit(ctx, class)
    A-->>L: Ticket (slot acquired, inflight < limit)
    L->>P: forward(ctx, request)
    P->>U: proxied request
    U-->>P: response (streamed)
    P-->>C: response
    P->>A: ticket.Release(outcome{latency, status, err})
    A->>A: controller.Update(sample)
    A-->>T: decision + metrics (non-blocking)
```

### 3.2 Queued, then admitted or timed out

```mermaid
sequenceDiagram
    autonumber
    participant C as Client
    participant A as Admission controller
    participant Q as Queue manager
    participant P as Reverse proxy
    participant U as Upstream
    C->>A: Admit(ctx, class)
    A->>A: inflight >= limit
    A->>Q: Enqueue(ctx, class, maxWait)
    alt queue full
        Q-->>A: ErrQueueFull
        A-->>C: 503 Retry-After, reason=queue_full
    else slot released before deadline
        Q-->>A: Ticket
        A->>P: forward
        P->>U: request
        U-->>C: response
    else max wait elapsed
        Q-->>A: ErrQueueTimeout
        A-->>C: 503 Retry-After, reason=queue_timeout
    else client disconnects
        Q-->>A: ctx.Err()
        A->>A: remove waiter, count client_cancelled
    end
```

### 3.3 Upstream failure and circuit opening

```mermaid
sequenceDiagram
    autonumber
    participant C as Client
    participant B as Circuit breaker
    participant A as Admission controller
    participant P as Reverse proxy
    participant U as Upstream
    C->>B: Allow?
    B-->>C: yes (closed)
    C->>A: Admit
    A->>P: forward
    P->>U: request
    U--xP: timeout / 5xx / connection refused
    P-->>C: 504 / 502
    P->>A: Release(outcome=failure)
    A->>A: controller decreases limit (reason=error_rate)
    P->>B: Record(failure)
    B->>B: failure ratio > threshold over window → OPEN
    Note over B: Subsequent requests: 503 circuit_open (fast fail)<br/>After cool-down: HALF-OPEN, admit N probes
```

## 4. Concurrency scopes and shared budgets

Admission is hierarchical, so that endpoints with very different costs do not
share a single undifferentiated limit:

```mermaid
flowchart TB
    UPB["Upstream budget<br/>(adaptive limit L_u)"]
    SB1["Shared budget: 'writes'<br/>weight 3"]
    SB2["Shared budget: 'reads'<br/>weight 1"]
    C1["Class POST /orders<br/>limit L_c1"]
    C2["Class POST /payments<br/>limit L_c2"]
    C3["Class GET /catalog/*<br/>limit L_c3"]
    C4["Class default"]
    C1 --> SB1
    C2 --> SB1
    C3 --> SB2
    C4 --> SB2
    SB1 --> UPB
    SB2 --> UPB
```

A request must acquire a slot at every level on its path (class → budget →
upstream). Slots are acquired in that fixed order and released in reverse, which
rules out lock-ordering deadlocks. Phase 2 implements only the upstream level and an optional
per-class fixed limit. Phase 4 implements the full hierarchy (route → workload → shared budgets →
upstream) with weighted costs; see [12 — Traffic management](12-traffic-management.md).

**Cost weighting:** a class MAY have a `weight > 1`, so one request uses
`weight` units of the parent budget. Phase 3 may estimate per-class costs from
observed latency. Until then, weights are configured.

## 5. Adaptive concurrency (summary)

See ADR-0008 for the full rationale.

- **Fixed** — limit is configured; baseline and fallback floor.
- **AIMD** — on a "good" sample window (p-latency ≤ SLO, error ratio ≤ threshold)
  increase limit by `+a`; on a "bad" window multiply by `β` (e.g. 0.9). Clamped to
  `[min_limit, max_limit]`.
- **Gradient** — compares short-window latency with a long-window "no-load"
  latency estimate. `gradient = clamp(rtt_noload / rtt_actual, 0.5, 1.0)`;
  `new_limit = limit × gradient + queue_allowance`. Smoothed.
- **Capacity estimator** — publishes `estimated_concurrency ≈ throughput ×
  min_latency` (Little's law) and the observed latency/throughput "knee", with
  a confidence indicator and sample count. The value is advisory: it informs
  operators and seeds limits, and it never overrides configured bounds.

Every limit change produces a `LimitChanged` event:

```json
{"ts":"…","scope":"upstream:app1","algorithm":"aimd","old":48,"new":43,
 "signal":{"p90_ms":612,"slo_ms":500,"error_ratio":0.01,"samples":250},
 "reason":"latency_slo_exceeded"}
```

## 6. Reverse proxy behaviour

- Based on Go's `net/http/httputil.ReverseProxy` with a dedicated, tuned
  `http.Transport` per upstream (bounded idle connections and
  `MaxConnsPerHost` aligned with `max_limit`).
- Streams request and response bodies. Does not buffer beyond configured limits.
- Propagates client cancellation to the upstream through the request context.
- Sets `X-Forwarded-For/Proto/Host` from the **trusted** view of the connection;
  incoming values are kept only if the immediate peer is in `trusted_proxies`.
- Passes `traceparent`/`tracestate` through unchanged.
- Response headers added by FlowShield: `X-FlowShield-Reject-Reason` (on rejects only).
  Debug headers are disabled by default.
- **Retries:** off by default. If enabled for a class, a retry happens only when the
  method is safe (`GET`, `HEAD`, `OPTIONS`), the error happened before any
  request bytes were written upstream (for example, connection refused), the retry
  budget (≤ 10 % of requests) allows it, and the deadline still has room (threat T-10).

## 7. Gateway state and memory

| State | Storage | Bound |
|---|---|---|
| Config snapshot | `atomic.Pointer[Snapshot]` | 1 current + 1 last-known-good |
| Concurrency counters | atomics / per-scope mutex | number of configured scopes |
| Queues | per-class ring/linked list of waiters | `max_queue_length` per class |
| Rate-limit buckets | sharded map with LRU eviction | `max_tracked_keys` |
| Latency samples | fixed-size windows / histograms | constant per scope |
| Circuit breaker windows | fixed-size rolling buckets | constant per upstream |
| Decision event ring | ring buffer for `/status` | constant (e.g. 1024 events) |

## 8. Gateway configuration sources (precedence)

1. Built-in secure defaults.
2. Configuration file (`FLOWSHIELD_CONFIG_FILE`, YAML), if present.
3. Environment variables (`FLOWSHIELD_*`) for standalone essentials.
4. Control-plane snapshot (Phase 5), if `FLOWSHIELD_CONTROL_PLANE_URL` is set.

A later source replaces earlier values only after the merged result passes
validation. If startup validation fails, the gateway **refuses to start**. It does not
start unprotected.
