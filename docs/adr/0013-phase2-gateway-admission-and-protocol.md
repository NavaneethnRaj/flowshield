# ADR-0013: Phase 2 gateway: immediate rejection, route classes, RFC-conformant framing, file-based admin secret

- Status: Accepted
- Date: 2026-12-16
- Phase: 2

## Context

Phase 2 delivers the first data plane: a reverse proxy with fixed concurrency limits, token
buckets, size and connection limits, secure forwarding and telemetry. Queues and adaptive
limits are explicitly out of scope. Several choices made during implementation shape later phases.

## Decisions

1. **Reject immediately when a limit is reached (no waiting).** A request that cannot get a
   concurrency permit receives `503 concurrency_limit` with `Retry-After: 1`. There is no queue
   until Phase 4 introduces bounded queues (ADR-0009). This keeps the Phase 2 admission path
   wait-free (a single CAS loop per scope).
2. **Order of checks:** validation → declared body size → rate limit (route, then global) →
   concurrency (route, then upstream) → proxy. Rate-limited requests never occupy a concurrency
   slot. A token spent by a request later refused for concurrency is not refunded; this is
   simpler, and conservative because it errs towards less admission.
3. **Route classes in Phase 2** (path prefix + optional methods; longest prefix wins; matched on
   the cleaned path). They provide per-endpoint concurrency, rate and body limits now, because
   AGENTS.md §8 forbids assuming identical endpoint costs. They are the hook for Phase 3 per-class adaptive scopes.
4. **No "unlimited" concurrency.** `max_concurrency` ∈ [1, 100 000]. The "unrestricted proxy"
   comparison uses a non-binding 10 000.
5. **HTTP framing follows RFC 9112 rather than being stricter than Go.** Go rejects conflicting
   duplicate `Content-Length`, unknown `Transfer-Encoding` and malformed headers. For
   `Content-Length` + `Transfer-Encoding: chunked` it lets TE win and removes CL (§6.3), and it
   unfolds obs-fold (§5.2). Because the gateway re-serialises every request, the upstream always
   sees exactly the message boundaries the gateway parsed (tested). The remaining desync risk
   sits in front of the gateway (a load balancer preferring CL), which is documented as an integration requirement.
6. **Client body errors are client errors.** A malformed or aborted request body discovered
   while streaming is answered `400 invalid_request` and counted as a rejection, never as an
   upstream error.
7. **Admin token as a file secret** (`FLOWSHIELD_ADMIN_TOKEN_FILE`, Compose `secrets: file:`).
   Compose cannot materialise environment-sourced secrets for read-only containers, and a file
   lets Prometheus use the same token (`credentials_file`) without it appearing in any
   environment listing.
8. **Development Compose default `GATEWAY_MAX_CONCURRENCY=16`** (= demo backend workers); the
   binary default stays 256. The development environment therefore shows protection by default.

## Alternatives considered

| Option | Why not chosen |
|---|---|
| Small built-in wait queue in Phase 2 | Belongs to Phase 4 with full queue semantics (priorities, max wait, cancellation) |
| Reject CL+TE outright by parsing raw bytes in a listener wrapper | Duplicates HTTP parsing in front of `net/http` (new attack surface); RFC-conformant handling plus re-serialisation already prevents gateway↔upstream desync |
| Admin token via environment variable only | Visible in `docker inspect`; cannot be shared with Prometheus without duplicating it |
| Refund rate tokens on concurrency rejection | Extra locking for marginal benefit |

## Consequences

- Under overload with a fixed limit, excess traffic receives fast 503s. Clients must honour
  `Retry-After`, and Phase 4 queues will smooth short bursts.
- Route classes exist in configuration before the control plane. The schema must stay
  backward compatible when Phase 5 manages it.
