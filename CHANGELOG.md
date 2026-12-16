# Changelog

All notable changes to this project are documented here.
The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and the project will use [Semantic Versioning](https://semver.org/) from its first release.

## [Unreleased]

### Added — Phase 1: Docker infrastructure and simulation (2026-12-16)

- `demo-backend/`: FastAPI simulated upstream with a configurable capacity model (worker
  slots, bounded backlog, CPU pool, DB pool, shared resource, downstream), endpoints for
  light, slow, CPU, database, contention, external-API, booking-write and failure workloads,
  optional PostgreSQL mode, Prometheus metrics, and a development-only, token-protected fault
  injection API (slowdown, latency, random errors, unavailability, worker/memory exhaustion,
  reduced downstream/DB capacity). 55 unit/API tests.
- `compose.yaml`: demo backend, Prometheus, Grafana (default), k6 (`loadtest` profile),
  PostgreSQL (`db` profile); internal networks, named volumes, health checks, non-root users,
  read-only filesystems, resource limits, restart policies, graceful shutdown.
- `.env.example` and `scripts/init-env.sh` (random secrets, no default credentials).
- Grafana dashboard "FlowShield · Demo backend (baseline)" and Prometheus scrape config.
- `load-tests/`: k6 scenarios normal, ramp, spike, overload, mixed, degradation, recovery
  (open arrival-rate models) and a results analyser (goodput, timeouts, dropped iterations,
  per-outcome latency, timelines, CPU/memory).
- `scripts/benchmark.sh`, `scripts/smoke-test.sh`; Make targets `dev`, `stop`, `logs`, `test`,
  `benchmark` and more.
- Baseline benchmark results under `docs/benchmarks/results/`.
- Docs: `docs/architecture/09-simulation-environment.md`, ADR-0012, threat T-16.

### Changed

- ADR-0001/ADR-0005 amended by ADR-0012 (demo backend in FastAPI; Prometheus/Grafana in the
  default compose profile). System overview, performance methodology and roadmap updated.

### Added — Phase 0: Architecture and engineering foundation (2026-12-16)

- `AGENTS.md` with the governing master instructions and derived working rules.
- Architecture baseline: requirements, system overview and boundaries, data plane
  and request lifecycle, control plane and configuration lifecycle, telemetry
  lifecycle, failure scenarios, core interface contracts, performance objectives
  and methodology (`docs/architecture/`).
- Threat model (`docs/security/threat-model.md`).
- ADR-0001 … ADR-0011 and ADR template (`docs/adr/`).
- Roadmap with phase dependencies, Phase 0 plan and completion report (`docs/phases/`).
- Repository foundation: `README.md`, `PROJECT_STATUS.md`, `DEVELOPMENT.md`,
  `Makefile` (doc checks), `.gitignore`, `.gitattributes`, `.editorconfig`.
- Documentation validation: `scripts/check-docs.sh` (required files, relative
  links, fences) and `scripts/check-diagrams.sh` (renders all Mermaid diagrams).

No product functionality exists yet.
