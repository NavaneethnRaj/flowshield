# Changelog

All notable changes to this project are documented here.
The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and the project will use [Semantic Versioning](https://semver.org/) from its first release.

## [Unreleased]

### Added — Phase 5: Control plane and configuration management (2026-12-17)

- `control-plane/`: FastAPI service, PostgreSQL 17, SQLAlchemy 2 and Alembic (migration `0001`).
  - Tables: roles, administrators, sessions, applications, hostnames, upstreams, policies,
    budgets, workloads, routes, config versions, gateways, instances, sync events, audit.
  - CHECK constraints, unique and partial indexes, and an append-only audit trigger.
  - OpenAPI at `/api/openapi.json` (UI `/api/docs`), committed copy in
    `docs/api/control-plane.openapi.json`.
- Application registration with hostnames, upstreams, routes, timeouts, protection mode, and
  concurrency, queue, rate-limit and circuit-breaker policies. Drafts are edited per entity or as
  a whole document (optimistic concurrency).
- Lifecycle: validate, then publish an immutable per-application version, activated atomically
  in one transaction.
  - History, structural diff, and rollback (a new version copied from an old one; the draft is
    restored).
  - Invalid configurations are rejected before activation, for the application and for every
    gateway snapshot it is part of.
- Shared, versioned snapshot schema v1: `configs/schema/v1/gateway-snapshot.schema.json`
  (generated) and 47 valid/invalid fixtures, run by both the Go and the Python test suites.
- Distribution: per-gateway credentials (hashed, rotatable, scoped). `register`,
  `GET config` (ETag / `If-None-Match` / 304), `heartbeat`, `ack`; instance tracking (`online`,
  `in_sync`, last acknowledgement).
- Security:
  - Argon2id passwords, expiring revocable sessions, account lockout;
  - RBAC (viewer, operator, admin) with denials audited;
  - login, API and gateway rate limits; client CIDR allowlist;
  - secrets from files; control-plane and gateway upstream allowlists.
- Gateway:
  - atomic hot reload (immutable snapshot plus one pointer swap) with identity-based state
    carry-over (limiters, controllers, breakers, buckets, client tables, pools, queues; retired
    queues still serve their waiters);
  - `internal/cpsync` pull client: jittered polling, exponential back-off, raw-byte SHA-256
    check, acks, heartbeats, atomically persisted last-known-good cache and confirmation;
  - admin `GET /config`; config-sync and reload metrics;
  - reasons `not_configured` (fail closed on cold start) and `no_route`
    (`unmatched_route: reject`);
  - dial-time block of link-local resolved addresses.
- Compose: `control-plane-db` (volume `cpdata`, network `cp-data`), one-shot
  `control-plane-migrate` (migrations plus idempotent bootstrap), `control-plane`
  (127.0.0.1:8090), internal `management` network, `gateway-state` volume, file secrets.
- Make targets: `test-control-plane`, `test-cp-integration`, `cp-migrate`, `schema`,
  `cp-openapi`, `cp-lock`.
- Tests: `scripts/control-plane-test.sh` (90 integration and failure checks) and the k6
  `reload.js` scenario.
- ADR-0017 (distribution and hot reload), ADR-0018 (control-plane security), ADR-0019 (data
  model and versioning). Docs: `04-control-plane` (as built), `docs/api/control-plane.md`,
  `docs/integration/control-plane.md`, threat model §4b.

### Changed — Phase 5

- **Route precedence:** routes with host conditions rank before host-less routes (virtual hosts),
  then by path specificity. Previously path length came first (ADR-0017 §6).
- Upstream and route names must match `[A-Za-z0-9._-]{1,64}`. They are metric labels; found by
  the shared fixtures.
- Gateway configuration may omit upstreams when a control plane is configured (fail closed until
  configured).
- Queue configuration can be replaced at run time; queue stats show `retired`.

### Added — Phase 4: Advanced traffic management (2026-12-17)

- Classification by method, host (incl. `*.` wildcards), path prefix or route template
  (`/api/events/{id}`, `/files/{*}`), and header values (believed only from trusted proxies by
  default). Most-specific-route ranking. Configurable default workload. Metric labels stay bounded.
- Workload groups, named policies and shared-resource budgets with weighted costs. Hierarchical
  all-or-nothing admission (route → workload → budgets → application) with rollback; each scope
  fixed or adaptive.
- `internal/queue`: one scheduler with per-workload bounded queues (FIFO/LIFO), global cap,
  max wait, deadlines, cancellation safety (never forwarded twice), strict priority with aging,
  weighted fair share, a starvation guard (every 10th grant to the longest waiter; added after the
  priority benchmark showed aging alone let batch starve), rejection of waiters when a circuit opens
  and on shutdown.
- Rate limits at gateway, application, route and workload level, with token refunds; per-client
  limits (IP, IPv6 /64, or trusted-proxy header) in a bounded, expiring table.
- `internal/circuit`: per-upstream circuit breakers (closed/open/half-open, min samples, failure
  ratio, recovery interval, bounded trials); `GET /circuits`, `POST /circuits/{upstream}/reset|open`.
- Explicit request lifecycle with checked transitions and `flowshield_requests_terminal_total`.
- Long-lived connections (WebSocket, `long_lived` workloads): stream slots, `max_duration`,
  excluded from controller samples.
- Admin `GET /queues`; status shows workloads, budgets and streams. New reasons: `queue_full`,
  `queue_timeout`, `deadline_exceeded`, `circuit_open`, `client_rate_limited`, `stream_limit`.
- Demo backend `/api/stream` (bounded SSE). k6 `priority` and `burst` scenarios;
  `make compare-traffic`; Compose mounts `./configs` read-only and passes `GATEWAY_CONFIG_FILE`,
  `GATEWAY_ADMISSION`, `GATEWAY_QUEUE_*`, `GATEWAY_CIRCUIT_BREAKER`.
- Docs: `12-traffic-management.md`, ADR-0015, ADR-0016, threat model §4a. Benchmarks:
  `docs/benchmarks/results/2026-12-17T0541Z-phase4-compare/`; report `docs/phases/phase-4-completion.md`.

### Changed — Phase 4

- **Circuit breakers are enabled by default** (`FLOWSHIELD_CIRCUIT_BREAKER=false` disables).
- **WebSocket connections hold a stream slot** (`limits.long_lived.max_streams`) instead of an
  upstream concurrency permit.
- Routes may use `path` (template) instead of `path_prefix`; Phase 2/3 configurations are unchanged otherwise.

### Added — Phase 3: Adaptive concurrency and capacity discovery (2026-12-16)

- `gateway/internal/control`: per-scope concurrency controllers with three algorithms (fixed, AIMD,
  gradient), shared guards (failure ratio, absolute latency target, insufficient samples, cooldown),
  passive capacity estimation (safe concurrency, peak goodput, Little's-law concurrency, kind, confidence,
  freshness), observe and protect modes, staleness hold and idle reset, reconfiguration, and decision events
  with reasons and signal values.
- Adjustable atomic limits in `admission.Limiter`. Controllers for every upstream and for routes with their
  own scope. Rejections are fed as demand evidence; upstream RTT is measured from dispatch.
- Configuration: `limits.concurrency`, `upstreams[].concurrency`, `routes[].concurrency`, and
  `FLOWSHIELD_CONCURRENCY_ALGORITHM/MODE`, `FLOWSHIELD_INITIAL/MIN_CONCURRENCY`, `FLOWSHIELD_LATENCY_TARGET`.
- Telemetry: recommended and enforced limits, bounds, state, limit changes and decisions by reason, capacity
  estimate and confidence, sample age, window latency and baseline, oscillation; `GET :8081/controllers`.
- Deterministic discrete-event simulation tests, a property test, and adaptive gateway integration tests.
- k6 `capacity-shift` scenario; benchmark capture of controller series from Prometheus; `make compare-adaptive`.
- Docs: `docs/architecture/11-adaptive-concurrency.md`, ADR-0014, threat T-17.

### Changed

- **Default concurrency control is now adaptive (gradient, initial 8, bounds 2..256).** Set
  `FLOWSHIELD_CONCURRENCY_ALGORITHM=fixed` for the Phase 2 behaviour. `max_concurrency` is now the
  safety bound (`max_limit`).
- `flowshield_concurrency_limit` gained a `mode` label.
- Smoke test checks `/controllers` and the `flowshield_concurrency_limit` metric. Comparison report title is phase-neutral.

Benchmarks: `docs/benchmarks/results/2026-12-16T1103Z-phase3-{compare,repeat}/`; summary in
`docs/phases/phase-3-completion.md`.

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
