# ADR-0007: No synchronous database calls in the request path

- Status: Accepted
- Date: 2026-12-16
- Phase: 0

## Context

AGENTS.md §8 forbids database dependencies in the per-request admission path. A
database call per request would add latency, couple gateway availability to
database availability, and become a bottleneck during the surges FlowShield
exists to handle.

## Decision

- The gateway binary has **no database driver** dependency at all.
- Configuration reaches the gateway only as an in-memory snapshot (ADR-0004).
- Telemetry leaves the gateway only by Prometheus pull or asynchronous, bounded,
  drop-on-full channels (logs, optional OTLP).
- Any future feature that needs external state (e.g. distributed budgets, ADR-0011)
  must use asynchronous background synchronisation with a local conservative
  fallback. It must never perform a blocking call per request.
- Enforcement: a dependency check in CI (Phase 2+) fails if `gateway/go.mod`
  gains a SQL/Redis driver without an ADR that supersedes this one.

## Alternatives considered

| Option | Pros | Cons | Why not chosen |
|---|---|---|---|
| Cached DB reads with TTL | Fresher config | Cache misses still block; DB coupling remains | Pull snapshot achieves freshness without coupling |
| Async DB writes of access records | Rich analytics | Large write volume; storage growth | Prometheus aggregates and sampled logs are sufficient |

## Consequences

- Per-request audit or analytics in a database is not offered. Aggregates only.
- Distributed features have to be designed around eventual consistency.
