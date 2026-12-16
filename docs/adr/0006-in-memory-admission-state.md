# ADR-0006: In-memory admission state

- Status: Accepted
- Date: 2026-12-16
- Phase: 0

## Context

Admission decisions happen on every request and must take microseconds. They
depend on in-flight counts, current limits, queue state, token buckets and recent
latency samples, all of which change continuously.

## Decision

All admission state lives **in the gateway process memory**:

- atomics for in-flight counters and current limits;
- short-held mutexes for windowed sample aggregation and queues;
- sharded maps with LRU bounds for keyed rate limiting;
- an immutable configuration snapshot behind `atomic.Pointer`.

State is per gateway instance and is **not persisted**. On restart, limits start at
the configured initial values, or from a persisted last-known-good config when one
exists. Learned limits are re-learned from traffic.

## Alternatives considered

| Option | Pros | Cons | Why not chosen |
|---|---|---|---|
| Redis for counters | Global view across instances | Network round-trip per request; new failure mode in hot path | Violates latency goals; considered only asynchronously in Phase 8 |
| Persist learned limits to disk | Faster warm restart | Stale limits may be wrong after deploys or backend changes; I/O complexity | Re-learning is fast (PO-6) and safer; may revisit as an optional seed |

## Consequences

- Each instance enforces its own limits. Multi-instance behaviour is covered in ADR-0011.
- Memory bounds must be designed explicitly (ADR-0009, NFR-03).
