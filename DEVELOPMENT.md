# Development Guide

Read [`AGENTS.md`](AGENTS.md) and [`PROJECT_STATUS.md`](PROJECT_STATUS.md) before starting work.

## 1. Prerequisites

| Tool | Required | Notes |
|---|---|---|
| Docker Engine with Compose v2 plugin | Yes | All builds, tests and tools run in containers |
| GNU Make | Yes | Wraps container commands |
| Git | Yes | |
| bash | Yes | Scripts under `scripts/` |
| Go / Python / Node on the host | **No** | Optional for editor tooling only |

Verified on: Docker 29.10.1, Docker Compose v5.8.1, Linux 6.8 (12 logical CPUs, 23 GiB RAM).
Images are pulled by pinned tag; the first `make dev` downloads ~1.5 GB.

## 2. Quick start

```bash
make dev        # creates .env with random secrets (first time), builds, starts, waits until healthy
make ps         # service status
make logs SERVICE=demo-backend
make stop       # stop containers (data kept)
make down       # remove containers/networks (named volumes kept)
make clean      # also delete named volumes (Prometheus, Grafana, PostgreSQL data)
```

`docker compose up --build -d` works as well once `.env` exists. It refuses to start
without `.env` because the secrets have no defaults. Create it with `scripts/init-env.sh`
(random secrets, mode 600) or by copying `.env.example` and filling in the three secrets.

| URL (host) | Service | Credentials |
|---|---|---|
| <http://127.0.0.1:3001> | Grafana, dashboard **FlowShield › Demo backend (baseline)** | `admin` / `GRAFANA_ADMIN_PASSWORD` from `.env` |
| <http://127.0.0.1:9090> | Prometheus | none (bound to localhost) |

The demo backend has **no host port**, which matches how an upstream behind FlowShield
will be reached. Use the Make targets below, or `docker compose exec demo-backend python -m demo_backend.cli …`.

### Optional PostgreSQL workload (profile `db`)

```bash
make dev-db                     # starts postgres and recreates the backend with DEMO_DB_MODE=postgres
make dev                        # back to simulated DB mode (postgres keeps running until `make stop`)
```

## 3. Commands

