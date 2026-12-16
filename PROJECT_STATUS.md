# Project Status

_Last updated: 2026-12-16_

## Current phase

**Phase 0: Architecture and engineering foundation, COMPLETE.**
Waiting for the Phase 1 prompt (Docker infrastructure and simulation environment).

**Next approved development step:** none. Phase 1 starts only when its
phase-specific prompt is received.

## Completed phases

| Phase | Completed | Report |
|---|---|---|
| 0 — Architecture & engineering foundation | 2026-12-16 | [`docs/phases/phase-0-completion.md`](docs/phases/phase-0-completion.md) |

## Implemented functionality

- Documentation and decision baseline only (architecture, ADRs, threat model,
  performance methodology, roadmap).
- Repository foundation: Git repository (`main`), `.gitignore`, `.gitattributes`,
  `.editorconfig`, `Makefile` with documentation checks.
- **No product functionality** (gateway, control plane, dashboard, demo backend) exists.

## Pending functionality

| Area | Phase |
|---|---|
| Compose environment, networks, `.env.example`, demo backend, k6 scenarios | 1 |
| Gateway reverse proxy and foundational protection | 2 |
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

None yet. Deferred by design (not debt): `compose.yaml`, `compose.prod.yaml` and
`.env.example` belong to Phase 1. The canonical configuration JSON Schema belongs to Phase 2.
CI pipeline: Phase 1 or 2.

## Validation status

| Check | Result (2026-12-16) |
|---|---|
| `make docs-check` (pinned `bash:5.2.37` container) | Pass, see completion report |
| `make diagrams-check` (pinned `minlag/mermaid-cli:11.4.2`) | Pass, all diagrams render |
| Negative test: diagram check fails on invalid Mermaid | Pass (fails as expected) |
| Performance objectives | **Proposed only, none verified** |
