# Phase 1 — Completion Report

- Phase: 1 — Docker infrastructure and simulation environment
- Date: 2026-12-16
- Result: **Complete**. All acceptance criteria met (§9)
- Plan: [phase-1-plan.md](phase-1-plan.md)

## 1. Implemented functionality

- **Demo backend** (`demo-backend/`, FastAPI, single process). Configurable capacity model
  (worker slots with a bounded FIFO backlog, CPU thread pool doing real PBKDF2 work, DB pool,
  shared resource, downstream), and endpoints for light, slow-async, CPU, database
  (simulated or real PostgreSQL), contention, external API, booking writes with
  idempotency keys, booking reads, intentional failures, health and metrics.
- **Fault injection** (development only, token-protected): slowdown, extra latency, random
  errors, temporary unavailability, worker exhaustion, memory ballast, reduced
  downstream and DB capacity, auto-expiry.
- **Compose environment**: backend, Prometheus and Grafana by default; k6 (`loadtest`) and
  PostgreSQL (`db`) as optional profiles. Includes health checks, internal networks, named volumes,
  non-root users, read-only filesystems, `cap_drop: ALL`, restart policies, configurable
  CPU and memory limits, graceful shutdown, and random secrets generated into `.env`.
- **k6 scenarios**: normal, ramp, spike, overload, mixed, degradation, recovery, all using open
  arrival-rate executors with fully pre-allocated VUs. A stdlib analyser computes goodput, timeouts,
  dropped iterations, per-outcome latency, per-endpoint tables, 5 s timelines, and k6/backend
  CPU and memory from `docker stats`.
- **Grafana dashboard**: incoming traffic, successes, 5xx, latency percentiles, in-flight
  and waiting per resource, resource rejections, CPU, memory and fault state.
- **Make targets**: `dev`, `stop`, `logs`, `test`, `benchmark`, plus `dev-db`, `down`, `clean`,
  `test-integration`, `benchmark-quick`, `benchmark-repeat`, `fault`, `fault-clear`,
  `backend-status`, `backend-reset`, `lock`.

## 2. Architectural decisions

- [ADR-0012](../adr/0012-demo-backend-fastapi-simulation.md): FastAPI single-process demo
  backend with a simulated capacity model (amends ADR-0001 and ADR-0005).
- Prometheus and Grafana in the default profile; `loadtest` and `db` profiles.
- Overload realism: large bounded backlog, no cancellation on client disconnect.
- Threat T-16 added for the development fault-injection API.

## 3. Files created or modified

Created: `demo-backend/` (src, tests, Dockerfile, hash-locked requirements), `compose.yaml`,
`.env.example`, `observability/`, `load-tests/`, `scripts/{init-env,benchmark,smoke-test}.sh`,
`docs/architecture/09-simulation-environment.md`, `docs/adr/0012-*.md`,
`docs/phases/phase-1-{plan,completion}.md`, `docs/benchmarks/results/*`.
Modified: `Makefile`, `.gitignore`, `README.md`, `DEVELOPMENT.md`, `CHANGELOG.md`,
`PROJECT_STATUS.md`, ADR-0001/0005 status, ADR index, `02-system-overview.md`,
`08-performance-objectives.md`, threat model, roadmap, benchmarks README.

## 4. Test execution results

| Suite | Command | Result |
|---|---|---|
| Demo backend unit/API tests + ruff | `make test-unit` | **55 passed**; lint clean |
| Compose configuration (all profiles) | `make test-config` | OK |
| Docs | `make docs-check` | OK |
| Integration (stack, hardening, endpoints, faults, Prometheus, Grafana, k6 scripts, shutdown, PostgreSQL profile) | `make test-integration` | **57 passed, 0 failed** |

Defects found and fixed during validation:
1. The default container `nofile` limit (1024) caused connection resets at about 1 600 concurrent
   connections. Raised to 65 536 for the backend and k6.
2. Smoke-test assertions did not match the compact JSON output, and `docker compose port` prints `:0`
   for unpublished ports. Both checks were fixed.

## 5. Docker validation

- `docker compose up --build -d` (after `.env` exists) and `make dev` start all default
  services healthy. `--profile db` starts PostgreSQL healthy, and the backend reaches
  `db_ready=true` in postgres mode.
- All services run as non-root (verified for backend, Prometheus, Grafana; PostgreSQL drops to
  `postgres`). The backend's root filesystem is read-only (verified), and it has no published port (verified).
- Graceful restart of the backend completes well within the 15 s grace period, with a clean shutdown log.

## 6. Measured performance (baseline: backend without FlowShield)

Raw data and per-scenario reports:
[`2026-12-16T0911Z-baseline/REPORT.md`](../benchmarks/results/2026-12-16T0911Z-baseline/REPORT.md),
repeatability: [`2026-12-16T0927Z-repeat-overload/REPORT.md`](../benchmarks/results/2026-12-16T0927Z-repeat-overload/REPORT.md).
Host: 12 logical CPUs, 23 GiB. Backend limited to 2 CPU / 512 MiB. Nominal capacity 320 req/s
(`/api/slow`), SLO 500 ms, client timeout 2 s. Single run per scenario unless noted.

