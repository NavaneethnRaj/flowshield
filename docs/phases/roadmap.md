# Development Roadmap, Phase Dependencies and Exit Criteria

Each phase is implemented only after its phase-specific prompt has been received
(AGENTS.md §2). The scope notes below are the architecture's current expectation
and are not authorisation to start a phase.

## Dependency graph

```mermaid
flowchart LR
    P0[Phase 0<br/>Architecture &<br/>engineering foundation]
    P1[Phase 1<br/>Docker infrastructure &<br/>simulation environment]
    P2[Phase 2<br/>Universal reverse proxy &<br/>foundational protection]
    P3[Phase 3<br/>Adaptive concurrency &<br/>capacity discovery]
    P4[Phase 4<br/>Advanced traffic mgmt &<br/>resilience]
    P5[Phase 5<br/>Control plane &<br/>configuration mgmt]
    P6[Phase 6<br/>Dashboard &<br/>observability]
    P7[Phase 7<br/>Benchmarking, hardening,<br/>dev release]
    P8[Phase 8<br/>Distributed coordination &<br/>horizontal scale]
    P0 --> P1 --> P2 --> P3 --> P4
    P2 --> P5
    P4 --> P7
    P5 --> P6
    P3 --> P6
    P6 --> P7
    P7 --> P8
    P5 --> P8
```

Phase 5 depends only on Phase 2 (a working gateway config model). It could in principle
run in parallel with Phases 3–4, but the numbered order is followed unless a phase
prompt says otherwise.

## Phase summary

| Phase | Expected scope (architecture view) | Depends on | Key requirements | Key ADRs | Exit evidence |
|---|---|---|---|---|---|
| 0 | Requirements, architecture, ADRs, interfaces, threat model, performance methodology, repo foundation | — | All (documented) | 0001–0011 | Docs complete; `make docs-check` and `make diagrams-check` pass |
| 1 ✅ | `compose.yaml`, networks, `.env.example`, FastAPI demo backend (capacity, fault injection), k6 scenarios, Prometheus + Grafana | 0 | FR-SB-01/02, NFR-08/10 | 0005, 0012 | `docker compose up --build -d` healthy; k6 runs against demo backend; backend capacity verified |
| 2 ✅ | Go gateway: proxy, limits, timeouts, header hygiene, classifier, fixed concurrency, rejections, admin listener, metrics, logs, graceful shutdown | 1 | FR-DP-01…08, 17, 20; FR-OB-01/02; threat model §4 | 0001, 0006, 0007, 0010 | Unit, integration and race tests; SSRF/smuggling/redaction tests; PO-1 measured |
| 3 ✅ | AIMD, gradient, capacity estimator, decision events, per-class scopes | 2 | FR-DP-10/11/12 | 0008, 0010 | Simulated-time convergence tests; PO-2/PO-6 measured |
| 4 ✅ | Bounded queues, priorities, shared budgets, keyed rate limits, circuit breaker (safe retries deferred: not in the Phase 4 prompt) | 3 | FR-DP-09, 13–16 | 0009, 0010 | Queue race tests; PO-5/PO-7/PO-8 measured |
| 5 ✅ | FastAPI control plane, PostgreSQL, Alembic, auth/RBAC, audit, versioned config, gateway pull + hot reload | 2 | FR-CP-*, FR-DP-18/19 | 0002, 0004 | pytest suite; cross-validator fixtures; reload-under-load test |
| 6 | React dashboard, Grafana dashboards, optional OTel | 3, 5 | FR-UI-*, FR-OB-03/04 | — | Frontend tests; dashboards show real metrics |
| 7 | Full benchmark suite, security scans, hardening, dev release | 4, 6 | FR-SB-03/04, NFR-* | all | Benchmark reports with raw data; scan reports; release notes |
| 8 | Redis-based asynchronous coordination, global budgets, multi-instance tests | 5, 7 | NFR-11 | 0011 | Multi-replica benchmarks; Redis-failure fallback tests |

## Cross-phase risks

| Risk | Affects | Mitigation |
|---|---|---|
| Latency signal noise makes adaptive limits oscillate | 3 | Windowed percentiles, min-sample thresholds, smoothing, simulated-time tests |
| Benchmark host noise invalidates comparisons | 1, 3, 7 | Pinned CPU limits, repetitions, spread reporting |
| Config schema drift between Python and Go validators | 2, 5 | Canonical JSON Schema + shared fixtures |
| Scope creep into domain-specific features | all | AGENTS.md §4 neutrality rule; review in each phase report |
