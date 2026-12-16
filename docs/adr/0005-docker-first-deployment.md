# ADR-0005: Docker-first deployment

- Status: Accepted (profiles amended by [ADR-0012](0012-demo-backend-fastapi-simulation.md): Prometheus/Grafana run in the default profile)
- Date: 2026-12-16
- Phase: 0

## Context

FlowShield must be self-hostable, cloud-independent and installable with a single
`docker run`. Contributors must not need host language runtimes (AGENTS.md §11).

## Decision

- Every component ships a multi-stage Dockerfile producing a minimal non-root
  runtime image with a `HEALTHCHECK` (or a compose healthcheck where the image
  lacks a shell, e.g. distroless — the Go binaries will expose a `healthcheck`
  sub-command for this).
- `compose.yaml` defines the development environment. Optional parts use
  profiles: `monitoring`, `loadtest`, `distributed`. `compose.prod.yaml`
  overlays production-oriented settings.
- Networks follow the design in the [system overview](../architecture/02-system-overview.md#4-container-architecture):
  only the proxy port is published, and management/observability ports bind to `127.0.0.1` in dev.
- All base images and dependencies are pinned. Secrets are injected through the
  environment or files, and `.env.example` documents every variable.
- Tests, linters and doc checks run in containers. The Makefile wraps them.

## Alternatives considered

| Option | Pros | Cons | Why not chosen |
|---|---|---|---|
| Kubernetes-first (Helm) | Production-grade orchestration | Heavy for local dev and evaluation; not required initially | May be added later under `deployments/` |
| Native packages / systemd | Fewer layers | Per-OS packaging work; runtime installs | Contradicts plug-and-play goal |
| Host toolchains for dev | Faster inner loop for some | Environment drift | Allowed as optional convenience, never required |

## Consequences

- Benchmarks run in containers. Resource limits must be set explicitly so that
  results are meaningful (PO reference environment).
- Distroless runtime images have no shell; debugging uses `docker compose exec`
  only on debug variants or uses ephemeral debug containers.