| Command | What it does |
|---|---|
| `make test` | Demo backend unit/API tests and ruff lint (test image), compose config validation, docs check |
| `make test-integration` | Starts the stack and runs `scripts/smoke-test.sh` (57 checks: health, hardening, endpoints, fault injection, Prometheus, Grafana, k6 script validation, graceful shutdown, PostgreSQL profile). `SMOKE_DB=0` skips PostgreSQL |
| `make check` | `make test` + Mermaid diagram rendering |
| `make benchmark` | All 7 k6 scenarios at full length (~17 min) → `docs/benchmarks/results/<ts>-baseline/REPORT.md` |
| `make benchmark-quick` | All scenarios at 20 % length (~4 min) |
| `make benchmark-repeat SCENARIO=overload RUNS=3` | Repeatability runs of one scenario |
| `make backend-status` | Capacity, resource usage, faults, configuration (no secrets) |
| `make fault SPEC='{"latency_multiplier":3,"duration_s":60}'` | Inject faults (see [09 §2.2](docs/architecture/09-simulation-environment.md#22-development-only-fault-injection)) |
| `make fault-clear` / `make backend-reset` | Clear faults / clear faults and reset booking inventory |
| `make lock` | Re-generate hash-pinned Python requirements |
| `make docs-check` / `make diagrams-check` | Documentation checks |

Running a single k6 scenario by hand:

```bash
HOST_UID=$(id -u) HOST_GID=$(id -g) K6_RESULTS_DIR=$PWD/load-tests/out \
  docker compose --profile loadtest run --rm k6 run /load-tests/scenarios/spike.js
```

### Benchmark settings

Capacity, SLO, timeout and duration scale come from `BENCH_*` variables in `.env`. Container
CPU and memory limits come from `*_CPU_LIMIT` / `*_MEMORY_LIMIT`. Defaults and meanings:
[09 — Simulation environment](docs/architecture/09-simulation-environment.md).
Close other heavy workloads on the host while benchmarking, and keep the default k6 limits
(4 CPU) so that the generator is not the bottleneck. Each report shows k6 CPU usage.

## 4. Testing standards

- Every phase adds unit, integration, regression, error-handling, concurrency,
  configuration-validation, security and container-startup tests as applicable.
- Go concurrency-sensitive packages: `go test -race ./...` in the Go build container.
- Adaptive algorithms: deterministic tests with an injected clock and simulated
  upstream. No sleeps.
- Benchmarks follow [`docs/architecture/08-performance-objectives.md`](docs/architecture/08-performance-objectives.md).
  Never report numbers without raw data.

## 5. Coding conventions

### General
- Small, focused packages/modules with explicit responsibilities matching
  [`docs/architecture/07-core-interfaces.md`](docs/architecture/07-core-interfaces.md).
- No speculative abstractions. Introduce an interface only when there are two or more implementations or a test seam needs one.
- Every bound (queue length, key count, timeouts) is configurable, validated and has a safe default.
- Errors: wrap with context, never swallow; closed enumerations for reason codes.
- Structured JSON logging only. Never log bodies, credentials, tokens, cookies or payment data.
- Configuration: environment variables prefixed `FLOWSHIELD_`; secrets only via env or mounted files.

### Go (gateway, demo backend)
- `gofmt`/`goimports`, `go vet`, `staticcheck` (pinned) in containers.
- `context.Context` first parameter for anything that can block.
- No goroutine without a defined exit; no unbounded channels or maps keyed by client input.
- Hot path: avoid allocations where measurable; benchmark with `testing.B` before optimising.

### Python (control plane)
- Python version pinned in Dockerfile; dependencies locked.
- `ruff` (lint + format), `mypy` (strict for new modules), `pytest`.
- Pydantic models for all API I/O; SQLAlchemy 2.x style; Alembic for every schema change.

### TypeScript (dashboard)
- Strict TypeScript; ESLint + Prettier; component tests with Vitest + Testing Library.

### Documentation
- Architectural changes update the relevant `docs/architecture/*` file and add or supersede an ADR.
- Mermaid for diagrams; `make check` must pass.

## 6. Git workflow

- Default branch `main`. Work on `phase-N/<topic>` branches when collaborating.
- Commits: [Conventional Commits](https://www.conventionalcommits.org/) style,
  e.g. `docs(adr): add ADR-0008 adaptive concurrency`, `feat(gateway): …`.
- Commit only validated milestones, and only when authorised. Never push without explicit authorisation.
- Never commit `.env` files or secrets.

## 7. Debugging

- `make logs SERVICE=demo-backend`: JSON logs. The access log is disabled on purpose
  (Prometheus metrics cover traffic). Fault changes are logged at `warning`.
- `make backend-status`: live in-flight and waiting counts per simulated resource.
- A container is unhealthy: run `docker inspect --format '{{json .State.Health}}' flowshield-<service>-1`.
- Prometheus targets: <http://127.0.0.1:9090/targets>.
- Run the tests in a shell: `docker run --rm -it flowshield-demo-backend:test sh`.
- **Connection resets or EOF in k6 under load:** check the file-descriptor limit (`ulimits.nofile`
  in `compose.yaml`). The default 1024 was too low for overload scenarios.
- The backend image has no curl. For ad-hoc HTTP from inside the network, use
  `docker compose exec demo-backend python -c "import urllib.request; print(urllib.request.urlopen('http://127.0.0.1:8000/api/light').read())"`.

If `make diagrams-check` fails, the output shows the Mermaid parse error and the
file. Diagrams can be previewed at <https://mermaid.live> or in an editor with
Mermaid support. Avoid pasting confidential content into online tools.