| Scenario | Offered/s | Goodput/s | Goodput / offered | Timeouts | 5xx | p99 success (ms) |
|---|---:|---:|---:|---:|---:|---:|
| normal (0.5×) | 160 | 160 | 100.0 % | 0 | 0 | 53 |
| ramp (0.25×→2×) | 385 | 91 | 23.7 % | 22 365 | 15 174 | 1 893 |
| spike (0.5×→3×→0.5×) | 366 | 105 | 28.7 % | 12 415 | 18 769 | 1 823 |
| overload (2×, 90 s) | 626 | **3** | **0.5 %** | 27 321 | 29 087 | 1 985 |
| mixed (0.3×→2×, mix) | 367 | 367 | 100.0 % | 0 | 0 | 181 |
| degradation (0.7×, slowdown ×2.5) | 224 | 105 | 46.9 % | 12 398 | 3 814 | 1 838 |
| recovery (0.5×, outage + exhaustion) | 160 | 96 | 60.3 % | 5 434 | 5 276 | 1 628 |

Rates are whole-run averages. Findings:

- **Overload reproduces consistently.** At 2× nominal capacity, goodput collapses to 3 req/s
  (0.5 %) in the baseline run and in all three repeat runs. Offered 626/s in every run; timeouts
  26 900–27 570 and 5xx 28 900–29 553 per run (spread ≤ 3 %). The backend itself
  kept completing about 318 req/s (Prometheus peak `rate(demo_http_requests_total{status="200"})`),
  but almost all of that work served clients that had already timed out. This is the goodput
  collapse FlowShield is meant to prevent.
- **Recovery lags behind the incident.** Goodput returned only after the backend drained
  its backlog: about 20 s after the slowdown ended (degradation), about 13 s after the spike ended,
  and about 10–15 s after worker exhaustion ended (recovery timelines, 5 s buckets).
- **Mixed did not reach overload.** At its peak of 640 req/s, the weighted mix holds a worker for
  ~24 ms on average (capacity ≈ 660/s), so goodput stayed at 100 %. The scenario is still useful as an
  endpoint-mix baseline, but it is **not** an overload test as configured. Increasing its peak
  multiplier is noted for Phase 7.
- **Load generator was not the bottleneck.** Zero dropped iterations in every run, and
  generated rate = offered rate. k6 CPU peaked at 335 % (of a 4-CPU limit) during overload; the
  headroom is small at the highest rates and is recorded as a limitation.
- **Backend bottleneck is the capacity model, not Python CPU.** Process CPU peaked at 0.77 cores
  (Prometheus `process_cpu_seconds_total`). `docker stats` showed up to 198 % for the container,
  which includes kernel network processing outside the Python process.

No proposed performance objective (PO-1…PO-9) applies yet: they concern the gateway.

## 7. Security considerations

- The backend is unpublished and on internal networks only. Admin is mounted only in
  development and token-protected (constant-time compare). Production mode returns 404 (tested).
- `.env` is generated with random secrets, mode 600, git-ignored. There are no default credentials
  (Compose refuses to start without the secrets).
- Prometheus and Grafana are bound to 127.0.0.1. Grafana has sign-up, anonymous access and telemetry disabled.
- Images are pinned by tag. Python dependencies are hash-locked (`--require-hashes`).

## 8. Known limitations

- Demo backend service times are fixed per endpoint (no random distribution). The real
  CPU endpoint's cost depends on host speed.
- Single-process backend: the `/api/light` ceiling is Python CPU, not the simulated workers.
- `mixed` does not overload the backend at its current peak (see §6).
- k6 CPU headroom is limited at 2× and above with the default 4-CPU k6 limit. Raise `K6_CPU_LIMIT` on
  larger hosts.
- One run per scenario (overload repeated 3×). Full 3-run methodology is applied in Phase 7.
- Per-request raw CSV (`k6.csv.gz`) is git-ignored (13 MB per full run). Committed artefacts are
  summaries, timelines, per-endpoint tables and resource samples.
- Image tags are pinned, not digests. `mypy` is not yet run on the demo backend.
- Nothing has been committed to Git (awaiting authorisation).

## 9. Acceptance criteria

| Criterion | Status | Evidence |
|---|---|---|
| All required containers start successfully | Met | `make dev` / smoke test: backend, Prometheus, Grafana healthy; PostgreSQL healthy in `db` profile; k6 runs |
| Demo backend health checks pass | Met | Docker health `healthy`; `/livez` and `/readyz` checks in smoke test |
| Overload can be reproduced consistently | Met | Overload ×4 runs: goodput 3/s (0.5 %) each, spread ≤ 3 % on failure counts |
| Fault injection works | Met | 12 smoke checks and 9 unit tests; degradation and recovery scenarios show the effects |
| Prometheus collects actual metrics | Met | Smoke test queries `up`, `demo_http_requests_total`, process metrics, injected 5xx |
| Baseline benchmark results are generated | Met | `docs/benchmarks/results/2026-12-16T0911Z-baseline/` |
| Backend resource limits and benchmark settings documented | Met | [09 — Simulation environment](../architecture/09-simulation-environment.md), `.env.example`, report `metadata.md` |
| Development instructions are reproducible | Met | `DEVELOPMENT.md`; the whole workflow was run from a clean `.env` in this phase |

## 10. Readiness for Phase 2

Ready. Phase 2 can place the gateway between k6 and the demo backend on `app-internal`,
reuse the scenarios (with a configurable target URL), and compare against this baseline.
