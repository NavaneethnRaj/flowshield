# Architecture Decision Records

ADRs record significant decisions, the alternatives considered, the trade-offs
and the consequences. Use [`0000-template.md`](0000-template.md) for new ADRs. Number them
sequentially and never reuse a number. To change a decision, write a new ADR that
supersedes the old one, and update the old one's status.

| ADR | Title | Status |
|---|---|---|
| [0001](0001-go-for-data-plane.md) | Go for the data plane | Accepted |
| [0002](0002-fastapi-for-control-plane.md) | FastAPI for the control plane | Accepted |
| [0003](0003-modular-monorepo.md) | Modular monorepo | Accepted |
| [0004](0004-data-plane-control-plane-separation.md) | Data plane / control plane separation | Accepted |
| [0005](0005-docker-first-deployment.md) | Docker-first deployment | Accepted |
| [0006](0006-in-memory-admission-state.md) | In-memory admission state | Accepted |
| [0007](0007-no-synchronous-db-in-request-path.md) | No synchronous database calls in the request path | Accepted |
| [0008](0008-adaptive-concurrency-algorithms.md) | Adaptive concurrency algorithm selection | Accepted (parameters to be tuned in Phase 3) |
| [0009](0009-bounded-request-queues.md) | Bounded request queues | Accepted |
| [0010](0010-conservative-failure-behaviour.md) | Conservative failure behaviour | Accepted |
| [0011](0011-distributed-scalability-strategy.md) | Distributed scalability strategy | Accepted (direction), detailed design in Phase 8 |
| [0012](0012-demo-backend-fastapi-simulation.md) | FastAPI single-process demo backend with simulated capacity | Accepted (amends 0001, 0005) |
| [0013](0013-phase2-gateway-admission-and-protocol.md) | Phase 2 gateway: immediate rejection, route classes, RFC-conformant framing, file-based admin secret | Accepted |
| [0014](0014-adaptive-concurrency-defaults.md) | Gradient is the default adaptive algorithm; controller design choices | Accepted (amends 0008) |
| [0015](0015-queue-scheduling.md) | One scheduler, per-workload bounded queues, priority with aging and weighted fairness | Accepted (refines 0009) |
| [0016](0016-client-identity-circuit-breaker-long-lived.md) | Client identity, circuit-breaker defaults, long-lived connections | Accepted |
| [0017](0017-configuration-distribution-and-hot-reload.md) | Configuration distribution, atomic hot reload, last-known-good, virtual-host route precedence | Accepted (refines 0004; amends Phase 4 route ordering) |
| [0018](0018-control-plane-security-model.md) | Control-plane security model: Argon2id, sessions, RBAC, append-only audit, network restriction | Accepted |
| [0019](0019-control-plane-data-model-and-versioning.md) | Control-plane data model, drafts, immutable per-application versions, rollback | Accepted |
