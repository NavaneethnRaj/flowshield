# 07 — Core Interface Contracts

Status: **Baseline (Phase 0)** · Last reviewed: 2026-12-16

These are **architectural contracts**, not code. The Go-style signatures are
illustrative and non-binding. The implementing phase decides the final shape and
records any deviation in its phase report. Following AGENTS.md §14, an interface
becomes a Go `interface` type only once two or more implementations exist, or a
test seam needs one. Until then, a concrete type that satisfies the contract is enough.

## Shared vocabulary

```go
// Illustrative only.
type Class struct {
    ID         string        // stable, from config (e.g. "post_orders")
    Idempotent bool          // derived from method unless overridden
    Priority   int           // higher = more important when shedding
    Weight     int           // units of parent budget consumed (>=1)
    Scopes     []ScopeID     // class → shared budget → upstream, acquisition order
}

type Outcome struct {
    Latency     time.Duration // monotonic, gateway-measured upstream time
    Status      int           // upstream status, 0 if none
    ErrKind     ErrKind       // none | timeout | connect | reset | cancelled
    BytesSent   bool          // were any request bytes written upstream
}

type Decision struct {
    Admitted   bool
    Reason     Reason        // closed enum, e.g. concurrency_limit, queue_full
    RetryAfter time.Duration // 0 = omit header
}
```

General rules for every hot-path component:

- **No I/O** (network, disk, database) inside a decision method.
- **Context-aware:** any method that can wait takes `context.Context` and returns
  promptly when it is cancelled.
- **Bounded:** memory per instance is O(configured entities), never O(requests) or
  O(distinct client inputs) without a cap.
- **Concurrency-safe** for many simultaneous goroutines and verified with `go test -race`.
- **Deterministic and testable:** time comes from an injectable clock.

---

## 1. Reverse proxy

| Aspect | Contract |
|---|---|
| Responsibility | Forward an admitted request to the upstream selected by configuration; stream bodies; propagate cancellation; map transport errors to `502`/`504`; produce an `Outcome`. |
| Inputs | Admitted `*http.Request` (sanitized), `Class`, upstream target from the config snapshot. |
| Outputs | Response streamed to the client; `Outcome` handed to the ticket release. |
| Failure behaviour | Dial error → `502 upstream_error`; response timeout → `504 upstream_timeout`; client cancel → upstream request cancelled, outcome `cancelled` (not counted as upstream failure). Never retries non-idempotent requests. |
| Concurrency | One `http.Transport` per upstream, shared safely; connection pool bounded by `MaxConnsPerHost`. |
| Security | Destination is never derived from the request; hop-by-hop headers removed; `X-Forwarded-*` rebuilt from trusted data. |
| Phase | 2 |

```go
func (p *Proxy) Forward(w http.ResponseWriter, r *http.Request, c Class) Outcome
```

## 2. Admission controller

| Aspect | Contract |
|---|---|
| Responsibility | Decide admit / queue / reject for a classified request by acquiring slots across its scopes, using the concurrency controller limits and the queue manager. Returns a ticket that must be released exactly once. |
| Inputs | `ctx`, `Class`. |
| Outputs | `(Ticket, Decision)`; `Ticket.Release(Outcome)` feeds samples to controllers and the circuit breaker. |
| Failure behaviour | Never blocks past `min(ctx deadline, class max wait)`. If a controller fails, it uses the frozen or fallback limit (F-11). A double `Release` is a no-op and is counted as a bug metric. |
| Concurrency | Lock-free fast path (atomic compare-and-swap on in-flight counters) where possible; fixed scope acquisition order; release in reverse order. |
| Phase | 2 (fixed), 3 (adaptive), 4 (budgets, priorities) |

```go
func (a *Admission) Admit(ctx context.Context, c Class) (Ticket, Decision)
type Ticket interface{ Release(Outcome) }
```

## 3. Concurrency controller

