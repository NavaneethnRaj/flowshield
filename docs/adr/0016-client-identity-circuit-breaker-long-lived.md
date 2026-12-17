# ADR-0016: Client identity, circuit-breaker defaults and long-lived connections

- Status: Accepted
- Date: 2026-12-17
- Phase: 4

## Context

Phase 4 adds:
- per-client rate limits, which must not trust spoofable identifiers;
- circuit breakers, which must distinguish upstream failures from local load shedding;
- a policy for long-lived connections.

Each needs a safe default.

## Decision

### 1. Client identity

- The default identity is the client IP. That is the TCP peer, or the rightmost untrusted
  `X-Forwarded-For` hop when the peer is in `trusted_proxies` (ADR-0013's rule).
- IPv6 addresses are aggregated to /64.
- `client_identity: header:<Name>` is believed **only** when the peer is a trusted proxy. For any
  other peer the gateway falls back to the IP.
- Values are at most 256 bytes and stored only as seeded hashes.
- Route header conditions follow the same rule by default (`header_source: trusted_proxy`).

### 2. Bounded client state

Per-client state is a sharded LRU (`max_clients`, default 100 000) with idle expiry
(`client_idle_ttl`, 5 min). An evicted client restarts with a full bucket.

### 3. Circuit breakers enabled by default

Every upstream has a breaker with conservative thresholds:
- 10 s window, at least 20 requests, failure ratio ≥ 0.5;
- 5 s open duration;
- 3 half-open trials, all of which must succeed.

Only upstream failures count: transport errors, timeouts, and 502/503/504. Gateway rejections,
client cancellations and 4xx never count.

Manual reset and open endpoints exist only on the admin listener, only with an admin token.

### 4. Long-lived connections

WebSocket upgrades and `long_lived` workloads:
- use a separate stream limit, with no concurrency permit;
- never queue;
- end after `max_duration`;
- are excluded from controller samples.

## Alternatives considered

| Option | Why not chosen |
|---|---|
| Trust `X-Forwarded-For` / identity headers from anyone | Trivially spoofed (threat T-08); attackers would get fresh buckets per request |
| Unbounded client map with periodic cleanup | Memory grows with distinct attacker addresses before cleanup (AGENTS.md §8) |
| Breaker disabled by default | During outages, every request would wait for a connect error or timeout, holding capacity and hammering a recovering upstream. With `min_requests` 20 and ratio 0.5, a working upstream with occasional errors is not affected |
| Count 500 as a failure by default | 500 usually means a bug for a specific request, not an unavailable application; it is configurable |
| Let streams hold concurrency permits (Phase 2 behaviour) | A few long streams pin adaptive limits, and their durations distort latency samples |

## Consequences

- **Breaking change:** circuit breakers are on by default. Phase 3 configurations see
  `503 circuit_open` during sustained upstream failure. Disable with
  `FLOWSHIELD_CIRCUIT_BREAKER=false`.
- **Breaking change:** WebSocket connections now count against `limits.long_lived.max_streams`
  (1 000) instead of the upstream concurrency limit.
- **Per-client limits depend on correct `trusted_proxies`.** Behind a load balancer that is not
  listed, every client shares the load balancer's identity.
