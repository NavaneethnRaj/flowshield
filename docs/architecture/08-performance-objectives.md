# 08 — Performance Objectives and Measurement Methodology

Status: **Baseline (Phase 0)** · Last reviewed: 2026-12-16

> **All numeric values in this document are PROPOSED development targets.
> None has been measured or verified.** Verified results will be published only
> under [`docs/benchmarks/`](../benchmarks/README.md), with raw outputs, the environment
> description and the commit hash. A target changes status to *verified* only by
> linking such a report.

## 1. Reference environment

| Item | Proposed reference |
|---|---|
| Host | Single Linux Docker host; gateway container limited to **2 vCPU, 512 MiB** |
| Load generator | k6 in a separate container, own CPU allocation (≥ 2 vCPU) so it is never the bottleneck |
| Upstream | `demo-backend` (FastAPI, single process, ADR-0012) with `C` = 16 worker slots × 50 ms (`/api/slow`) = **320 req/s nominal**, limited to 2 CPU / 512 MiB. Service time is fixed per endpoint (no random distribution yet) |
| Payloads | Request ≤ 1 KiB, response 1 KiB unless the scenario states otherwise |
| Network | Docker bridge networks on the same host |

Results from different environments are not compared directly. Each report
records its environment. Phase 1 settings and metric definitions are in
[09 — Simulation environment](09-simulation-environment.md#3-benchmark-settings).

## 2. Proposed targets

| ID | Objective | Proposed target | Measurement | Status |
|---|---|---|---|---|
| PO-1 | **Gateway processing overhead** | Added latency at p50 ≤ 1 ms, p99 ≤ 5 ms, at 2,000 RPS below upstream capacity | Same scenario run direct-to-backend vs through gateway (fixed limit, not binding); difference of percentiles | Partly verified at 500 RPS (+0.17 / +1.54 ms), [Phase 2 report](../phases/phase-2-completion.md#62-gateway-overhead) |
| PO-2 | **Goodput under overload** | At 3× offered load over measured capacity: goodput ≥ 85 % of the peak goodput measured at capacity; and ≥ 2× unprotected goodput | Step-load scenario; goodput = successful responses within SLO / s | Partly verified at 2× (not 3×): gradient 309/s of 320/s capacity (97 %), unprotected 3/s, [Phase 3 report](../phases/phase-3-completion.md#6-measured-performance) |
| PO-3 | **Memory consumption** | Idle RSS ≤ 64 MiB; ≤ 256 MiB at 10,000 open client connections under overload; < 5 % RSS growth over a 1 h soak after warm-up | `container_memory_working_set` / `process_resident_memory_bytes` | Proposed |
| PO-4 | **CPU utilisation** | ≤ 1 vCPU per 5,000 RPS proxied (1 KiB responses, keep-alive) | `process_cpu_seconds_total` rate ÷ RPS | **Not met** (≈ 1 core per 1,850 RPS, `docker stats`), Phase 2 report |
| PO-5 | **Queue waiting time** | 100 % of queued requests leave the queue (admitted or rejected) within `max_wait + 10 ms`; p99 admitted wait ≤ `max_wait` | `flowshield_queue_wait_seconds` + client timings | Partly verified (client side, n = 1 per run): queue rejections p99 251.5–252.9 ms (max_wait 250 ms) in 5 of 6 queued runs; one run 326.9 ms (miss), [Phase 4 report](../phases/phase-4-completion.md#6-measured-performance) |
| PO-6 | **Controller convergence** | After a step change in backend capacity (½× or 2×), the adaptive limit settles within ±20 % of the post-change best limit within 30 s; steady-state oscillation amplitude ≤ 25 % | `flowshield_concurrency_limit` time series vs the demo backend's known capacity | Partly verified: goodput within 6 % of capacity in the first 10 s after each step (×0.25 and ×0.4 steps, not ½×/2×). No best-limit sweep yet. Gradient settling point varies (36–72), [Phase 3 report](../phases/phase-3-completion.md#6-measured-performance) |
| PO-7 | **Recovery time** | After an upstream outage ends, goodput returns to ≥ 90 % of the pre-incident level within 30 s (circuit cool-down included) | Fault-injection scenario timeline | Verified once (n = 1): ≥ 90 % within 10 s after a 30 s outage (AIMD and gradient), [Phase 3 report](../phases/phase-3-completion.md#6-measured-performance) |
| PO-8 | **Tail latency** | Under 3× overload: p99 latency of *admitted* requests ≤ `latency_slo` (default 500 ms) + 10 %; p99 latency of *rejections* ≤ 5 ms | Separate histograms by outcome | Partly verified at 2× for gradient: admitted p99 132 ms, rejections p99 0.5 ms. AIMD rejections p99 6.6 ms (miss), [Phase 3 report](../phases/phase-3-completion.md#6-measured-performance) |
| PO-9 | **Rejection correctness** | 0 requests silently dropped: offered = success + slo_violation + upstream_error + rejected (± in-flight at end of run) | Reconcile k6 counts with gateway counters | Proposed |

"Best limit" for PO-6 is determined empirically per scenario: a sweep of fixed
limits in which the limit with the highest goodput is taken as the reference. The
demo backend's configured capacity is reported alongside it.

## 3. Methodology

1. **Open-model load.** Use k6 `constant-arrival-rate` / `ramping-arrival-rate`
   executors, so that arrival rate does not drop when the system slows down.
   This avoids coordinated omission, which makes closed-model tests understate overload latency.
2. **Baselines in every comparison:**
   (a) direct to backend, (b) gateway passthrough with limits non-binding,
   (c) fixed limit, (d) AIMD, (e) gradient.
3. **Warm-up** of 30 s, excluded from results but recorded.
4. **Repetitions:** at least 3 runs per configuration. Report the median and min/max.
   Note when run-to-run spread exceeds 10 %.
5. **Report all outcomes.** Every run reports: offered RPS, goodput, throughput,
   rejection rate by reason, upstream error rate, SLO-violating successes, and
   latency percentiles (p50/p90/p99/p99.9) **separately for successes,
   rejections and errors**, as well as combined. Nothing is excluded without a
   label (AGENTS.md §15).
6. **Client-side and gateway-side views** are both captured and reconciled (PO-9).
7. **Resource sampling** at a 1 s interval for gateway CPU and memory (`docker stats` or
   cAdvisor-equivalent Prometheus metrics).
8. **Recorded metadata:** commit SHA, image digests, gateway config, backend
   config, k6 script version, host CPU model/cores/RAM, kernel, Docker version.
9. **Raw data retained** under `docs/benchmarks/results/<UTC timestamp>-<label>/<scenario>/`:
   k6 summary JSON, per-bucket timeline CSV, per-endpoint CSV, `docker stats` samples
   (committed), and per-request k6 CSV (`k6.csv.gz`, kept locally and git-ignored
   because of its size; regenerate it with the same commit and settings).
10. **No benchmarking against third-party or customer systems** without written
    authorisation.

## 4. Planned scenarios (implemented in Phases 1 and 7)

| Scenario | Purpose | Objectives |
|---|---|---|
| `overhead` | Constant load well below capacity | PO-1, PO-4 |
| `step-overload` | 0.5× → 1× → 3× → 1× capacity steps | PO-2, PO-5, PO-8, PO-9 |
| `capacity-shift` | Backend capacity halves, then doubles, mid-run | PO-6 |
| `outage-recovery` | Backend returns errors / refuses connections for 60 s | PO-7 |
| `mixed-cost` | Cheap reads and expensive writes in one stream | Endpoint-aware limits, PO-2 |
| `soak` | 1 h at 1× capacity | PO-3 |
| `connections` | 10k idle/slow keep-alive clients | PO-3, connection limits |
