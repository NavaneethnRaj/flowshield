# Phase 3 — Completion Report

_Adaptive concurrency and capacity discovery. Completed 2026-12-16._

Plan: [`phase-3-plan.md`](phase-3-plan.md). Design: [`11-adaptive-concurrency.md`](../architecture/11-adaptive-concurrency.md).
Decision: [ADR-0014](../adr/0014-adaptive-concurrency-defaults.md) (amends ADR-0008).

## 1. Implemented functionality

- **Controller framework** (`gateway/internal/control`): one controller per concurrency scope
  (upstream, or a route that has its own limit). It works as follows:
  - **Windows:** 250 ms – 5 s, with at least 20 samples.
  - **Window statistics:** p50, p90, error ratio and goodput. Each window holds at most 4 096
    latencies.
  - **Shared guards:** applied before any algorithm. They cover the error ratio, an absolute
    latency target on p90, insufficient samples and cooldown.
  - **Limit changes:** each one is clamped to `[min_limit, max_limit]`, rounded, and applied to
    the atomic limiter without locks on the request path.
- **Algorithms:**
  - `fixed`.
  - `aimd`: additive increase only when the limit is actually used, multiplicative decrease.
  - `gradient` (default): a Gradient2/Vegas-style controller. It has an asymmetric baseline
    (falls fast, rises slowly and only within tolerance), a cumulative load-independence reset
    for real per-request slowdowns, an app-limited hold and a capped increase ratio (10 %).
- **Explainability:** every change emits `{old, new, algorithm, mode, reason, signal}`. Events are:
  - kept in a 128-entry ring;
  - logged as "concurrency limit changed";
  - counted in `flowshield_concurrency_limit_changes_total{reason}`;
  - served at `GET /controllers` on the admin listener.

  Reasons are a closed set: `increase`, `gradient`, `error_ratio_exceeded`,
  `latency_target_exceeded`, `insufficient_samples`, `cooldown`, `app_limited`, `stale`,
  `idle_reset`, `baseline_reset`, and so on.
- **Capacity estimator:** a passive estimator over a 256-window ring (5 minutes). It reports:
  - safe concurrency, peak goodput, baseline latency and the Little's-law concurrency;
  - the counts of healthy and congested windows;
  - confidence and freshness;
  - `kind = lower_bound` when no congestion has been seen, and `estimate` when it has.

  It does no active probing.
- **Conservative behaviour:**
  - With insufficient data the limit is held.
  - With stale telemetry (30 s) the limit is held, and the state shows it.
  - After 5 minutes without traffic the limit resets to `initial_limit`.
  - Errors and latency-target breaches always decrease the limit by at least 1.
  - Gateway rejections count as evidence of demand, never as failures.
- **Modes:** `protect` enforces the learnt limit. `observe` computes and exports a recommendation
  while enforcing only `max_limit`.
- **Configuration:**
  - YAML `concurrency` blocks at `limits`, per upstream and per route.
  - Five `FLOWSHIELD_CONCURRENCY_*` / `*_CONCURRENCY` / `LATENCY_TARGET` environment variables.
  - Precedence: upstream block, then the global block, then defaults.
  - Full validation.
  - Legacy route `max_concurrency` still works as a fixed scope.
- **Telemetry:**
  - `flowshield_concurrency_limit{scope,algorithm,mode}` and `_recommended` / `_bound`;
  - `controller_state`, `capacity_estimate`, `capacity_confidence`;
  - `controller_sample_age_seconds`, `controller_latency_seconds`;
  - `controller_oscillation_ratio`;
  - the decision and limit-change counters.
- **Benchmark tooling:**
  - a new `capacity-shift` k6 scenario;
  - controller time series captured from Prometheus (`controller.json`);
  - limit columns in the timeline and analysis (min/mean/max/changes/reversals);
  - gateway CPU and memory in the comparisons;
  - `make compare-adaptive`.

## 2. Architectural decisions

- **[ADR-0014](../adr/0014-adaptive-concurrency-defaults.md): gradient is the default.**
  - Defaults: initial limit 8, min 2, max = `max_concurrency` (256), `latency_target` 1 s.
    Compose uses 250 ms.
  - Breaking change from Phase 2: unconfigured upstreams are now adaptive. Setting
    `FLOWSHIELD_CONCURRENCY_ALGORITHM=fixed` restores Phase 2 behaviour.
- **Shared guards are applied before either algorithm,** so conservative behaviour does not depend
  on the algorithm.
