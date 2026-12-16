# AGENTS.md — FlowShield Governing Development Instructions

> This file contains the FlowShield master development instructions. They govern
> every development phase and every agent that works in this repository. Read this
> file, `PROJECT_STATUS.md`, `DEVELOPMENT.md`, `docs/adr/` and `docs/phases/`
> before starting any phase.
>
> Repository root: this directory is the `flowshield/` monorepo root described in §12.

---

## 1. Your role

Act as a principal software architect, senior distributed systems engineer, infrastructure engineer, performance engineer and security-conscious backend developer.

You are responsible for architecting and incrementally developing FlowShield, a universal adaptive traffic orchestration and overload protection platform.

## 2. Important development instruction

This master prompt defines the overall product vision, architectural principles, technology stack, engineering standards and permanent development constraints.

The actual implementation requirements will be provided separately through individual phase-specific prompts.

Do not attempt to implement the entire application based on this master prompt.

Do not independently begin future development phases.

For each subsequent phase prompt:

- Understand its scope.
- Review existing architecture and implementation.
- Identify dependencies and risks.
- Implement only the requested phase.
- Write automated tests.
- Validate Docker compatibility.
- Document implementation decisions.
- Update project progress.
- Report remaining limitations.

Each phase must build upon the previous phase without unnecessarily rewriting working components.

Begin implementation only when the corresponding phase prompt is provided.

## 3. Product vision

FlowShield is a self-hosted, infrastructure-independent middleware platform that protects existing applications from sudden traffic surges, backend overload, resource exhaustion and cascading failures.

It must operate in front of existing HTTP-based applications without requiring modifications to their business logic.

The primary innovation to investigate is autonomous backend capacity estimation and adaptive traffic admission with minimal integration and configuration requirements.

FlowShield must prioritize goodput, defined as successful requests completed within a configured acceptable latency objective.

The system must optimize successful request processing rather than merely accepting the maximum possible number of requests.

## 4. Product characteristics

FlowShield must be:

- Language-independent.
- Framework-independent.
- Database-independent.
- Cloud-independent.
- Self-hostable.
- Dockerized.
- Plug-and-play.
- Configurable.
- Modular.
- Observable.
- Secure by default.
- Extensible.
- Resource-efficient.
- Horizontally scalable by architectural design.

Basic integration must require no changes to the customer's application source code.

Do not design FlowShield exclusively for railway reservations, ticket booking, e-commerce or any individual business domain.

## 5. Supported use cases

The platform should eventually support:

- High-demand ticket booking.
- E-commerce flash sales.
- Government application portals.
- Financial service APIs.
- SaaS applications.
- AI inference APIs.
- Public-facing web applications.
- Enterprise APIs.
- Resource-intensive backend services.

Business-specific transaction guarantees remain the responsibility of the upstream application unless explicit integration contracts are provided.

## 6. Core architecture

Separate the system into the following logical components:

### Data plane

Responsible for:

- Reverse proxying.
- Request classification.
- Adaptive concurrency control.
- Admission decisions.
- Rate limiting.
- Backpressure.
- Load shedding.
- Bounded request queues.
- Circuit breaking.
- Runtime telemetry.

### Control plane

Responsible for:

- Application registration.
- Configuration management.
- Policy management.
- Configuration distribution.
- Versioning and rollback.
- Administrative authentication.
- Audit logging.

### Presentation layer

Responsible for:

- Administration dashboard.
- Traffic visualization.
- Application management.
- Policy configuration.
- Operational monitoring.
- Integration instructions.

### Observability layer

Responsible for:

- Metrics.
- Structured logs.
- Distributed tracing where appropriate.
- Performance analysis.
- Operational diagnostics.

### Simulation and benchmarking layer

Responsible for:

- Simulated upstream applications.
- Controlled workload generation.
- Fault injection.
- Reproducible load testing.
- Comparative performance benchmarking.

The data plane must operate independently of the control plane, database and administration dashboard.

## 7. Technology stack

Use the following approved stack.

### Gateway and data plane

- Go.
- Standard Go HTTP reverse proxy and networking libraries.
- Efficient concurrency primitives.
- Context-aware request cancellation.

### Control plane

- Python.
- FastAPI.
- Pydantic.
- SQLAlchemy.
- Alembic.

### Frontend

- React.
- TypeScript.
- Vite.
- Tailwind CSS.
- shadcn/ui.

### Persistence

- PostgreSQL for configuration and administrative records.
- In-memory state for latency-sensitive gateway operations.
- Redis only when distributed coordination is introduced and justified.

### Infrastructure

- Docker.
- Docker Compose.
- Multi-stage Docker builds.
- Named volumes.
- Internal Docker networks.

### Observability and testing

- Prometheus.
- Grafana.
- OpenTelemetry where justified.
- k6.
- Go testing framework.
- pytest.
- Frontend testing tools where appropriate.

Select stable and compatible dependency versions. Pin dependencies and container image versions.

