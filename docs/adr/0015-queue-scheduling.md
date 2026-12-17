# ADR-0015: One scheduler, per-workload bounded queues, priority with aging and weighted fairness

- Status: Accepted
- Date: 2026-12-17
- Phase: 4
- Refines: ADR-0009 (bounded request queues)

## Context

Phase 4 needs bounded queues with the following properties:
- FIFO order, capacity and maximum wait;
- cancellation and deadlines;
- fair scheduling, priorities and starvation prevention;
- overflow rejection;
- no double forwarding.

Admission is hierarchical (route → workload → budgets → application, see 12 §3). A freed slot
in one scope may therefore be usable by one waiter but not by another.

## Decision

1. **One scheduler per gateway with one waiter queue per workload.** A single mutex guards all
   queues. This makes cross-workload decisions (priority, fairness, "who can use this freed
   slot") atomic and simple to reason about. The lock is taken only when someone waits; the
   fast path is lock-free CAS.
2. **Dispatch:** lowest effective priority level first, then lowest stride pass, then oldest.
   - **Effective level** = configured level minus one per `aging_interval` that the queue's
     oldest waiter has waited. This helps only when higher-priority waiters are younger.
   - **Stride scheduling** uses workload weights.
   - **Heads that cannot use the freed capacity are skipped**, so the scheduler is
     work-conserving.
   - **Starvation guard:** every `starvation_guard`-th grant (default 10) goes to the longest
     waiter regardless of priority. Added after the Phase 4 priority benchmark showed that aging
     does not help when both classes are permanently backlogged: they age at the same rate, and
     batch received 46 of 38 526 requests. With the guard it received 3 473.
3. **Hand-off under the mutex.** The scheduler removes the waiter, attaches the permit and
   signals a buffered channel. A waiter that times out or is cancelled takes the mutex:
   - if it is still queued, it removes itself;
   - otherwise it was granted concurrently, so it releases the permit and returns its error
     without forwarding.
4. **Wake-ups:** permit release (a hook on `Permit`), controller limit increases, and a 250 ms
   safety-net tick.
5. **Defaults keep Phase 3 behaviour:** `admission: reject`. Queueing is opt-in per workload
   (`admission: queue`; 128 waiters; 250 ms max wait). `limits.queue.max_total` (10 000) bounds
   all waiters together.
6. **LIFO is opt-in.** It is available as `queue.strategy: lifo`, which evicts the oldest waiter
   when full. It is not a default, because no benchmark evidence for it exists yet (ADR-0009).
7. **Queue time is excluded from controller RTT** (dispatch-based measurement) and measured
   separately.

## Alternatives considered

| Option | Pros | Cons | Why not chosen |
|---|---|---|---|
| A queue per scope (route, budget, upstream) | Local decisions | A request needs several scopes, so waiting on several queues causes complex wake-ups and lost hand-offs | Correctness risk |
| Go channels as queues | Idiomatic | No O(1) removal of cancelled waiters; no priorities or fairness | ADR-0009 |
| Strict priority without aging | Simple | Low priority can starve indefinitely (bounded only by `max_wait` rejections) | Prompt requires starvation prevention |
| Weighted fair queueing only (no priority levels) | No starvation | Cannot express "interactive before batch" strongly enough | Priority is a stated requirement |
| Per-shard schedulers to reduce lock contention | Scales across cores | Cross-shard fairness and budgets become approximate | Not needed at measured rates; revisit with profiling (Phase 7) |

## Consequences

- One mutex serialises dispatch while waiters exist. Each release does O(workloads) work under
  it (workloads ≤ 256, typically a handful).
- Head-of-line blocking can occur inside one workload that mixes scopes. This is documented, and
  the remedy is splitting workloads.
- Aging trades strict priority for bounded waiting. Operators tune `aging_interval` against
  `max_wait`.