- **The estimator is passive only.** No synthetic probes are sent to upstreams (§9 of AGENTS.md).
- **Controllers run off the request path.** The request path only appends a sample and does an
  atomic CAS. Evaluation runs on a 250 ms ticker or when a window fills. There is no database,
  no network I/O and no locks shared across scopes.
- **Threat model:** added T-17, adversarial manipulation of adaptive limits.

## 3. Files created or modified

**Created:**
- `gateway/internal/config/concurrency.go`
- `gateway/internal/control/{sample,estimator,events,algorithms,controller}.go`
- `gateway/internal/control/{controller,sim}_test.go`
- `gateway/internal/gateway/adaptive_test.go`
- `load-tests/scenarios/capacity-shift.js`
- `docs/architecture/11-adaptive-concurrency.md`
- `docs/adr/0014-adaptive-concurrency-defaults.md`
- `docs/phases/phase-3-{plan,completion}.md`
- Benchmark results:
  - `docs/benchmarks/results/2026-12-16T1103Z-phase3-compare/`
  - `docs/benchmarks/results/2026-12-16T1103Z-phase3-repeat/`

**Modified:**
- Gateway:
  - `admission/limiter.go` (adjustable atomic limit)
  - `config/{config,load,validate,config_test}.go`
  - `gateway/{gateway,handler,routes,upstream,gateway_test}.go`
  - `telemetry/metrics.go`
- Tooling:
  - `load-tests/lib/common.js`
  - `load-tests/analysis/{analyze,compare}.py`
  - `scripts/{benchmark,compare,smoke-test}.sh`
- Environment: `compose.yaml`, `.env.example`, `Makefile`
- Docs:
  - `README.md`, `DEVELOPMENT.md`, `CHANGELOG.md`, `PROJECT_STATUS.md`
  - `configs/gateway.example.yaml`
  - `docs/architecture/{README,08-performance-objectives,10-gateway}.md`
  - `docs/adr/{README,0008-adaptive-concurrency-algorithms}.md`
  - `docs/security/threat-model.md`
  - `docs/phases/roadmap.md`

## 4. Test execution results

**`make test-gateway`** (gofmt, `go vet`, `go test -race`, in the Go build image):

```
ok  	flowshield/gateway/internal/admission	1.038s
ok  	flowshield/gateway/internal/config	1.035s
ok  	flowshield/gateway/internal/control	12.867s
ok  	flowshield/gateway/internal/gateway	3.627s
```

There are 72 gateway test functions: admission 8, config 16, control 18 (8 controller and 10
simulation), gateway 30 (26 proxy and 4 adaptive integration).

The control tests run a deterministic discrete-event simulation with injected time and no sleeps.
Their model is 16 workers × 50 ms, which gives 320 req/s. Results:

| Simulated situation | Result |
|---|---|
| Steady overload | Gradient limit 28–29 with goodput 320/s. AIMD limit 73–82 with goodput 320/s |
| Capacity drop ×0.25 and recovery | Both algorithms reach 80/s during the drop and 320/s after it |
| ×2.5 per-request slowdown | Gradient re-baselines (limit ≥ 30) and keeps goodput at 128/s instead of starving |
| Error burst | Limit decreases (`error_ratio_exceeded`) and then recovers |
| Low traffic | Limit holds at 8 (`app_limited`). The estimate is a `lower_bound` |
| Insufficient samples, stale and idle reset | Limit held, state shows it, limit resets to the initial value |
| Bounds | Limit is never below `min_limit` or above `max_limit` |
| Observe mode | Only `max_limit` is enforced. The recommendation follows the algorithm |
| Concurrency | Parallel `Record`/`Tick`/`Reconfigure`/`Snapshot` under `-race` |

**Other `make test` steps:** demo backend: 55 passed; `compose config`: OK.

**`make test-integration`:** 72 passed, 0 failed. This includes two new checks:
- `/controllers` lists the gradient controller;
- `/metrics` exports `flowshield_concurrency_limit`.

**`make test-standalone`:** 8 passed, 0 failed.

**`make docs-check`:** passes now that this report exists (see §5).

## 5. Docker validation

- The gateway image is built through Compose for every benchmark configuration (seven rebuilds
  and restarts). The container was healthy each time.
- The gateway uses 14.8 MiB RSS when idle after the runs, and at most 85 MiB during the
  benchmarks (§6).
- The admin listener is still unpublished. `/controllers` and `/metrics` require the bearer
  token (smoke test).
- After the comparison the development gateway configuration was restored from `.env`.

## 6. Measured performance

All figures come from real runs on the single-host reference environment (Phase 1). The backend
has 16 workers × 50 ms on `/api/slow`, which gives 320 req/s nominal capacity. The SLO is 500 ms
and the client timeout is 2 s. k6 uses an open model.