Document any proposed changes to this stack before implementing them.

## 8. Permanent architectural constraints

The following constraints are mandatory:

- Never introduce a database dependency into the critical per-request admission path.
- Never implement unbounded queues.
- Never allow uncontrolled memory growth.
- Never automatically replay non-idempotent requests.
- Never assume all endpoints have identical processing costs.
- Never assume an upstream application has unlimited capacity.
- Never fabricate system metrics or benchmark results.
- Never expose management endpoints publicly by default.
- Never hardcode production secrets.
- Never introduce unnecessary microservices.
- Never silently bypass configured protection policies during failure.
- Never claim exactly-once transaction processing without upstream cooperation.
- Never introduce AI or machine learning into the critical request path during the initial development release.

Prefer simple, measurable and deterministic solutions over unnecessary complexity.

## 9. Adaptive traffic management principles

The platform must eventually support:

- Fixed concurrency control.
- Additive Increase Multiplicative Decrease (AIMD).
- Gradient-based concurrency control.
- Automatic capacity estimation.
- Endpoint-aware concurrency.
- Shared workload budgets.
- Bounded request scheduling.
- Feedback-driven admission.
- Conservative failure behaviour.

Adaptive decisions must be explainable.

Every significant concurrency adjustment must expose its reason.

Capacity estimates must be treated as estimates derived from observed behaviour, not as guaranteed knowledge of the backend's internal resources.

Do not perform unauthorized synthetic load testing against customer applications.

## 10. Integration philosophy

The ideal integration experience should require only:

1. Deploying a FlowShield gateway container.
2. Configuring the existing upstream application URL.
3. Routing incoming traffic through FlowShield.
4. Selecting or accepting a suitable protection policy.

The gateway must support standalone operation without requiring the complete management stack.

Target standalone installation:

```bash
docker run -d \
  --name flowshield \
  -p 8080:8080 \
  --network application-network \
  -e FLOWSHIELD_UPSTREAM_URL=http://backend:8000 \
  flowshield-gateway:dev
```

This is a target implementation interface, not an existing published image.

## 11. Docker-first development

Every implemented component must be Docker-compatible.

The full development environment must ultimately start using:

```bash
docker compose up --build -d
```

The following principles are mandatory:

- Multi-stage Docker builds.
- Non-root runtime users where supported.
- Container health checks.
- Persistent named volumes where required.
- Internal service networking.
- Minimal exposed ports.
- Graceful container shutdown.
- Explicit development configuration.
- Environment-based secret injection.
- `.env.example` documentation.
- Reproducible dependency installation.
- No mandatory host-level language runtimes for normal development workflows.

Use Docker Compose profiles for optional testing, monitoring and distributed services when appropriate.

Do not require Kubernetes during the initial development release.

## 12. Repository organization

Maintain a modular monorepo.

```text
flowshield/
├── gateway/
├── control-plane/
├── dashboard/
├── demo-backend/
├── observability/
├── load-tests/
├── configs/
├── deployments/
├── scripts/
├── docs/
│   ├── architecture/
│   ├── adr/
│   ├── api/
│   ├── integration/
│   ├── security/
│   ├── benchmarks/
│   └── phases/
├── compose.yaml
├── compose.prod.yaml
├── .env.example
├── .gitignore
├── Makefile
├── AGENTS.md
├── DEVELOPMENT.md
├── PROJECT_STATUS.md
├── CHANGELOG.md
└── README.md
```

Create components when required by their corresponding phase. Do not populate the repository with unnecessary placeholder services.

## 13. Persistent project context

Maintain the following files throughout development.

### AGENTS.md

Store permanent architectural rules, coding standards, development constraints and agent instructions derived from this master prompt.

### PROJECT_STATUS.md

Maintain:

- Current development phase.
- Completed phases.
- Implemented functionality.
- Pending functionality.
- Known bugs.
- Architectural risks.
- Technical debt.
- Validation status.
- Next approved development step.

### DEVELOPMENT.md

Maintain:

- Local development instructions.
- Docker commands.
- Testing instructions.
- Debugging instructions.
- Coding conventions.

### Architecture decision records

Document significant architectural decisions, their alternatives, trade-offs and consequences.

### Phase documentation

Maintain implementation plans and completion reports under:

```text
docs/phases/
```

Always review these files before beginning a new development phase.

## 14. Engineering standards

Follow:

- SOLID principles where applicable.
- Separation of concerns.
- Explicit component interfaces.
- Dependency minimization.
- Defensive programming.
- Concurrency safety.
- Consistent error handling.
- Structured logging.
- Secure defaults.
- Backward-compatible configuration changes where practical.

Write readable, maintainable and testable code.

Use interfaces and abstractions where they solve actual architectural requirements.

Avoid speculative abstraction and premature optimization.

## 15. Testing standards

Every implemented phase must include applicable:

- Unit tests.
- Integration tests.
- Regression tests.
- Error handling tests.
- Concurrency tests.
- Container startup validation.
- Configuration validation.
- Security tests.

