# 11 — Adaptive Concurrency and Capacity Discovery: Phase 3

Status: **Implemented (Phase 3)** · Code: `gateway/internal/control/` · Last reviewed: 2026-12-16

FlowShield limits how many requests may be **in flight** to an upstream (or a route) at
once, and adapts that limit from what it observes. Concurrency, rather than request rate, is
the controlled quantity, because Little's law (`L = λ·W`) makes a concurrency limit react to
service-time changes automatically, whereas a rate limit does not (ADR-0008). The Phase 2
benchmark showed the practical consequence: a 300 req/s rate limit protected the slow endpoint,
but rejected 40 % of serviceable traffic on a cheap one.

## 1. Structure

```mermaid
flowchart LR
    subgraph REQ[Request path — no blocking]
        A[Admission: TryAcquire on route + upstream limiters] -->|full| R[503 concurrency_limit]
        A -->|admitted| P[Proxy]
        P --> F[finish: outcome + upstream RTT]
    end
    R -. OnReject: demand evidence .-> C
    F -. Record sample .-> C
    subgraph CTL[Controller per scope — short mutex]
        C[Window aggregator] --> G{Shared guards}
        G -->|failures / latency target| D[Multiplicative decrease + cooldown]
        G -->|too few samples| H[Hold]
        G -->|healthy| ALG[Algorithm: fixed / AIMD / gradient]
        ALG --> AP[Apply: clamp to min..max, round, record event]
        D --> AP
        C --> EST[Capacity estimator: 5 min horizon]
    end
    AP -->|protect mode| L[Limiter.SetLimit]
    AP -->|observe mode| O[Recommendation only; limiter = max_limit]
    T[Ticker 250 ms] -.-> C
```

- **One controller per admission scope**: every upstream, plus every route with its own
  `concurrency` block or `max_concurrency`. Per-route scopes let endpoints with very different
  costs have their own limits.
- **Interface** (`control.Algorithm`): three implementations (fixed, AIMD, gradient), which
  justifies an interface (AGENTS.md §14). Controllers are deterministic state machines: they
  take samples and an injected clock, and perform no I/O.
- **Hot path cost**: admission reads one atomic limit per scope. Recording a sample takes a short
  mutex per scope. Window evaluation (sorting at most 4 096 latencies) runs at most once per
  `min_duration` and never blocks I/O.

## 2. Signals

| Signal | Source | Used for |
|---|---|---|
| Upstream RTT | Dispatch → upstream response headers (`instrumentedTransport`) | Latency signals. **Excludes** gateway processing and any gateway queueing (no queue exists yet; Phase 4 queue wait will also be excluded by construction) |
| Success | Upstream status < 500 | Latency percentiles, goodput |
| Upstream error | Upstream 5xx, connect, TLS or protocol failure | Error ratio |
| Timeout | Gateway's response-header or request deadline expired | Error ratio (timeouts named separately in the reason) |
| Ignored | Client cancelled, malformed client body | Counted, but not a congestion signal |
| Rejection | This scope's limit refused a request | **Demand evidence only**; never a failure |
| In-flight at admission | Limiter counter | Utilisation evidence |

Gateway-generated rejections never enter the error ratio (tested:
`TestRejectionsAreNotUpstreamFailures`).

## 3. Windows and shared guards

A window closes when it has `min_samples` (default 20) **and** has lasted `min_duration`
(250 ms), or when `max_duration` (5 s) expires. On close, the shared guards apply to all
adaptive algorithms, in this order:

1. **Upstream failures:** if `(errors + timeouts) / samples > max_error_ratio` (5 %) and there are
   at least `min(5, min_samples)` failures, the limit decreases multiplicatively
   (`error_rate_exceeded`, or `timeouts_observed` if timeouts dominate).
2. **Insufficient evidence:** with fewer than `min_samples` samples, **hold** (`hold_insufficient_samples`).
3. **Absolute latency guard:** if the window's `latency_percentile` (p90) exceeds `latency_target`,
   the limit decreases multiplicatively (`latency_target_exceeded`).
4. **Cooldown:** after a multiplicative decrease, neither further multiplicative decreases nor
   any increase happen for `cooldown` (1 s). The backlog created before the decrease must drain
   first, otherwise the controller reacts to the same congestion several times.

Only then does the algorithm-specific step run.

## 4. Algorithms

### 4.1 Fixed

The limit equals `max_limit`. Windows are still evaluated, so the capacity estimate and
telemetry work (advisory).

### 4.2 AIMD

