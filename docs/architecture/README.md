# FlowShield Architecture

The governing instructions are in [`AGENTS.md`](../../AGENTS.md). This folder holds the
architecture baseline produced in Phase 0.

| Document | Covers |
|---|---|
| [01 — Requirements](01-requirements.md) | Product, functional and non-functional requirements, goodput definition, scope |
| [02 — System overview](02-system-overview.md) | System context, boundaries, component responsibilities, container and deployment architecture, security boundaries |
| [03 — Data plane](03-data-plane.md) | Request pipeline, request lifecycle sequence diagrams, concurrency scopes, adaptive control summary, proxy behaviour, gateway state |
| [04 — Control plane](04-control-plane.md) | Phase 5 (as built): components, data model, configuration lifecycle, compilation, distribution, admin security, deployment |
| [05 — Telemetry](05-telemetry.md) | Metrics, decision events, logs, traces; telemetry lifecycle |
| [06 — Failure scenarios](06-failure-scenarios.md) | Failure modes and conservative behaviour |
| [07 — Core interfaces](07-core-interfaces.md) | Contracts for the ten core components |
| [08 — Performance objectives](08-performance-objectives.md) | Proposed targets and measurement methodology |
| [09 — Simulation environment](09-simulation-environment.md) | Phase 1: compose topology, demo backend capacity model, fault injection, benchmark settings and metric definitions |
| [11 — Adaptive concurrency](11-adaptive-concurrency.md) | Phase 3: controllers (fixed, AIMD, gradient), signals, shared guards, capacity estimation, observe/protect modes, failure behaviour, limitations |
| [12 — Traffic management](12-traffic-management.md) | Phase 4: classification, hierarchical budgets, bounded queues and scheduling, layered and per-client rate limits, circuit breakers, request lifecycle, policies, long-lived connections |
| [10 — Gateway](10-gateway.md) | Phase 2: implemented pipeline, protocol support and unsupported behaviour, configuration and precedence, security, telemetry, failure behaviour; Phase 5 §10: hot reload, control-plane sync, cold start |

Related documents:

- Threat model: [`../security/threat-model.md`](../security/threat-model.md)
- Architecture decision records: [`../adr/`](../adr/README.md)
- Development phases and dependencies: [`../phases/roadmap.md`](../phases/roadmap.md)

Diagrams are written in Mermaid and checked by `make docs-check` (structure and
links) and `make diagrams-check` (renders every diagram with a pinned
Mermaid CLI container).
