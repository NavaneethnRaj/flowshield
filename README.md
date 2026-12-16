# FlowShield

**Adaptive traffic orchestration and overload protection for any HTTP application. Self-hosted, Docker-first, no code changes.**

> **Project status: Phase 2 (universal reverse proxy, fixed limits).**
> The gateway runs standalone or in the development environment and enforces **fixed**
> concurrency limits, rate limits, size and connection limits. Adaptive limits, queues and the
> control plane come in later phases. The image is built locally (`flowshield-gateway:dev`);
> it is not published to a registry.
> See [`PROJECT_STATUS.md`](PROJECT_STATUS.md).

## What it will do

FlowShield runs as a gateway in front of an existing application. During a
traffic surge it admits only as much work as the backend can complete within a
latency objective. A short bounded queue absorbs bursts, and the remaining
requests are rejected quickly and explicitly. The aim is to maximise **goodput**,
meaning successful requests completed within the SLO, rather than to accept as
many requests as possible.

Main features (planned, by phase):

- Universal reverse proxy with secure defaults (Phase 2)
- Fixed, AIMD and gradient-based adaptive concurrency limits, with a capacity
  estimate learned from observed behaviour and a reason recorded for every change (Phase 3)
- Bounded queues, priorities, shared budgets, rate limiting, circuit breaking (Phase 4)
- Control plane with versioned configuration and rollback (Phase 5)
- Dashboard, Prometheus and Grafana (Phase 6)
- Reproducible benchmarks and a development release (Phase 7)
- Optional distributed coordination for multi-instance deployments (Phase 8)

## Protect an existing application (Phase 2)

Build the image, then run it next to your application. No code changes are needed.
See [`docs/integration/standalone.md`](docs/integration/standalone.md).

```bash
docker build -t flowshield-gateway:dev --target runtime gateway/
docker run -d \
  --name flowshield \
  -p 8080:8080 \
  --network application-network \
  -e FLOWSHIELD_UPSTREAM_URL=http://backend:8000 \
  flowshield-gateway:dev
```

## Documentation

| Topic | Location |
|---|---|
| Governing instructions | [`AGENTS.md`](AGENTS.md) |
| Architecture | [`docs/architecture/`](docs/architecture/README.md) |
| Decisions (ADRs) | [`docs/adr/`](docs/adr/README.md) |
| Threat model | [`docs/security/threat-model.md`](docs/security/threat-model.md) |
| Performance objectives | [`docs/architecture/08-performance-objectives.md`](docs/architecture/08-performance-objectives.md) |
| Roadmap and phases | [`docs/phases/roadmap.md`](docs/phases/roadmap.md) |
| Development workflow | [`DEVELOPMENT.md`](DEVELOPMENT.md) |
| Changes | [`CHANGELOG.md`](CHANGELOG.md) |

## Development environment

```bash
make dev               # gateway (:8080) → demo backend, Prometheus, Grafana (http://127.0.0.1:3001)
make test              # unit tests, lint, config and docs checks (in containers)
make test-integration  # end-to-end checks against the running stack
make benchmark         # baseline k6 scenarios against the backend without FlowShield
make compare           # direct vs gateway (unrestricted / fixed concurrency / rate limit)
make stop
```

See [`DEVELOPMENT.md`](DEVELOPMENT.md) for details.
