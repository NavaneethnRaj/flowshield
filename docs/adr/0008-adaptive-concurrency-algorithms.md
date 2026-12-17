# ADR-0008: Adaptive concurrency algorithm selection

- Status: Accepted. Default algorithm and parameters decided by [ADR-0014](0014-adaptive-concurrency-defaults.md) (gradient)
- Date: 2026-12-16
- Phase: 0

## Context

Static limits are wrong most of the time. They are too high while the backend is
degraded and too low when it is healthy or has scaled out. The core innovation
FlowShield investigates is estimating a safe concurrency limit from observed
behaviour alone. Algorithms must be deterministic, explainable, cheap per
request and testable with simulated time. AGENTS.md §8 excludes ML from the
request path.

Concurrency, rather than request rate, is the controlled quantity. Little's law
(`L = λ·W`) ties them together, and concurrency limits respond to service-time
changes automatically, whereas a fixed rate limit does not.

## Decision

Provide three algorithms behind one small `LimitAlgorithm` contract
([07 §3](../architecture/07-core-interfaces.md#3-concurrency-controller)):

1. **Fixed** — configured limit. Baseline, fallback and comparison reference.
2. **AIMD** (default adaptive algorithm in the first release) — evaluated per
   sample window (e.g. every N samples or T ms, whichever first). If the window's
   latency percentile (default p90) ≤ `latency_slo` and the error ratio ≤ threshold, and
   in-flight was close to the limit (the limit was actually binding), then
   `limit += a`. Otherwise, on SLO or error breach, `limit = max(min, ⌊limit·β⌋)`
   with β default 0.9. Clamped to `[min_limit, max_limit]`.
   It is simple and stable, and the SLO and error signals map directly to goodput.
3. **Gradient** (Vegas/Gradient2-style, opt-in) — maintains a long-window
   no-load latency estimate (`rtt_noload`) and a short-window latency
   (`rtt_actual`). `gradient = clamp(rtt_noload·tolerance / rtt_actual, 0.5, 1)`;
   `new = limit·gradient + queue_allowance(limit)`, smoothed by EWMA. It detects
   queueing before the SLO is breached, but it is more sensitive to noisy latency.

The **capacity estimator** is separate and advisory. It publishes
`throughput × min_latency` and the knee of the throughput/latency curve, together
with confidence and sample counts. It seeds initial limits only when explicitly
enabled.

Every change emits `LimitChanged{old,new,algorithm,signal,reason}` (closed reason
enum: `latency_slo_exceeded`, `error_rate_exceeded`, `headroom_increase`,
`gradient_decrease`, `gradient_increase`, `recovery_probe`, `controller_fault`,
`config_bounds`).

Selection in the first release: per scope through configuration. The default
policy uses AIMD with conservative parameters. Phase 3 benchmarks (PO-2, PO-6)
decide whether gradient becomes the default.

## Alternatives considered

| Option | Pros | Cons | Why not chosen |
|---|---|---|---|
| Static rate limiting only | Trivial | Ignores service-time variation; cannot discover capacity | Kept as a separate protection (rate limiter), not the primary control |
| PID controller on latency | Classical control theory | Three gains to tune per workload; integral wind-up; less explainable | Tuning burden contradicts plug-and-play |
| TCP BBR-style bandwidth/RTT probing | Strong theory | Requires active probing phases that intentionally push load | Conflicts with "no synthetic load"; complex |
| Queue-length (CoDel-style) only | Good for bufferbloat | Controls waiting time, not upstream concurrency | Used as an idea inside queue management (max wait), not as limit controller |
| ML / RL models | Potentially adaptive to complex patterns | Non-deterministic, hard to explain, forbidden in request path | Excluded by AGENTS.md §8 |

## Consequences

- Algorithms must be implemented as pure state machines driven by samples and an
  injected clock, so that convergence tests run in simulated time.
- Mixed-cost endpoints need per-class scopes. A single upstream-wide AIMD loop
  would otherwise be dominated by the slowest endpoint.
- Latency-based signals can misfire when the upstream is slow for reasons
  unrelated to load (e.g. one slow dependency). This is mitigated by per-class
  scopes, min-sample requirements and `min_limit` floors, and remains a known limitation.
