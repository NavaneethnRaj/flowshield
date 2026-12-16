# Phase 1 — Implementation Plan

- Phase: 1 — Docker infrastructure and simulation environment
- Date: 2026-12-16
- Status: Completed (see [completion report](phase-1-completion.md))

## Prerequisites reviewed

| Item | Finding |
|---|---|
| Phase 0 | Complete; docs checks pass |
| Git | Repository initialised; **nothing committed** (commit not yet authorised) |
| Conflict | Phase 0 planned a Go demo backend (ADR-0001, system overview). Phase 1 requires FastAPI → resolved by [ADR-0012](../adr/0012-demo-backend-fastapi-simulation.md) |
| Conflict | Phase 0 planned a `monitoring` profile. Phase 1 requires Prometheus and Grafana in the environment → default profile (ADR-0012) |
| Host | Go not installed (not needed in Phase 1); Docker 29.10.1 / Compose v5.8.1 |

## Scope

In: demo backend (FastAPI), compose environment (backend, Prometheus, Grafana; k6 in profile `loadtest`;
PostgreSQL in profile `db`), fault injection, k6 scenarios, analysis and reporting, Grafana
dashboard, Make targets, tests, documentation.

Out: FlowShield gateway, control plane, dashboard UI, `compose.prod.yaml` (nothing
production-relevant exists yet).

## Design decisions

1. **Capacity model**: single process, bounded adjustable limiters (workers, CPU, DB pool,
   shared resource, downstream). Nominal reference capacity is 16 workers × 50 ms = 320 req/s on `/api/slow`.
2. **Realistic overload**: a large, bounded FIFO backlog in front of the workers, and no cancellation on
   client disconnect. This reproduces goodput collapse.
3. **Fault injection** via a development-only `/admin` API with an expiring fault snapshot.
4. **Open-model load** (`constant-`/`ramping-arrival-rate`) with fully pre-allocated VUs sized
   `rate × (timeout + 0.5 s)`.
5. **Measurement**: k6 custom counters (success, goodput, timeouts, …) and raw per-request CSV, analysed by a
   stdlib Python script into timelines and per-endpoint tables. `docker stats` sampling records
   generator and backend CPU and memory.
6. **Security**: backend unpublished; internal networks; random secrets generated into `.env` (mode 600);
   no default credentials; read-only filesystems, `cap_drop: ALL`, `no-new-privileges`.

## Work breakdown

| # | Deliverable | Location |
|---|---|---|
| 1 | Demo backend app, config, limiter, faults, bookings, PostgreSQL store, metrics, CLI | `demo-backend/src/demo_backend/` |
| 2 | Hash-locked dependencies; multi-stage Dockerfile (deps → test → runtime) | `demo-backend/` |
| 3 | Unit/API tests | `demo-backend/tests/` |
| 4 | Compose environment, `.env.example`, secret generation | `compose.yaml`, `.env.example`, `scripts/init-env.sh` |
| 5 | Prometheus config; Grafana provisioning and dashboard | `observability/` |
| 6 | k6 library and 7 scenarios; analyser | `load-tests/` |
| 7 | Benchmark runner, integration smoke test | `scripts/benchmark.sh`, `scripts/smoke-test.sh` |
| 8 | Make targets `dev stop logs test benchmark` and more | `Makefile` |
| 9 | Docs: simulation environment, ADR-0012, threat T-16, updates to 02/08/roadmap/benchmarks | `docs/` |

## Risks

| Risk | Mitigation |
|---|---|
| Python process CPU becomes the bottleneck instead of the simulated capacity | Backend CPU reported per run; reference endpoint is I/O-wait based |
| Load generator saturates | k6 has its own CPU budget, VUs fully pre-allocated, `dropped_iterations` and k6 CPU reported |
| Host noise makes results irreproducible | Repeat runs of the overload scenario; spread reported |
