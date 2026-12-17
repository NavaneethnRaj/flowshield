# Project Status

_Last updated: 2026-12-17_

## Current phase

**Phase 5: Control plane and configuration management, COMPLETE.**

**Next approved development step:** Phase 6 (administration dashboard and observability), from the
repo-root `phase6` prompt file, per the user's instruction to continue with the next phase file
after each phase completes.

## Completed phases

| Phase | Completed | Report |
|---|---|---|
| 0 — Architecture & engineering foundation | 2026-12-16 | [`docs/phases/phase-0-completion.md`](docs/phases/phase-0-completion.md) |
| 1 — Docker infrastructure & simulation | 2026-12-16 | [`docs/phases/phase-1-completion.md`](docs/phases/phase-1-completion.md) |
| 2 — Universal reverse proxy | 2026-12-16 | [`docs/phases/phase-2-completion.md`](docs/phases/phase-2-completion.md) |
| 3 — Adaptive concurrency & capacity discovery | 2026-12-16 | [`docs/phases/phase-3-completion.md`](docs/phases/phase-3-completion.md) |
| 4 — Advanced traffic management & resilience | 2026-12-17 | [`docs/phases/phase-4-completion.md`](docs/phases/phase-4-completion.md) |
| 5 — Control plane & configuration management | 2026-12-17 | [`docs/phases/phase-5-completion.md`](docs/phases/phase-5-completion.md) |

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
- Phase 3: adaptive concurrency controllers (fixed, AIMD, gradient default) per upstream/route
  scope, shared conservative guards, passive capacity estimator, protect/observe modes, decision
  events (`/controllers`, logs, metrics), `capacity-shift` scenario, adaptive comparison tooling.
- Phase 4: endpoint-aware classification (methods, hosts, route templates, trusted headers),
  workload groups, policies, shared budgets with weighted costs, bounded priority queues with
  aging, a starvation guard and fair share, layered and per-client rate limits, circuit breakers
  with manual control, explicit request lifecycle, long-lived connection policy.
- Phase 5:
  - FastAPI control plane (PostgreSQL 17, SQLAlchemy 2, Alembic):
    - application registration (hostnames, upstreams, routes, policies, workloads, budgets,
      protection mode);
    - draft → validate → publish (immutable per-application versions, atomic activation),
      history, diff, rollback;
    - gateway credentials, registration, heartbeats and acknowledgements;
    - Argon2id authentication, sessions, RBAC, append-only audit, rate limits, network
      restriction;
    - OpenAPI.
  - Shared snapshot schema v1 with cross-validated fixtures.
  - Gateway:
    - atomic hot reload with state carry-over;
    - control-plane pull client with last-known-good cache;
    - fail-closed cold start;
    - virtual-host route precedence;
    - dial-time link-local guard.
- Not yet: dashboard, retries (deferred), distributed coordination.

## Pending functionality

| Area | Phase |
|---|---|
| Safe retries (FR-DP-16; not in the Phase 4 prompt) | later phase, to be scheduled |
| Dashboard and observability | 6 |
| Benchmarks, security hardening, development release | 7 |
| Distributed coordination | 8 |

## Known bugs

None open. Phase 3 limitations (gradient settling point after slowdowns, observe-mode
recommendation bias, state carry-over) are documented in the Phase 3 report §8.

## Architectural risks

| Risk | Impact | Mitigation / owner phase |
|---|---|---|
| Latency-signal noise destabilises adaptive limits | Oscillation, lower goodput | Windowing, min samples, simulated-time tests (3, done); benchmark reversals 7–22 per run with goodput at capacity. Settling-point variance open |
| Mixed-cost endpoints under one scope | Limit dominated by slow endpoint | Per-class scopes and weights (2–4) |
| Go GC tail latency at high RPS | PO-1/PO-8 misses | Allocation discipline, `GOMEMLIMIT`, measurement (2, 7) |
| Config schema drift between Go and Python validators | Rejected configs, unsafe acceptance | Mitigated (5): generated JSON Schema + 47 shared fixtures run by both suites; drift already caught one gap (upstream/route name format) |
| Compromised control plane | Traffic redirected within the gateway's local allowlist | Gateway-local allowlist mandatory outside development; snapshots unsigned (future: signing) |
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
- Gradient may settle at 58–72 after a slowdown instead of ≈ 36 (latency target bounds it);
  needs a faster baseline re-learn (Phase 4/7).
- No best-limit sweep for PO-6; overload tested at 2×, not 3×; most Phase 3 comparisons n = 1.
- Phase 4: PO-5 queue-wait bound missed once (p99 326.9 ms vs 260 ms); n = 1 per run; no 1 h soak (PO-3).
- Scheduler head-of-line blocking inside a workload that mixes scopes (documented).
- Admin token file is 0644 inside a 0700 directory (development only). The same applies to the
  Phase 5 file secrets (`cp_*`).
- Phase 5:
  - `mypy` not run on the control plane;
  - control-plane rate limits are per process (2 uvicorn workers);
  - the audit table can be truncated by the database owner (separate migration and runtime roles
    planned for Phase 7);
  - metric series of removed routes or scopes persist until restart;
  - snapshots are not signed;
  - no audit retention or export;
  - the Docker test stage skips `TestShippedConfigFilesLoad` (`configs/*.yaml` are not in the
    gateway build context; it passes on a checkout).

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
| Phase 3 `make test` (gateway `-race` 72 tests incl. simulation suite, backend 55, config, docs) | Pass |
| Phase 3 `make test-integration` / `make test-standalone` | 72/72 / 8/8 pass |
| Phase 3 comparison | `docs/benchmarks/results/2026-12-16T1103Z-phase3-compare/` (+ capacity-shift ×3 repeats) |
| Phase 4 `make test` (gateway `-race` 118 tests incl. queue/chaos stress, backend 56, config, docs) | Pass |
| Phase 4 `make test-integration` / `make test-standalone` | 77/77 / 8/8 pass |
| Phase 4 comparison | `docs/benchmarks/results/2026-12-17T0541Z-phase4-compare/` (priority with and without starvation guard) |
| Phase 5 `make check` (gateway `-race` 135 tests incl. reload, sync and shared fixtures; backend 56; control plane 97 on PostgreSQL 17; compose config; docs; diagrams) | Pass |
| Phase 5 `make test-cp-integration` | 90/90 pass (incl. k6 reload under load: 4 501 requests, 0 failed, 6 reloads) |
| Phase 5 `make test-integration` / `make test-standalone` | 78/78 / 8/8 pass |
| Performance objectives | PO-5 partly (5 of 6 queued runs within bound); PO-1 partly verified (500 req/s); PO-2 partly (2×); PO-3 idle verified; PO-4 not met; PO-6 partly; PO-7 verified (n = 1); PO-8 partly (gradient, 2×); others not yet applicable |
