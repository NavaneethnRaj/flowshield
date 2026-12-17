# FlowShield

**Adaptive traffic orchestration and overload protection for any HTTP application. Self-hosted, Docker-first, no code changes.**

> **Project status: Phase 5 (control plane) complete.**
> - The gateway runs standalone or managed by the FastAPI control plane.
> - It learns concurrency limits from latency and failures (gradient, AIMD or fixed).
> - It classifies traffic into workloads with priorities, bounded queues, shared budgets, layered
>   rate limits and circuit breakers.
> - Configuration from the control plane is versioned, validated twice and applied atomically
>   without dropping requests. The gateway keeps serving when the control plane is down.
>
> The dashboard comes in Phase 6. Images are built locally (`flowshield-gateway:dev`,
> `flowshield-control-plane:dev`); they are not published to a registry.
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
- Endpoint-aware classification (methods, hosts, route templates, trusted headers), workload
  groups and shared-resource budgets, bounded priority queues with fair scheduling, layered and
  per-client rate limits, circuit breakers, explicit request lifecycle (Phase 4)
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

## Manage gateways from the control plane (Phase 5)

Register applications, then validate, publish and roll back their configuration. Gateways pull
it. See [`docs/integration/control-plane.md`](docs/integration/control-plane.md) and the API
reference [`docs/api/control-plane.md`](docs/api/control-plane.md).

```bash
make dev                                   # includes control plane, its PostgreSQL and the migration job
open http://127.0.0.1:8090/api/docs        # user admin, password in secrets/cp_admin_password
GATEWAY_CONTROL_PLANE_URL=http://control-plane:8090 docker compose up -d --wait gateway
```

## Documentation

| Topic | Location |
|---|---|
| Governing instructions | [`AGENTS.md`](AGENTS.md) |
| Architecture | [`docs/architecture/`](docs/architecture/README.md) |
| Decisions (ADRs) | [`docs/adr/`](docs/adr/README.md) |
| Threat model | [`docs/security/threat-model.md`](docs/security/threat-model.md) |
| APIs (control plane, gateway admin, snapshot schema) | [`docs/api/`](docs/api/README.md) |
| Integration guides | [`docs/integration/`](docs/integration/README.md) |
| Performance objectives | [`docs/architecture/08-performance-objectives.md`](docs/architecture/08-performance-objectives.md) |
| Roadmap and phases | [`docs/phases/roadmap.md`](docs/phases/roadmap.md) |
| Development workflow | [`DEVELOPMENT.md`](DEVELOPMENT.md) |
| Changes | [`CHANGELOG.md`](CHANGELOG.md) |

## Development environment

```bash
make dev               # gateway (:8080) → demo backend, control plane (:8090), Prometheus, Grafana (:3001)
make test              # gateway (race), backend, control plane (PostgreSQL), config and docs checks (in containers)
make test-integration  # end-to-end checks against the running stack
make test-cp-integration  # Phase 5: control plane + gateway, failures, reload under load
make benchmark         # baseline k6 scenarios against the backend without FlowShield
make compare           # direct vs gateway (unrestricted / fixed concurrency / rate limit)
make compare-adaptive  # unprotected vs rate limit vs fixed vs AIMD vs gradient (~95 min)
make compare-traffic   # Phase 4: no queue vs queue vs priority workloads (~35 min)
make stop
```

See [`DEVELOPMENT.md`](DEVELOPMENT.md) for details.
