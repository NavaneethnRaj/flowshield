# ADR-0004: Data plane / control plane separation

- Status: Accepted (refined by ADR-0017)
- Date: 2026-12-16
- Phase: 0

## Context

The gateway must keep protecting traffic when management components are down,
and must work standalone (AGENTS.md §6, §10). Management components have very
different availability, latency and security profiles from the request path.

## Decision

1. The **data plane (gateway)** is a self-sufficient process. It holds its complete
   working configuration in memory and needs nothing else at request time.
2. The **control plane** stores, validates, versions and publishes configuration.
   Gateways **pull** compiled snapshots over authenticated HTTP(S) using
   `If-None-Match` and versions, and report their active version.
3. The gateway validates every snapshot again and applies it atomically; on any
   problem it keeps its last-known-good snapshot.
4. Gateway-local configuration (file or env) can pin **safety ceilings** (allowed
   upstream hosts, max limits, timeout ceilings) that the control plane cannot
   exceed.

## Alternatives considered

| Option | Pros | Cons | Why not chosen |
|---|---|---|---|
| Control plane pushes to gateways | Faster propagation | Control plane must reach every gateway (NAT, firewalls); harder auth; push failures leave unknown state | Pull is simpler and failure-tolerant; long-poll can cut latency later |
| Gateway reads DB directly | No extra service | DB in the data plane's dependency set; credentials spread; violates AGENTS.md §8 | Rejected by constraint |
| xDS-style streaming (gRPC) | Industry standard, incremental | Heavy for current needs | Possible future evolution, not justified now |
| Shared config via Redis pub/sub | Fast fan-out | Adds Redis dependency before Phase 8 | Premature |

## Consequences

- Configuration propagation delay is up to one poll interval (default 10 s plus jitter).
- The canonical schema must be versioned. The gateway rejects snapshots with an
  unknown major schema version.
- The control plane never needs inbound access to gateways.
