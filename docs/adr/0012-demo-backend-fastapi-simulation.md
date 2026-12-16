# ADR-0012: FastAPI single-process demo backend with a simulated capacity model

- Status: Accepted
- Date: 2026-12-16
- Phase: 1
- Amends: ADR-0001 (demo backend language), ADR-0005 (monitoring profile)

## Context

Phase 0 planned the demo backend in Go (ADR-0001, container table in the system overview).
The Phase 1 prompt explicitly requires a **FastAPI-based** simulation backend. FastAPI is
already in the approved stack (control plane), so this is a scope instruction,
not a stack change.

Benchmarks need an upstream whose capacity is **known and controllable**, so that a
controller's limits can later be compared with the "true" capacity, and whose overload
behaviour resembles real applications: queueing, rising latency, wasted work for
clients that have already gone away.

## Decision

1. Implement the demo backend in Python/FastAPI on uvicorn (uvloop, httptools).
2. Run **one process** (`--workers 1`). Capacity is modelled by bounded asyncio
   limiters (`DEMO_WORKERS`, DB pool, downstream, shared resource), plus a thread
   pool for real CPU work (`DEMO_CPU_WORKERS`, PBKDF2 releases the GIL). One
   process keeps the capacity model, the fault state and the metrics exact and
   consistent. Several uvicorn processes would each hold their own limiter and
   fault state.
3. Model the application server's FIFO backlog explicitly (bounded by
   `DEMO_MAX_QUEUE`). Do not cancel work when clients disconnect, matching common
   frameworks.
4. Fault injection is in-process, development-only and token-protected (details in
   [09 §2.2](../architecture/09-simulation-environment.md#22-development-only-fault-injection)).
5. Prometheus and Grafana run in the **default** Compose profile, because Phase 1
   requires them for every run. Optional profiles are `loadtest` (k6) and `db` (PostgreSQL).

## Alternatives considered

| Option | Pros | Cons | Why not chosen |
|---|---|---|---|
| Go demo backend (Phase 0 plan) | Higher raw throughput, tiny image | Contradicts Phase 1 prompt | Prompt takes precedence |
| Multiple uvicorn workers | More raw throughput | Capacity becomes N × per-process limits with no shared fault state; Prometheus multiprocess mode needed | Exactness of the capacity model matters more |
| Capacity via container CPU limits only | "Real" bottleneck | Capacity depends on host speed; hard to reason about or reproduce | Simulated slots + optional real CPU work give both |

## Consequences

- A single Python process has a raw-throughput ceiling. Scenario rates are chosen
  so that the simulated worker pool, not Python's CPU, is the bottleneck for
  `/api/slow`. Backend CPU is reported in every benchmark so that this can be checked.
- `/api/light` capacity is limited by process CPU, not by the simulated workers.
  This is documented in the endpoint table.
- The Go stack assumption for the data plane (ADR-0001) is unchanged.