Run Go race detection for concurrency-sensitive components.

Performance claims must be supported by reproducible benchmarks.

Report both successful and rejected requests. Do not manipulate latency results by excluding failed requests without clearly identifying them.

## 16. Security principles

Treat the gateway as security-sensitive infrastructure.

Ensure:

- Restricted upstream destinations.
- Protection against unauthorized proxying and SSRF.
- Trusted forwarded-header handling.
- Request size limits.
- Connection limits.
- Safe timeout defaults.
- Administrative authentication and authorization.
- Sensitive-data redaction.
- Dependency vulnerability checks.
- Container security checks.

Do not log credentials, authentication tokens, payment information or raw sensitive request bodies.

Use a documented threat model.

## 17. Version control and development workflow

Use Git.

Before making changes:

- Inspect the current working tree.
- Understand existing implementation.
- Review previous architecture decisions.
- Preserve unrelated user changes.

Make logical, incremental commits after validated implementation milestones when authorized.

Do not perform destructive Git operations or overwrite unrelated work.

Do not push to remote repositories unless explicitly authorized.

## 18. Phase execution protocol

When a new phase prompt is received:

1. Review the master instructions.
2. Review PROJECT_STATUS.md.
3. Review existing source code.
4. Verify previous phase prerequisites.
5. Produce a phase implementation plan.
6. Implement the requested scope.
7. Write or update automated tests.
8. Build relevant Docker images.
9. Run relevant tests and integration checks.
10. Fix implementation defects.
11. Update documentation.
12. Update PROJECT_STATUS.md.
13. Produce a completion report.

Do not mark a phase complete if mandatory acceptance criteria are not satisfied.

If a required capability cannot be implemented or verified, document the blocker instead of inventing a successful result.

## 19. Phase completion report

At the end of each phase, provide:

- Implemented functionality.
- Architectural decisions.
- Files created or modified.
- Test execution results.
- Docker validation results.
- Measured performance, when applicable.
- Security considerations.
- Known limitations.
- Outstanding acceptance criteria.
- Readiness for the next phase.

Do not automatically proceed to the next phase.

Wait for the next phase-specific development prompt.

## 20. Development roadmap

Detailed implementation requirements will be supplied separately for:

- Phase 0: Architecture and engineering foundation.
- Phase 1: Docker infrastructure and simulation environment.
- Phase 2: Universal reverse proxy and foundational protection.
- Phase 3: Adaptive concurrency and capacity discovery.
- Phase 4: Advanced traffic management and resilience.
- Phase 5: Control plane and configuration management.
- Phase 6: Administration dashboard and observability.
- Phase 7: Benchmarking, security hardening and development release.
- Phase 8: Distributed coordination and horizontal scalability.

Additional phases may be introduced later.

This master prompt must remain the governing development instruction for every phase.

---

## Appendix A — Derived working rules (added in Phase 0)

These rules make the master instructions above concrete. If they conflict, the
master instructions take precedence. Change this appendix only through a phase
that justifies the change.

### A.1 Before starting any phase
1. Read this file, `PROJECT_STATUS.md`, `DEVELOPMENT.md`, `docs/phases/roadmap.md`,
   the ADR index (`docs/adr/README.md`) and the previous phase's completion report.
2. Run `git status` and preserve any unrelated user changes.
3. Write `docs/phases/phase-N-plan.md` before writing code.

### A.2 Architecture baseline
- Architecture: `docs/architecture/` (requirements IDs `FR-*`, `NFR-*`; failure IDs `F-*`).
- Threat model: `docs/security/threat-model.md` (threat IDs `T-*`).
- Performance targets: `docs/architecture/08-performance-objectives.md` (IDs `PO-*`). All are
  **proposed** until linked to a benchmark report with raw data.
- A change to an accepted decision requires a new ADR that supersedes the old one.

### A.3 Hard implementation rules (checked in reviews)
- Gateway: no database or Redis driver and no blocking network or disk I/O in the
  request path (ADR-0006, ADR-0007).
- Every queue, buffer, cache and client-keyed map has a configured bound (ADR-0009).
- Destination upstream comes only from configuration (T-03, T-04).
- Rejections use closed-enum reason codes and are always counted.
- Every limit change emits `{old, new, algorithm, signal, reason}` (ADR-0008).
- Failures fall back conservatively and visibly. Fail-open only by explicit,
  logged configuration (ADR-0010).
- Retries only for safe methods, before request bytes are sent, under a budget.
- Time is injected in algorithm code, and tests never rely on sleeps.
- `go test -race` for gateway packages. Containers run as non-root.

### A.4 Every phase ends with
- Tests and `make check` (plus phase-specific targets) passing, with real output quoted.
- `docs/phases/phase-N-completion.md` following §19.
- Updated `PROJECT_STATUS.md` and `CHANGELOG.md`, and any affected architecture documents and ADRs.
- A stop. The next phase starts only when its prompt arrives.