Raw data:
- Comparison: [`2026-12-16T1103Z-phase3-compare/COMPARISON.md`](../benchmarks/results/2026-12-16T1103Z-phase3-compare/COMPARISON.md)
- Repeats: [`2026-12-16T1103Z-phase3-repeat/COMPARISON.md`](../benchmarks/results/2026-12-16T1103Z-phase3-repeat/COMPARISON.md)

Each run's `timeline.csv` and `controller.json` hold the time series.

The comparison ran once per scenario (n = 1). Only `capacity-shift` was repeated (×3 for AIMD and
gradient). Single runs show the direction of a result, not its spread.

### 6.1 Goodput / offered load

| Configuration | overload (2×) | degradation | recovery | capacity-shift |
|---|---:|---:|---:|---:|
| Direct to backend (unprotected) | 0.5 % | 46.8 % | 60.3 % | 0.0 % |
| Gateway, static rate limit 300/s | 46.9 % | 46.9 % | 60.3 % | 0.0 % |
| Gateway, fixed 16 (oracle-tuned) | 47.1 % | 74.9 % | 66.8 % | 38.2 % |
| Gateway, fixed 256 (untuned default) | 0.5 % | 59.5 % | 62.6 % | 0.0 % |
| **Gateway, AIMD** | **47.7 %** | **82.2 %** | **74.0 %** | **43.5 %** (×3 median 43.0 %) |
| **Gateway, gradient** | **48.4 %** | **82.7 %** | **73.2 %** | **43.7 %** (×3 median 43.1 %) |
| Gateway, gradient observe-only | 0.5 % | 59.6 % | 62.8 % | 0.0 % |

The overload scenario offers 2× capacity, so the maximum possible is about 50 %. Gradient
delivered 309/s of 320/s.

Both adaptive controllers matched or beat the oracle-tuned fixed limit in every scenario without
being told the capacity. The untuned fixed default, the rate limiter and observe mode protected
nothing in overload or capacity-shift. The rate limiter collapsed to 0 % because its 300/s is
above the degraded capacity.

### 6.2 How the limit behaves

| Scenario | AIMD limit min/mean/max (reversals) | Gradient limit min/mean/max (reversals) | Success p50 (AIMD / gradient) | Gateway CPU avg (AIMD / gradient) |
|---|---|---|---|---|
| overload | 8/63/79 (8) | 8/30/35 (8) | 211 / 97 ms | 32 % / 17 % |
| degradation | 30/43/79 (7) | 14/32/34 (7) | 52 / 51 ms | 11 % / 9 % |
| recovery | 2/22/33 (3) | 2/20/34 (5) | 52 / 51 ms | 11 % / 7 % |
| capacity-shift | 17/47/80 (22) | 18/28/40 (14) | 233 / 116 ms | 14 % / 13 % |

Gradient reaches the same goodput at about half the limit, with half the queueing latency and
lower gateway CPU. AIMD settles where p90 meets the 250 ms latency target, as designed. Its
rejection p99 under overload was 6.6 ms; gradient's was 0.5 ms.

### 6.3 Capacity-shift timeline

Goodput in req/s and the maximum limit, in 10 s buckets. Capacity is 80/s while workers are ×0.25
(t = 0–50 s), 320/s at full capacity, and 128/s during the ×2.5 slowdown (t = 110–170 s).

| Run | Workers ×0.25 | Full capacity | ×2.5 slowdown | Full capacity |
|---|---|---|---|---|
| gradient (compare) | 79/s, limit ≈ 20 | 302 → 315/s, limit ≈ 39 | 136 → 128/s, limit 18 | 303 → 314/s, limit 36 |
| gradient (repeats 1–3) | 79/s, limit 17–19 | 300 → 314/s, limit 35–41 | 127/s, limit 29–35 | 300 → 314/s, limit **58–72** |
| AIMD (compare + repeats) | 79/s, limit 17–31 | 304 → 315/s, limit 71–80 | 127/s, limit 29–33 | 304 → 315/s, limit 72–80 |
| fixed 16 | 65–72/s | 241 → 299/s | 118–138/s | 200–300/s |

After each step, goodput reached at least 94 % of the new capacity within the first 10 s bucket.

There are two honest caveats:

1. **Repeats start with the previous run's limit.** The gateway is not restarted between
   repeats, so each repeat began at a limit of 52–80. Goodput was 22–41/s for about the first
   10 s while the limit came down.
