# 09 — Simulation and Benchmarking Environment

Status: **Implemented (Phase 1)** · Last reviewed: 2026-12-16

This document describes the development environment built in Phase 1: the demo
backend's capacity model, fault injection, the Compose topology, resource limits,
and the k6 benchmark settings and metric definitions. It is the reference for
interpreting every report under [`docs/benchmarks/`](../benchmarks/README.md).

## 1. Compose topology

```mermaid
flowchart LR
    subgraph HOST[Docker host]
        subgraph AI[network: app-internal — internal]
            K6[k6<br/>profile loadtest]
            BE[demo-backend<br/>FastAPI :8000<br/>no published port]
        end
        subgraph OB[network: observability — internal]
            PR[prometheus :9090<br/>volume promdata]
            GF[grafana :3000<br/>volume grafanadata]
        end
        subgraph DA[network: data — internal]
            PG[(postgres :5432<br/>profile db<br/>volume pgdata)]
        end
        subgraph DEV[network: dev-access]
            P1[127.0.0.1:9090]
            P2[127.0.0.1:3001]
        end
    end
    K6 -->|HTTP load| BE
    PR -->|scrape /metrics every 5s| BE
    GF --> PR
    BE -->|db mode = postgres| PG
    P1 --- PR
    P2 --- GF
```

| Service | Image | Profile | User | Health check | Restart | Default limits |
|---|---|---|---|---|---|---|
| `demo-backend` | built: `python:3.14.11-slim-trixie` multi-stage | default | uid 10001 | `python -m demo_backend.cli health` (`/livez`) | `unless-stopped` | 2 CPU, 512 MiB |
| `prometheus` | `prom/prometheus:v3.17.0` | default | nobody | `/-/ready` | `unless-stopped` | 1 CPU, 512 MiB |
| `grafana` | `grafana/grafana:12.4.17` | default | 472 | `/api/health` | `unless-stopped` | 1 CPU, 512 MiB |
| `postgres` | `postgres:17.12-alpine3.25` | `db` | entrypoint drops to `postgres` | `pg_isready` | `unless-stopped` | 2 CPU, 1 GiB |
| `k6` | `grafana/k6:1.8.3` | `loadtest` | invoking host uid (non-root) | n/a (one-shot) | `no` | 4 CPU, 4 GiB |

Hardening on all services except PostgreSQL: `no-new-privileges`, `cap_drop: ALL`
and read-only root filesystems with small `tmpfs` mounts. PostgreSQL keeps its default
capabilities, because its entrypoint needs them to switch from root to the
`postgres` user. It is reachable only on the internal `data` network.

`nofile` is raised to 65 536 for `demo-backend` and `k6`. With the default 1 024,
overload runs exhausted file descriptors (connection resets), which made the
file-descriptor limit the bottleneck instead of the capacity model. This was
observed during Phase 1 bring-up.

All limits are configurable through `.env` (see [`.env.example`](../../.env.example)).
Prometheus and Grafana run in the default profile because Phase 1 requires them.
Phase 0 had planned a `monitoring` profile (ADR-0005). That plan is updated by
ADR-0012.

## 2. Demo backend capacity model

The demo backend is a **single-process** FastAPI/uvicorn application (ADR-0012).
Capacity is modelled with bounded, runtime-adjustable concurrency limiters.

```mermaid
flowchart LR
    R[request] --> U{unavailable<br/>fault?}
    U -- yes --> E503[503 temporarily_unavailable]
    U -- no --> W[wait for worker slot<br/>DEMO_WORKERS<br/>backlog ≤ DEMO_MAX_QUEUE<br/>wait ≤ DEMO_QUEUE_TIMEOUT_MS]
    W -- backlog full / timeout --> Q503[503 workers_queue_full / workers_timeout]
    W --> F[extra latency + random error faults]
    F --> X[endpoint workload<br/>may wait for inner resources]
    X --> OK[response]
```

Key properties, all intentional:

- **The backlog is large and FIFO, like a typical application server.** Under
  overload, requests wait inside the backend until their client has given up. The
  backend then still serves them (it does not detect disconnects), wasting
  capacity. This reproduces the goodput collapse FlowShield must prevent.