Additive Increase, Multiplicative Decrease, the classic TCP congestion-avoidance rule:

- Healthy window **and** the limit was actually used, meaning in-flight reached
  `utilization_threshold × limit` (0.8) or the scope rejected requests, for
  `increase_after_windows` consecutive windows → `limit += increase` (1), reason `headroom_increase`.
- Healthy but not used → `hold_insufficient_demand`. This is how the controller **avoids raising limits
  without evidence**.
- Congestion (shared guards) → `limit × decrease_factor` (0.9), with cooldown.

AIMD converges to the concurrency at which the latency percentile reaches `latency_target`. With
the demo backend (16 workers, 50 ms) and a 250 ms target, that is about 75–80 in-flight: up to ~4×
the service time is spent queueing in the backend. AIMD protects an **absolute** latency objective
and must be told it.

### 4.3 Gradient

Based on the *Gradient2* limiter of Netflix's `concurrency-limits` library, which descends from
TCP Vegas. It compares the current latency with a no-load baseline:

```
short    = median upstream RTT of the window
gradient = clamp(tolerance × baseline / short, min_gradient, 1)
target   = limit × gradient + √limit            (√limit = queue allowance)
new      = limit × (1 − smoothing) + target × smoothing
new      = clamp(new, limit × min_gradient, limit × (1 + max_increase_ratio))
```

**Rationale.** Without queueing, latency equals the service time and `gradient = 1`, so the limit
grows by about `smoothing × √limit` per window. Once in-flight exceeds what the upstream serves in
parallel, requests queue inside the upstream, `short` rises above `baseline`, and the gradient
falls below 1. Equilibrium is where `limit × (1 − gradient) = √limit`, i.e. where latency is about
`tolerance / (1 − 1/√limit)` × baseline: a small, bounded amount of upstream queueing. With
`tolerance = 1.5` this is about 1.5–1.7× the no-load latency, independent of the absolute latency
target. In simulation (16 workers, 50 ms) the limit settles at 28–29 with a latency of about 80 ms.

**Baseline (no-load latency) estimation.** This is the delicate part of every latency-gradient
controller:

- It follows decreases quickly (`baseline_down_alpha = 0.5`): the no-load latency is a minimum-like statistic.
- It drifts up slowly (`baseline_up_alpha = 0.02`) **only while `short ≤ tolerance × baseline`**.
  Queueing, which is exactly what we want to detect, therefore never inflates the baseline. Without
  this rule the simulation showed the baseline creeping up with queueing, and the limit drifting to
  74–84 instead of about 28.
- **Load-independent latency shifts** (the backend became slower per request): shrinking the limit
  cannot lower such latency, and a naive gradient controller would shrink towards `min_limit` and
  starve the upstream. During a run of decreases, if in-flight has fallen ≥ 20 % since the run began
  while latency has stayed ≥ 97 % of its value at the start, latency is classified as not
  load-induced and the baseline is reset to the current latency (`baseline_reset_load_independent`).
  This was found and fixed during Phase 3 validation: the first, per-window version of the rule never
  fired for smoothed decreases, and goodput fell to 78 req/s against 128 available.

**Other rules:**
- **Hysteresis:** the controller keeps a fractional limit, and the enforced limit changes only when
  the rounded value changes.
- **No growth when app-limited:** if in-flight < limit/2 and nothing was rejected, the controller
  holds (`hold_insufficient_demand`).
- **Recovery:** when latency returns to the baseline, `gradient = 1` and the limit grows again,
  by at most 10 % per window.
- **Failures and the absolute guard:** these still apply, with the gradient's own `decrease_factor` (0.9).

### 4.4 Choosing

| | AIMD | Gradient |
|---|---|---|
| Needs | an absolute `latency_target` that fits the application | only `tolerance` (relative) |
| Converges to | the latency target (more queueing, more in-flight) | ≈ 1.5× no-load latency (little queueing) |
| Slowdown of the upstream (per request) | no reaction until the target is breached | detected; re-baselines |
| Explainability | very high (one rule per direction) | high (gradient, baseline and short latency in every event) |
| Failure mode | target set too high → queueing allowed up to the target | baseline estimation errors (§8) |

The default is **gradient** (ADR-0014), with the absolute `latency_target` as a backstop.

## 5. Passive capacity estimation

The estimator keeps a 5-minute horizon of window summaries (at most 256, so memory is bounded) and
publishes:

| Field | Meaning |
|---|---|
| `safe_concurrency` | Highest in-flight seen in a **healthy** window: concurrency the upstream demonstrably handled |
| `peak_goodput_rps` | Highest goodput (successes within `latency_target`) per second in a healthy window |
| `baseline_latency` | Gradient baseline, or the lowest healthy window median for other algorithms |
| `little_concurrency` | `peak_goodput × baseline`: in-flight needed for that goodput without queueing (Little's law) |
| `kind` | `none` (no evidence) · `lower_bound` (no congestion seen: the upstream handled **at least** this) · `estimate` (congestion observed within the horizon) |
| `confidence` | `none` (too few samples) · `low` (fewer than 5 healthy windows, or stale) · `medium` (lower bound) · `high` (healthy and congested windows, fresh) |
| `last_sample_age`, `stale` | Telemetry freshness |

The estimate describes **observed** traffic. Passive observation cannot reveal capacity that was
never exercised. Without congestion the result is explicitly a lower bound. It is advisory and never
overrides configured bounds. FlowShield never generates probe traffic against an upstream.

## 6. Operating modes

| Mode | Enforced limit | Controller limit |
|---|---|---|
| `protect` | Controller limit, clamped to `[min_limit, max_limit]` | adapts |
| `observe` | `max_limit` (operator safety limit) | adapts and is published as `flowshield_concurrency_recommended`, with events and reasons |

In observe mode the samples come from traffic that the recommendation did not limit. The
recommendation therefore answers "what would the controller enforce for this traffic?". It
cannot discover capacity beyond the traffic actually offered.

## 7. Failure and stability behaviour

| Situation | Behaviour |
|---|---|
| Controller initialisation | Starts at `initial_limit` (8 by default), state `warming_up`; never stale before the first sample |
| Insufficient telemetry | Window with fewer than `min_samples` → hold, state `insufficient_data`, confidence none/low |
| Low traffic | No utilisation evidence → no increase (`hold_insufficient_demand`); estimate is a lower bound |
| Stale metrics | No samples for `stale_after` (30 s) → state `stale`, limit held. After `idle_reset_after` (5 min) → back to `initial_limit` once (`idle_reset`), so a burst after long idleness meets a conservative limit |
| Sudden latency increase | Absolute guard → ×0.9 per window with cooldown; gradient decreases continuously |
| Upstream errors or timeouts | ×0.9 per window with cooldown; rejections excluded |
| Backend recovery | Increases resume after cooldown; limited per window (AIMD +1, gradient ≤ +10 %) |
| Sustained overload | Limit binding; rejections are demand evidence; equilibrium as in §4 |
| Changing request costs | Per-route scopes. Within one scope, the latency median tracks the mix (limitation §8) |
| Configuration change | `Reconfigure` keeps the learned limit clamped to new bounds; algorithm state resets on algorithm change (hot reload arrives in Phase 5) |
| Controller fault | Limits are always clamped to `[min_limit, max_limit]`; property test with 400 000 random events per algorithm |
| Gateway restart | State is not persisted (ADR-0006): learning restarts from `initial_limit` |

## 8. Limitations

- **Latency is a proxy.** Latency can rise for reasons unrelated to load (a slow dependency, GC,
  a noisy neighbour). The gradient's load-independence test and the error/latency guards mitigate
  this but cannot tell every cause apart.
- **Baseline drift.** A slow, gradual per-request slowdown smaller than `tolerance` is absorbed
  into the baseline. One that never triggers the reset rule is treated as queueing and causes
  under-admission until it is re-baselined.
- **Mixed costs inside one scope.** A change in the request mix (more expensive requests) looks
  like congestion. Use per-route scopes for endpoints with very different costs. Automatic
  per-class cost estimation is not implemented.
- **Per gateway instance.** Every replica learns independently, and the sum of limits converges
  only through the shared latency signal (ADR-0011, Phase 8).
- **Queueing is opt-in (Phase 4).** Without `admission: queue`, short bursts above the limit are
  rejected. Queue time is excluded from RTT by construction (12-traffic-management §4).
- **Evidence requires traffic.** Capacity above observed demand is unknown; the estimate's `kind`
  and `confidence` say so.
- **Parameters** are tuned on the demo backend (service time 50 ms). Very fast (sub-millisecond) or very
  slow (multi-second) upstreams may need different windows, tolerances or targets.
- **Adversarial influence.** Clients that deliberately send expensive or slow requests can drive a
  shared scope's limit down for everyone (threat T-17). Per-route scopes, `min_limit` and rate limits
  mitigate this; per-client limits come in Phase 4.
- **Settling point after a slowdown (measured).** In two of the three repeated `capacity-shift`
  runs, after the ×2.5 slowdown ended, the gradient limit settled at 58–72 instead of about 36.
  Goodput stayed at capacity, but upstream queueing rose until the absolute `latency_target`
  guard (not the gradient) bounded it. The baseline re-learns downwards only while short-window
  latency is low, and that takes longer than the benchmark phase.
- **Observe-mode recommendations are directional.** In observe mode the controller sees the
  *unprotected* system. Under overload it recommends `min_limit` (2) because latency is far above
  baseline. That tells you to reduce the limit; it does not predict the best limit under enforcement.
- **Outages drive the limit to `min_limit`.** Failures decrease the limit each window. After the
  upstream returns, the limit grows again from `min_limit`. In the benchmark recovery took
  ≤ 10 s, but it scales with how far the limit must grow.
- **State persists across load changes.** A limit learnt under one workload is the starting point
  for the next, until `idle_reset_after` (5 min) expires. In back-to-back benchmark runs this
  caused a 5–10 s dip at the start of a run.

## 9. Configuration

```yaml
limits:
  max_concurrency: 256          # safety bound (max_limit) for every scope unless overridden
  concurrency:                  # default controller for upstreams without their own block
    algorithm: gradient         # fixed | aimd | gradient
    mode: protect               # protect | observe
    initial_limit: 8
    min_limit: 2
    latency_target: 250ms       # absolute guard on the window p90 (set below your SLO)
    latency_percentile: 0.9
    max_error_ratio: 0.05
    min_samples: 20
    min_duration: 250ms
    max_duration: 5s
    cooldown: 1s
    stale_after: 30s
    idle_reset_after: 5m
    aimd: {increase: 1, decrease_factor: 0.9, utilization_threshold: 0.8, increase_after_windows: 1}
    gradient: {tolerance: 1.5, smoothing: 0.2, min_gradient: 0.5, max_increase_ratio: 0.1,
               baseline_up_alpha: 0.02, baseline_down_alpha: 0.5, decrease_factor: 0.9}
upstreams:
  - name: default
    url: http://backend:8000
    concurrency: {algorithm: aimd, latency_target: 400ms}   # per-upstream override (partial blocks are completed)
routes:
  - name: payments
    path_prefix: /api/payments
    concurrency: {max_limit: 32}                             # own adaptive scope for an expensive endpoint
```

Environment: `FLOWSHIELD_CONCURRENCY_ALGORITHM`, `FLOWSHIELD_CONCURRENCY_MODE`,
`FLOWSHIELD_INITIAL_CONCURRENCY`, `FLOWSHIELD_MIN_CONCURRENCY`, `FLOWSHIELD_LATENCY_TARGET`,
`FLOWSHIELD_MAX_CONCURRENCY` (the safety bound; the limit itself for `fixed`).

## 10. Telemetry

| Metric | Meaning |
|---|---|
| `flowshield_concurrency_limit{scope,algorithm,mode}` | Enforced limit |
| `flowshield_concurrency_recommended{scope,algorithm,mode}` | Controller limit (the recommendation in observe mode) |
| `flowshield_concurrency_bound{scope,bound}` | `min` / `max` |
| `flowshield_controller_state{scope,state}` | `warming_up`, `steady`, `increasing`, `decreasing`, `cooldown`, `insufficient_data`, `stale`, `fixed` |
| `flowshield_limit_changes_total{scope,direction,reason}` | Every limit change, with its reason |
| `flowshield_controller_decisions_total{scope,reason}` | Every window decision, including holds |
| `flowshield_capacity_estimate{scope,kind,quantity}` | `safe_concurrency`, `little_concurrency`, `peak_goodput_rps` |
| `flowshield_capacity_confidence{scope}` | 0 none · 1 low · 2 medium · 3 high |
| `flowshield_controller_sample_age_seconds{scope}` | Telemetry freshness (−1 before the first sample) |
| `flowshield_controller_latency_seconds{scope,kind}` | Last window `p50`, `px`, and `baseline` |
| `flowshield_controller_oscillation_ratio{scope}` | Share of direction reversals in the last 20 changes |

`GET :8081/controllers` returns every controller's snapshot (configuration, state, limit, enforced
limit, in-flight, last adjustment with signal values, last window, estimate) and its last 128 limit
changes. `GET :8081/status` includes the snapshots. Each limit change is logged at INFO with its
reason and signal values.
