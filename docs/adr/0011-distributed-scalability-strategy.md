# ADR-0011: Distributed scalability strategy

- Status: Accepted (direction); detailed design and validation in Phase 8
- Date: 2026-12-16
- Phase: 0

## Context

Production deployments run several gateway replicas behind a load balancer.
Concurrency limits are per instance (ADR-0006). The question is how instances
share capacity knowledge without putting coordination in the request path
(ADR-0007).

## Decision

Staged approach:

1. **Phase 0–7: independent instances (shared-nothing).** Each instance runs its
   own adaptive controller. Adaptive concurrency is naturally local. Each instance
   observes the latency its own traffic experiences, and the sum of per-instance
   limits converges on what the upstream can sustain, as in widely used
   client-side concurrency-limit libraries. Static budgets (`max_limit`, rate limits) are
   configured **per instance**. Documentation tells operators to divide global
   budgets by replica count.
2. **Phase 8: optional asynchronous coordination via Redis.** Instances periodically
   (e.g. every 1 s) publish usage and in-flight summaries and read peers' summaries
   to rebalance **global budgets** (global rate limits, shared workload budgets).
   Each instance enforces its local share in memory. Redis is never consulted per
   request.
3. **Fallback:** if coordination is unavailable, each instance uses the
   conservative share `global_budget / max(expected_instances, observed_instances)`.

## Alternatives considered

| Option | Pros | Cons | Why not chosen |
|---|---|---|---|
| Central token server per request | Exact global limits | Network hop + SPOF in hot path | Violates ADR-0007 |
| Gossip / CRDT counters between instances | No external store | Membership and complexity cost | Redis is in approved stack and simpler; revisit if Redis is unsuitable |
| Consistent-hash client stickiness | Keyed limits local to one instance | Requires LB cooperation; rebalancing issues | Optional deployment guidance, not a core mechanism |

## Consequences

- Before Phase 8, global rate limits are approximate (per-instance share).
  This is documented as a limitation.
- Instance identity and heartbeat metadata must already be included in gateway
  status reports in Phase 5, so that Phase 8 can build on them.