- **The backlog is bounded** (`DEMO_MAX_QUEUE`, default 2 000), so memory is
  bounded and the backend eventually returns `503 workers_queue_full`.
- **Inner resources** (CPU pool, DB pool, shared resource, downstream) are only
  reached while a worker slot is held, so their wait queues are bounded by `DEMO_WORKERS`.

### 2.1 Endpoints

| Endpoint | Workload | Resources held | Default cost | Nominal capacity (defaults) |
|---|---|---|---|---|
| `GET /api/light` | Lightweight request | worker | `DEMO_LIGHT_MS` = 2 ms | 16 / 2 ms ≈ 8 000/s (process CPU limits first) |
| `GET /api/slow?ms=` | Slow asynchronous I/O wait | worker | `DEMO_SLOW_MS` = 50 ms | **16 / 50 ms = 320/s** (benchmark reference) |
| `GET /api/cpu?iterations=` | Real CPU work (PBKDF2-SHA256, GIL released) | worker + CPU thread | 20 000 iterations | bounded by `DEMO_CPU_WORKERS` = 2 cores |
| `GET /api/db` | Database-intensive | worker + DB pool connection | 30 ms simulated, or a real `generate_series` aggregation over `DEMO_DB_ROWS` rows in postgres mode | 8 / 30 ms ≈ 266/s (simulated) |
| `GET /api/contention` | Shared-resource contention | worker + shared slot | 10 ms, 1 slot | 100/s |
| `GET /api/external` | Simulated external API | worker + downstream slot | 100 ms, 8 slots, 1 s timeout → 504 | 80/s |
| `POST /api/bookings` | Booking-like write transaction with `Idempotency-Key` | worker + DB pool + per-event lock | 15 ms with the event's lock held | per event ≈ 66/s |
| `GET /api/bookings/events/{id}` | Inventory read | worker | negligible | — |
| `GET /api/fail?status=` | Intentional failure (500/502/503/504 allowlist) | worker | 2 ms | — |
| `GET /livez`, `/readyz` | Liveness / readiness (readiness fails when unavailable or the DB is not ready) | none | — | — |
| `GET /metrics` | Prometheus exposition | none | — | — |

Booking semantics: inventory never goes below zero (in-memory per-event lock, or
a conditional `UPDATE … WHERE remaining >= qty` in PostgreSQL). A repeated
`Idempotency-Key` with the same body returns the original booking (`200`,
`Idempotent-Replayed: true`). Reusing it with a different body returns `409`. The
in-memory idempotency cache is an LRU bounded by `DEMO_IDEMPOTENCY_CACHE_SIZE`.

### 2.2 Development-only fault injection

`/admin/*` exists **only when `DEMO_ENV=development`**. In any other environment the
router is not mounted (404), and `/docs` and `/openapi.json` are disabled as well. When
`DEMO_ADMIN_TOKEN` is set (always the case in compose, where it is generated by
`scripts/init-env.sh`), every admin request needs the `X-Admin-Token` header,
which is compared in constant time. The backend has no published host port.

| Fault (`PUT /admin/faults`) | Requirement covered | Effect |
|---|---|---|
| `latency_multiplier` (1–100) | Backend slowdown | All simulated service times (and CPU iterations) × factor |
| `extra_latency_ms` (0–60 000) | Increased processing latency | Fixed delay per request while holding a worker |
| `error_rate` (0–1) | Random failures | Probability of `500 injected_failure` |
| `unavailable` (bool) | Temporary unavailability | All `/api` → `503` + `Retry-After: 5`; `/readyz` → 503 |
| `worker_capacity_factor` (0–1] | Resource exhaustion | Effective worker slots = base × factor (min 1) |
| `ballast_mb` (≤ `DEMO_MAX_BALLAST_MB`) | Resource exhaustion (memory) | Allocates and touches that much resident memory |
| `downstream_capacity_factor` (0–1] | Reduced downstream capacity | External-API slots × factor |
| `db_capacity_factor` (0–1] | Reduced downstream (DB) capacity | DB pool slots × factor |
| `duration_s` (≤ 3 600) | — | Faults clear automatically afterwards |

