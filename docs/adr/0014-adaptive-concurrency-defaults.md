# ADR-0014: Gradient is the default adaptive algorithm; controller design choices

- Status: Accepted
- Date: 2026-12-16
- Phase: 3
- Amends: ADR-0008 (which named AIMD as the provisional default, pending Phase 3 benchmarks)

## Context

ADR-0008 selected fixed, AIMD and gradient algorithms and left the default to Phase 3 evidence.
Phase 3 built both adaptive algorithms, a deterministic simulation and k6 comparisons
(direct, static rate limit, oracle-tuned fixed, untuned fixed, AIMD, gradient, observe mode).

## Decision

1. **Default algorithm: `gradient`** in `protect` mode, with `initial_limit` 8, `min_limit` 2,
   `max_limit` = `limits.max_concurrency` (256), and `latency_target` 1 s as an absolute backstop
   (the Compose development environment sets 250 ms, half the benchmark SLO).
   Reasons:
   - It needs no application-specific latency target to keep queueing low (relative signal).
   - It detects per-request slowdowns and re-baselines instead of starving the upstream.
   - In simulation it settles with little upstream queueing (limit 28–29, about 80 ms, for 16 × 50 ms
     workers), whereas AIMD settles at the latency target (75–80 in flight, about 250 ms).
   - Phase 3 k6 results ([report](../phases/phase-3-completion.md#6-measured-performance)): gradient
     and AIMD reach the same goodput (within 1 %) in every scenario, with gradient at a lower
     limit and lower latency. Overload: gradient success p50 97 ms, limit mean 30; AIMD 211 ms,
     limit mean 63. Rejection p99: 0.5 ms vs 6.6 ms. Gateway CPU: 17 % vs 32 % average.
2. **AIMD remains available** for operators who want a single, explicit latency objective.
3. **Shared guards** (failure ratio, absolute latency target, insufficient samples, cooldown) are
   applied identically before either algorithm, so conservative behaviour does not depend on the
   algorithm.
4. **Gateway rejections are demand evidence, never failure signals.**
5. **Asymmetric baseline** (fast down, slow up only within tolerance) plus a cumulative
   load-independence test, instead of Gradient2's plain long-window EWMA, which drifted with
   queueing in our simulation.
6. **No active probing.** Capacity is learned only from live traffic. Without congestion the
   estimate is reported as a lower bound.
7. **Breaking default change:** upstreams without explicit configuration previously used a
   fixed limit of `max_concurrency` (Phase 2). They now start adaptive at 8. To keep Phase 2
   behaviour, set `FLOWSHIELD_CONCURRENCY_ALGORITHM=fixed`.

## Alternatives considered

| Option | Why not chosen |
|---|---|
| AIMD default | Its behaviour depends on a `latency_target` that only the operator knows; a generic default (1 s) permits heavy queueing |
| Fixed default (Phase 2 behaviour) | Requires knowing capacity; the untuned default (256) did not protect the demo backend under overload (Phase 3 results) |
| Gradient2 verbatim (EWMA baseline) | Baseline crept up with queueing in simulation (limit 74–84 instead of ≈ 28) |
| Vegas min-RTT with periodic probing (reducing the limit to re-measure) | Deliberately rejects healthy traffic; adds complexity |
| PID controller | Gains need per-workload tuning; less explainable |

## Consequences

- New deployments see some early rejections while the limit grows from 8: about +10 % per window,
  with roughly four windows per second at high traffic.
- Operators must understand two different "targets": the relative tolerance (gradient) and the
  absolute backstop (`latency_target`). Both are documented and visible in every decision event.