| Aspect | Contract |
|---|---|
| Responsibility | Own the current concurrency limit for one scope and update it from outcome samples according to an algorithm (fixed, AIMD, gradient). Record a reason for each significant change. |
| Inputs | `Sample{inflight, Outcome}` at release; algorithm parameters from config. |
| Outputs | `Limit() int`; `LimitChange{Old, New, Algorithm, Signal, Reason}` events. |
| Failure behaviour | Output is always clamped to `[min_limit, max_limit]`; NaN or invalid computations freeze the limit and emit `controller_fault`. |
| Concurrency | `Limit()` is read on every request (atomic load); `Update` may batch samples into windows under a short-held mutex. |
| Phase | 2 (fixed), 3 (AIMD, gradient) |

```go
type LimitAlgorithm interface { // justified: ≥3 implementations planned
    Update(s Sample, now time.Time) (newLimit int, reason Reason, changed bool)
}
```

## 4. Capacity estimator

| Aspect | Contract |
|---|---|
| Responsibility | Estimate the upstream's sustainable concurrency and throughput from observed behaviour (Little's law; latency/throughput knee) and publish the estimate with its basis and confidence. Advisory only. |
| Inputs | Outcome samples, in-flight counts, timestamps. |
| Outputs | `Estimate{Concurrency, ThroughputRPS, MinLatency, Samples, Confidence, Basis}`. |
| Failure behaviour | With insufficient samples, `Confidence=none` and no seed value is offered. Never overrides configured bounds. |
| Concurrency | Single writer (window aggregation); readers take copies. |
| Ethics/safety | Uses only production traffic as it occurs. It never generates synthetic probe load against customer upstreams. |
| Phase | 3 |

```go
func (e *Estimator) Observe(s Sample)
func (e *Estimator) Estimate() Estimate
```

## 5. Request classifier

| Aspect | Contract |
|---|---|
| Responsibility | Map a request (method, host, path) to a `Class` using configured rules (exact, prefix, pattern); assign idempotency from method unless overridden; default class for unmatched requests. |
| Inputs | Method, path, host (sanitized), the snapshot's compiled rule table. |
| Outputs | `Class` (always; the default class if nothing matches). |
| Failure behaviour | Pure function; no errors at request time. Rule compilation errors surface at configuration validation. |
| Concurrency | Read-only shared tables from the immutable snapshot. |
| Performance | Bounded cost: compiled matcher (for example, a radix tree), O(path length). Rule count limited by config validation. |
| Phase | 2 |

```go
func (t *ClassTable) Classify(r *http.Request) Class
```

## 6. Queue manager

| Aspect | Contract |
|---|---|
| Responsibility | Hold waiters for a scope when no slot is free; hand freed slots to waiters by policy (FIFO by default; priority-aware in Phase 4); enforce max length and max wait. |
| Inputs | `ctx`, `Class`, `maxWait`. |
| Outputs | Slot granted, or `ErrQueueFull` / `ErrQueueTimeout` / `ctx.Err()`. |
| Failure behaviour | Full queue → immediate rejection. On shutdown every waiter is released with rejection. A waiter whose context is cancelled is removed in O(1). |
| Concurrency | Slot hand-off must not lose wake-ups or grant a slot to an already-departed waiter (race-tested). |
| Bound | `max_queue_length` per scope; memory O(max_queue_length). |
| Phase | 4 (minimal FIFO MAY arrive in Phase 2 if needed for fixed limits) |

```go
func (q *Queue) Wait(ctx context.Context, c Class, maxWait time.Duration) error
```

## 7. Rate limiter

| Aspect | Contract |
|---|---|
| Responsibility | Token-bucket limiting per key (client IP derived from trusted headers, or a configured header) per class or application. |
| Inputs | Key, class, cost (default 1), now. |
| Outputs | `Allow → (ok bool, retryAfter time.Duration)`. |
| Failure behaviour | When the key table is full, LRU eviction applies. Evicted keys restart with a full bucket (documented trade-off), and `max_tracked_keys` limits memory. |
| Concurrency | Sharded maps, so that one hot lock does not serialise all requests. |
| Phase | 4 (global, non-keyed limit MAY arrive in Phase 2) |

