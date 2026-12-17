# Phase 3 — Implementation Plan

- Phase: 3 — Adaptive concurrency and capacity discovery
- Date: 2026-12-16
- Status: see [completion report](phase-3-completion.md)

## Inputs reviewed

- Phase 2 report and results:
  - Fixed 16 is oracle-tuned (it equals the known worker count).
  - In this environment, any limit from about 16 to about 150 meets the 500 ms SLO.
  - The rate limit failed on mixed-cost endpoints.
- ADR-0008 (algorithm candidates), 07-core-interfaces §3–4 (concurrency controller, capacity estimator contracts),
  06-failure-scenarios (F-11 controller fault, conservative behaviour).

## Design

- `admission.Limiter` gains an atomic, adjustable limit (admission stays wait-free).
- New package `internal/control`:
  - windows, shared guards, algorithms (fixed, AIMD, gradient), estimator, event ring,
    observe/protect modes, staleness and idle reset;
  - clock injected, no I/O.
- One controller per upstream and per route that has a scope. Samples are fed from `finish`,
  with RTT measured from dispatch to response headers. Rejections are demand evidence.
- Configuration: `limits.concurrency`, `upstreams[].concurrency` and `routes[].concurrency`.
  Partial blocks are completed with defaults; environment variables cover the default controller.
- Telemetry: Prometheus gauges and counters, `/controllers`, INFO logs per limit change.

## Validation

- Deterministic discrete-event simulation (FIFO workers, open arrivals) for convergence,
  capacity drop and recovery, per-request slowdown, low traffic, too few samples, errors,
  timeouts, observe mode and bounds.
- A property test with random streams and a concurrency test (race).
- Gateway integration tests.
- k6 comparison of 7 configurations × 4 scenarios, including the new `capacity-shift`,
  with controller time series captured from Prometheus, and adaptive repeats ×3.
