# Project Status

_Last updated: 2026-12-16_

## Current phase

**Phase 2: Universal reverse proxy and foundational protection, COMPLETE.**
Waiting for the Phase 3 prompt (adaptive concurrency and capacity discovery).

**Next approved development step:** none. Phase 3 starts only when its prompt is received.

## Completed phases

| Phase | Completed | Report |
|---|---|---|
| 0 — Architecture & engineering foundation | 2026-12-16 | [`docs/phases/phase-0-completion.md`](docs/phases/phase-0-completion.md) |
| 1 — Docker infrastructure & simulation | 2026-12-16 | [`docs/phases/phase-1-completion.md`](docs/phases/phase-1-completion.md) |
| 2 — Universal reverse proxy | 2026-12-16 | [`docs/phases/phase-2-completion.md`](docs/phases/phase-2-completion.md) |

## Implemented functionality

- Documentation and decision baseline only (architecture, ADRs, threat model,
  performance methodology, roadmap).
- Repository foundation: Git repository (`main`), `.gitignore`, `.gitattributes`,
  `.editorconfig`, `Makefile` with documentation checks.
- Phase 1: demo backend (capacity model, fault injection), Compose environment (Prometheus,
  Grafana, k6 and PostgreSQL profiles), k6 scenarios and analyser, Grafana dashboard, baseline
  benchmarks.
- Phase 2: Go gateway: reverse proxy (HTTP/HTTPS upstreams, streaming, pooling, deadlines,
  cancellation, graceful shutdown, request IDs), env/YAML configuration with validation, fixed
  concurrency limits (upstream and route), token-bucket rate limits, size and connection limits,
  429/503 with reasons, security controls, Prometheus telemetry, Docker image and Compose service,
  standalone deployment.
- Not yet: adaptive limits, queues, control plane, dashboard.

## Pending functionality

| Area | Phase |
|---|---|
| Adaptive concurrency and capacity estimation | 3 |
| Queues, priorities, budgets, rate limiting, circuit breaking, safe retries | 4 |
| Control plane and configuration management | 5 |
| Dashboard and observability | 6 |
| Benchmarks, security hardening, development release | 7 |
| Distributed coordination | 8 |

## Known bugs

None. No executable product code exists.

## Architectural risks

| Risk | Impact | Mitigation / owner phase |
|---|---|---|
| Latency-signal noise destabilises adaptive limits | Oscillation, lower goodput | Windowing, min samples, simulated-time tests (3) |
| Mixed-cost endpoints under one scope | Limit dominated by slow endpoint | Per-class scopes and weights (2–4) |
| Go GC tail latency at high RPS | PO-1/PO-8 misses | Allocation discipline, `GOMEMLIMIT`, measurement (2, 7) |
| Config schema drift between Go and Python validators | Rejected configs, unsafe acceptance | Canonical JSON Schema + shared fixtures (2, 5) |
| Per-instance limits before Phase 8 | Global budgets approximate with replicas | Documented; ADR-0011 (8) |
| Front load balancer HTTP parsing differs from Go | Request smuggling | Integration guidance; smuggling test suite (2, 7) |
| Single-host benchmarks | Results not representative of production | Reference environment documented; spread reported (1, 7) |

## Technical debt

- `mixed` scenario does not overload the backend at its current peak (Phase 7).
- k6 CPU headroom is small at ≥ 2× load with the default 4-CPU limit.
- Image tags pinned, not digests. `mypy` not run on the demo backend.
- No CI pipeline yet. `compose.prod.yaml` not created.
- Gateway CPU ≈ 1 core per 1 850 req/s (PO-4 target 5 000): profile in Phase 7.
- Fixed-limit rejection p99 ≈ 46 ms at 2× load (PO-8 5 ms): cause not isolated.
- Overhead measured only up to 500 req/s (demo backend ceiling); PO-1 at 2 000 req/s needs a faster upstream.
- Admin token file is 0644 inside a 0700 directory (development only).

## Validation status

| Check | Result (2026-12-16) |
|---|---|
| `make docs-check` (pinned `bash:5.2.37` container) | Pass, see completion report |
| `make diagrams-check` (pinned `minlag/mermaid-cli:11.4.2`) | Pass, all diagrams render |
| Negative test: diagram check fails on invalid Mermaid | Pass (fails as expected) |
| Phase 1 `make test` (55 unit tests, lint, compose config, docs) | Pass |
| Phase 1 `make test-integration` | 57/57 pass |
| Baseline benchmarks | Generated: `docs/benchmarks/results/2026-12-16T0911Z-baseline/`, overload repeat ×3 |
| Phase 2 `make test` (gateway `-race` 46 tests, backend 55, config, docs) | Pass |
| Phase 2 `make test-integration` / `make test-standalone` | 69/69 / 8/8 pass |
| Phase 2 comparison | `docs/benchmarks/results/2026-12-16T0952Z-phase2-compare/` (+ overhead ×3, rate-limit recheck) |
| Performance objectives | PO-1 partly verified (500 req/s); PO-3 idle verified; PO-4 not met; PO-8 partly met; others not yet applicable |
