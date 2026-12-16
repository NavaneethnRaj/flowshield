# ADR-0010: Conservative failure behaviour

- Status: Accepted
- Date: 2026-12-16
- Phase: 0

## Context

A protection system that quietly turns itself off when something breaks is
worse than none, because operators believe they are protected. On the other hand,
a protection system that rejects all traffic on an internal fault causes the
outage it was meant to prevent. AGENTS.md §8 forbids silently bypassing policies.

## Decision

1. **Startup:** invalid or missing mandatory configuration → refuse to start
   (non-zero exit, clear message). Never start without protection.
2. **Runtime config errors:** keep the last-known-good snapshot.
3. **Controller faults:** freeze the limit at the last valid value (clamped), or
   use the static `fallback_limit`. Never fall back to unlimited, and never to zero.
4. **Uncertainty raises protection:** missing samples or low confidence mean no limit
   increases. Errors and SLO breaches mean decreases. Recovery is gradual, from
   the current limit, not a jump to `max_limit`.
5. **External dependencies (control plane, Redis, telemetry backends):** their
   failure never blocks requests. The fallback is local and conservative.
6. **Explicit fail-open only:** an operator MAY configure `failure_mode: open`
   for specific non-critical classes. It is logged at startup at WARN, exposed as a
   metric label, and never the default.
7. **Every fallback is visible:** a metric, a decision event and a log line.

## Alternatives considered

| Option | Pros | Cons | Why not chosen |
|---|---|---|---|
| Fail-open everywhere | Never blocks legitimate traffic on gateway bugs | Silent loss of protection exactly when needed | Violates AGENTS.md §8 |
| Fail-closed everywhere (reject all) | Maximum upstream safety | Gateway bug = total outage | Too destructive; bounded fallback limit is safer |

## Consequences

- A `fallback_limit` must exist in every scope's validated config, with a default
  derived from `min_limit`.
- Fault-injection tests in Phases 3 and 4 must cover F-08 through F-11 and F-17.