Other admin endpoints: `GET/DELETE /admin/faults`, `POST /admin/reset` (clears faults and
inventory), and `GET /admin/status` (configuration without secrets, plus resource state).
The `make fault SPEC='…'`, `make fault-clear`, `make backend-status` and
`make backend-reset` targets wrap the in-container CLI.

### 2.3 Metrics

| Metric | Type | Labels |
|---|---|---|
| `demo_http_requests_total` | counter | `endpoint` (route template), `method`, `status` |
| `demo_http_request_duration_seconds` | histogram | `endpoint`, `method` |
| `demo_resource_capacity` / `_base_capacity` / `_inflight` / `_waiting` | gauge | `resource` (`workers`, `cpu`, `db_pool`, `shared_resource`, `downstream`) |
| `demo_resource_wait_seconds` | histogram | `resource` |
| `demo_resource_rejections_total` | counter | `resource`, `reason` (`queue_full`, `timeout`) |
| `demo_injected_failures_total` | counter | `kind` |
| `demo_fault_active`, `demo_fault_value` | gauge | `fault` |
| `demo_booking_seats_remaining` | gauge | — (in-memory mode only) |
| `process_*`, `python_*` | standard | CPU seconds, resident memory, GC |

All label values are route templates or closed enumerations. Unknown paths are
labelled `unmatched`.

## 3. Benchmark settings

| Setting | Default | Meaning |
|---|---|---|
| `BENCH_CAPACITY_RPS` | 320 | Nominal `/api/slow` capacity. Scenario rates are multiples of it |
| `BENCH_SLO_MS` | 500 | Latency objective used to compute goodput |
| `BENCH_REQUEST_TIMEOUT` | 2s | Client patience. Requests still unanswered are timeouts |
| `BENCH_DURATION_SCALE` | 1 | Multiplies every phase length (`make benchmark-quick` uses 0.2) |
| `BENCH_MAX_VUS` | 3 000 | Upper bound on pre-allocated VUs |

**Generator sizing:** each scenario pre-allocates `peak_rate × (timeout + 0.5 s)`
VUs, so the open-model executor never runs out of VUs while requests wait for
the full timeout. `dropped_iterations` is reported so that any shortfall is visible.
k6 CPU and memory are sampled during every run (`docker stats`) and reported
next to the backend's, to show that the generator is not the bottleneck.

### 3.1 Scenarios

| Scenario | Load (× capacity) | Purpose |
|---|---|---|
| `normal` | 0.5×, 60 s | Healthy baseline |
| `ramp` | 0.25× → 2× over 120 s, hold 15 s | Locate the knee where latency and goodput break |
| `spike` | 0.5× (30 s) → 3× in 2 s (30 s) → 0.5× (60 s) | Sudden surge and recovery |
| `overload` | 2×, 90 s | Sustained overload, goodput collapse |
| `mixed` | 0.3× → 2× over 120 s, weighted endpoint mix | Heterogeneous endpoint costs |
| `degradation` | 0.7×, 150 s; slowdown ×2.5 at t=30 s for 60 s | Backend degradation (effective capacity ≈ 0.4×) |
| `recovery` | 0.5×, 180 s; unavailable t=30–60 s; 75 % workers lost t=90–120 s | Failure and recovery |

### 3.2 Metric definitions (client side, k6)

| Term | Definition |
|---|---|
| Offered | Iterations started + `dropped_iterations` (one request per iteration) |
| Generated | Requests actually sent |
| Successful | Response status expected for the endpoint (`2xx`; bookings also `409 sold_out`) |
| **Goodput** | Successful **and** client-side duration ≤ `BENCH_SLO_MS` |
| Timeouts | k6 error code 1050 (no response within `BENCH_REQUEST_TIMEOUT`) |
| 5xx / unexpected 4xx / network errors | Other failed requests, by kind |
| Latency | Reported separately for all, successful and failed requests: p50, p95, p99, max |

The analyser (`load-tests/analysis/analyze.py`) computes these from the raw
per-request k6 CSV and produces a timeline in 5 s buckets, attributing each request
to the bucket in which it **completed**.
