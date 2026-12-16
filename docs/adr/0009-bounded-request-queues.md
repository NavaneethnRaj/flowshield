# ADR-0009: Bounded request queues

- Status: Accepted
- Date: 2026-12-16
- Phase: 0

## Context

Queueing smooths short bursts, but unbounded queues turn overload into
latency collapse and memory exhaustion. Requests that wait past the client's patience
waste upstream capacity when they are finally served (AGENTS.md §8).

## Decision

- Every queue has a **maximum length** and a **maximum wait time**, both required,
  with validated ceilings. Defaults are conservative: length ≈ the scope's limit,
  max wait a fraction of `latency_slo` (e.g. 25 %).
- Queues are per scope/class, so that a cheap endpoint is not stuck behind an
  expensive one.
- Dequeue policy: FIFO by default; priority-aware in Phase 4. Adaptive LIFO under
  sustained overload is considered in Phase 4 and requires benchmark evidence.
- A waiter leaves the queue promptly on context cancellation, max wait,
  shutdown or queue drain. A slot handed to a waiter that has already left goes back to the next waiter.
- A full queue gives an immediate `503 queue_full` with `Retry-After`.
- Other client-input-keyed structures (rate-limit keys) follow the same bounded
  principle via LRU caps.

## Alternatives considered

| Option | Pros | Cons | Why not chosen |
|---|---|---|---|
| No queue (reject immediately) | Simplest, lowest latency | Rejects harmless micro-bursts, lowering goodput | Queueing with a short max wait improves goodput |
| Unbounded queue | Never rejects | Memory exhaustion; latency collapse | Forbidden |
| Length-only bound | Simple | Long waits at low throughput | Wait-time bound is needed for SLO |
| Go buffered channel as queue | Idiomatic | No O(1) removal of cancelled waiters; no priorities | Custom waiter list with mutex is required |

## Consequences

- Rejections occur earlier and more often than in an unbounded design. This is
  intended, visible in metrics, and justified by goodput (PO-2, PO-5).
