# Changelog

All notable changes to this project are documented here.
The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and the project will use [Semantic Versioning](https://semver.org/) from its first release.

## [Unreleased]

### Added — Phase 2: Universal reverse proxy (2026-12-16)

- `gateway/`: Go reverse proxy (`flowshield-gateway`) with HTTP/HTTPS upstreams, streaming,
  connection pooling, keep-alive, client cancellation, deadlines, graceful shutdown and request IDs;
  fixed concurrency limits (upstream and per route) with atomic accounting; token-bucket rate
  limits (global and per route); body-size and connection limits; 429/503/413 with
  `X-FlowShield-Reject-Reason` and JSON bodies; anti-open-proxy rules; trusted-proxy-aware forwarded
  headers; upstream allowlist and link-local block; TLS verification; log redaction; separate,
  token-protected admin listener; Prometheus metrics separating gateway rejections from upstream errors.
- Configuration via `FLOWSHIELD_*` environment variables and strict YAML (`configs/gateway.example.yaml`),
  validated before start (`flowshield-gateway validate`).
- Gateway Dockerfile (distroless, non-root, 13 MB) and Compose service; Prometheus scrapes it with a
  file-based bearer token (`secrets/gateway_admin_token`).
- Tests: 46 Go tests (62 with subtests) passing with `-race`, microbenchmarks, standalone `docker run`
  test, smoke-test gateway checks.
- `scripts/compare.sh` / `make compare`: direct vs unrestricted proxy vs fixed concurrency vs static
  rate limit; `overhead` k6 scenario; k6 counts FlowShield rejections separately.
- Docs: `docs/architecture/10-gateway.md`, `docs/integration/standalone.md`, ADR-0013, threat-model
  Phase 2 status.

### Changed

- `scripts/init-env.sh` appends missing secrets to an existing `.env` and creates `secrets/`.
- k6 output: per-request "Request Failed" warnings are counted instead of stored.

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