2. **The gradient's settling point after the slowdown varies.** In the compare run it was 36;
   in the repeats it was 58–72. Goodput was unaffected, but the latency target, not the
   gradient, ended up bounding queueing (see §8).

### 6.4 Recovery (30 s outage, then 30 s at ×0.25 workers; 160/s offered)

- **During the outage** both adaptive controllers lowered the limit to `min_limit` (2).
- **After the upstream returned** goodput was back to ≥ 90 % of the pre-incident level within
  5–10 s (AIMD 105 → 160/s; gradient 48 → 150 → 160/s).
- **During the ×0.25 phase** goodput was 78–79/s against a capacity of 80/s.
- **When that phase ended** the adaptive gateways were back at full goodput immediately. The
  unprotected backend took a further 10 s to drain its backlog.

### 6.5 Status of the performance objectives

| ID | Status |
|---|---|
| PO-2 | Partly verified. Only 2× overload was tested, not 3×. Gradient reached 97 % of capacity goodput; the unprotected backend reached 1 % |
| PO-6 | Partly verified. Goodput was within 6 % of capacity within 10 s of each step. No best-limit sweep was done, and the steps were ×0.25 and ×0.4 rather than ½×/2× |
| PO-7 | Verified once (n = 1): goodput back to ≥ 90 % within 10 s after the outage |
| PO-8 | Partly verified, at 2×, for gradient: admitted p99 132 ms, rejection p99 0.5 ms. AIMD missed (rejection p99 6.6 ms) |
| PO-1, PO-3, PO-4, PO-5, PO-9 | Unchanged from Phase 2 / not applicable yet |

## 7. Security considerations

- **T-17 (adversarial limit manipulation):** slow or expensive requests in a shared scope lower
  its limit for everyone. Mitigations:
  - per-route scopes;
  - a `min_limit` floor;
  - rate limits;
  - every decision is visible.

  Per-client fairness is Phase 4.
- **No probing:** the estimator never sends synthetic traffic to upstreams.
- **Admin access:** `/controllers` is served only on the authenticated admin listener.
- **No sensitive data in decisions:** decision events carry only aggregates. They contain no
  request data, headers or client identifiers.
- **Bounded memory:** samples are capped per window, and the estimator and event rings are fixed
  size.

## 8. Known limitations

These are also in §8 of the design document.

- **Settling point after a slowdown.** The gradient limit can settle well above the minimum
  needed for full goodput (58–72 against about 36). Queueing is then bounded only by
  `latency_target`.
- **Observe mode** reports a directional recommendation. Under unprotected overload it
  recommends `min_limit`, which is not a prediction of the best enforced limit.
- **Outages push the limit to `min_limit`.** Recovery depends on growth from there (≤ 10 s here).
- **A limit learnt under earlier traffic persists** until `idle_reset_after` (5 min).
- **Latency is a proxy for load.** A change in request mix inside one scope looks like
  congestion.
- **Parameters are tuned on a 50 ms backend.**
- **Limits are per gateway instance** (ADR-0011, Phase 8).
- **No queue:** bursts above the limit are rejected immediately (Phase 4).
- **Measurement limits:**
  - n = 1 for most comparisons;
  - single host;
  - overload tested at 2×, not 3×;
  - the "added latency" table in `COMPARISON.md` is empty, because no unrestricted-proxy
    configuration ran in Phase 3 (overhead was measured in Phase 2).

## 9. Acceptance criteria

| Criterion | Status |
|---|---|
| Adaptive concurrency (AIMD and gradient) on upstream and route scopes | Met |
| Limits stay within safety bounds | Met (tests; all benchmark limits within [2, 256]) |
| Observable reasons for every adjustment | Met (events, logs, metrics, `/controllers`) |
| Conservative behaviour on insufficient or stale telemetry | Met (tests; `insufficient_data` and `stale` states) |
| Capacity estimation, presented as an estimate | Met (`kind`, `confidence`, freshness) |
| Stability and concurrency tests | Met (simulation suite and `-race`) |
| Reproducible, documented benchmarks against baselines | Met (`make compare-adaptive`; raw data committed except k6 CSVs) |
| Explicit algorithm limitations | Met (§8 here and in the design document) |
| No ML, no distributed coordination, no dashboard | Met |

## 10. Readiness for Phase 4

Ready. Phase 4 builds on:
- the adjustable limiter;
- the per-scope controllers;
- closed-enum rejection reasons.

The open items above carry over:
- the gradient's settling point;
- a 3× overload run;
- a best-limit sweep for PO-6.

Phase 4's queue wait must stay outside the RTT sample, which is already true by construction.
Phase 4 starts only from the `phase4` prompt file.