```go
func (l *RateLimiter) Allow(key string, c Class, now time.Time) (bool, time.Duration)
```

## 8. Circuit breaker

| Aspect | Contract |
|---|---|
| Responsibility | Track the upstream failure ratio over a rolling window. Open past the threshold (with a minimum sample count); after cool-down, admit a limited number of half-open probes; close on success. |
| Inputs | `Allow(now)`; `Record(Outcome, now)`. |
| Outputs | Allow or reject (`circuit_open`, Retry-After = remaining cool-down); state change events. |
| Failure behaviour | Counts only upstream failures (5xx except configured exclusions, timeouts, connect errors), never client cancellations or 4xx. |
| Concurrency | State transitions are atomic; half-open probe count is bounded exactly. |
| Phase | 4 |

## 9. Configuration provider

| Aspect | Contract |
|---|---|
| Responsibility | Assemble configuration from defaults, file, environment and control plane; validate; compile into an immutable `Snapshot`; swap it atomically; keep the last-known-good. |
| Inputs | Sources listed in [03 §8](03-data-plane.md#8-gateway-configuration-sources-precedence). |
| Outputs | `Current() *Snapshot` (atomic load); change notifications to components that keep state (limit carry-over). |
| Failure behaviour | Invalid at startup → refuse to start. Invalid at runtime → reject and keep the current snapshot. Source unreachable → keep the current snapshot. |
| Concurrency | `Current()` is wait-free; there is one writer (the reload goroutine). |
| Security | Secrets (control-plane token) come only from environment or a mounted file, and are never logged or exposed on `/status`. |
| Phase | 2 (env/file), 5 (control plane pull) |

```go
func (p *Provider) Current() *Snapshot
```

## 10. Telemetry collector

| Aspect | Contract |
|---|---|
| Responsibility | Record metrics, decision events and logs from the request path without blocking; expose them on the admin listener. |
| Inputs | Outcome records, decisions, limit changes, config events. |
| Outputs | `/metrics` (Prometheus), `/status` (recent decision events and current limits), JSON logs. |
| Failure behaviour | Full buffers → drop and count. Never panics the request path. |
| Concurrency | Atomic counters and histograms; a ring buffer with a short critical section; a bounded async log channel. |
| Phase | 2 (metrics/logs), 3 (decision events), 6 (dashboards, optional OTel) |

---

## Interaction summary

```mermaid
classDiagram
    class ConfigurationProvider {
        +Current() Snapshot
    }
    class RequestClassifier {
        +Classify(req) Class
    }
    class CircuitBreaker {
        +Allow(now) bool
        +Record(outcome)
    }
    class RateLimiter {
        +Allow(key, class, now) bool, retryAfter
    }
    class AdmissionController {
        +Admit(ctx, class) Ticket, Decision
    }
    class ConcurrencyController {
        +Limit() int
        +Update(sample)
    }
    class CapacityEstimator {
        +Observe(sample)
        +Estimate() Estimate
    }
    class QueueManager {
        +Wait(ctx, class, maxWait) error
    }
    class ReverseProxy {
        +Forward(w, req, class) Outcome
    }
    class TelemetryCollector {
        +Record(event)
    }
    AdmissionController --> ConcurrencyController
    AdmissionController --> QueueManager
    ConcurrencyController ..> CapacityEstimator : samples
    ReverseProxy ..> AdmissionController : Ticket.Release(outcome)
    ReverseProxy ..> CircuitBreaker : Record(outcome)
    AdmissionController ..> TelemetryCollector
    ConfigurationProvider ..> RequestClassifier : compiled rules
    ConfigurationProvider ..> AdmissionController : limits
```
