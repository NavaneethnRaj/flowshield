# ADR-0017: Configuration distribution, hot reload and failure independence

- Status: Accepted (refines ADR-0004)
- Date: 2026-12-17
- Phase: 5

## Context

Phase 5 adds a control plane, and the gateway now receives its routing configuration from it.
ADR-0004 fixed the direction:
- gateways pull authenticated, versioned snapshots;
- they validate again before applying;
- they keep their last-known-good snapshot.

This ADR decides the open details:
- what the snapshot contains;
- how its integrity is checked;
- how a running gateway swaps configuration without dropping or double-admitting requests;
- what a gateway does when it has nothing valid to run.

## Decision

### 1. Snapshot = routing only; local settings are ceilings

A snapshot carries only **routing**:
- `upstreams`, `routes`, `workloads`, `policies` and `budgets`;
- `default_workload` and `unmatched_route`.

Everything else stays **gateway-local** (environment or file):
- listeners, admin, TLS files;
- security: allowed upstream hosts, trusted proxies, allowed hosts, link-local opt-in;
- logging, global rate limit, queue, stream and client-table ceilings.

The snapshot is merged into the local configuration and validated with the same `Validate()` as a
local file, so a remote snapshot can never widen a local ceiling. Remote snapshots may not set
gateway file paths (`tls.ca_file`). Outside development mode, `security.allowed_upstream_hosts`
is mandatory when a control plane is configured.

### 2. Envelope and integrity

```json
{"schema_version": "1", "revision": "<sha256 hex>", "generated_at": "...",
 "applications": [{"name": "shop", "version": 3}], "config": { ... }}
```

- `revision` is the SHA-256 of the **exact bytes** of `config`. The gateway hashes the raw bytes
  (`json.RawMessage`), and the control plane writes the body itself rather than letting the
  framework re-serialise it.
- The revision doubles as the ETag. `If-None-Match` gives `304` when nothing changed.
- An unknown **major** schema version is refused. Unknown fields are refused at every level, on
  both sides.
- Transport security is TLS (required outside development mode), and the gateway credential is
  sent only to the configured URL (no redirects). Signing snapshots with an asymmetric key is
  future work: today a compromised control plane can publish anything the gateway's local
  ceilings allow.

### 3. Pull protocol

`register` → loop every `poll_interval` (default 10 s, ±10 % jitter):
1. Flush a pending ack.
2. `GET /config` with `If-None-Match`.
3. Validate and apply.
4. Persist the last-known-good snapshot.
5. Ack (`applied` or `rejected` with the error).
6. Send a heartbeat (`ok`, `degraded` or `not_configured`).

Failures back off exponentially from the poll interval to a 60 s cap. A rejected revision becomes
the ETag, so it is not downloaded or acknowledged again. `401`/`403` cause re-registration.
Nothing of this runs on the request path.

### 4. Atomic hot reload with identity-based state carry-over

Every configuration-derived object lives in an immutable **snapshot**:
- upstreams, routes, classifier, workloads, budgets;
- controllers, limiters, buckets, breakers, client tables.

A reload builds a new snapshot off the request path and swaps **one atomic pointer**. Each request
loads the pointer once, so it is classified and admitted entirely under one configuration.
In-flight and queued requests keep the objects they hold.

State is carried over by identity (scope name, plus equal settings where behaviour depends on them):

| Object | Kept when | Otherwise |
|---|---|---|
| Limiter (in-flight count) | same scope name | new limiter |
| Controller (learned limit) | same scope name; `Reconfigure` (clamped, event `reconfigured`) when settings change | new controller at `initial_limit` |
| Circuit breaker | same upstream and breaker settings | new (closed) breaker |
| Token bucket / client table | same name and parameters | new (full) bucket / empty table |
| Connection pool | same URL, timeouts, TLS and pool settings | new pool; the old one's idle connections are closed |
| Queue | same workload name (reconfigured in place) | the old queue is **retired**: its waiters are still dispatched, then it is dropped |

Because limiters are reused, a reload never lets pre-reload and post-reload requests each use a
full limit.

### 5. Last-known-good and cold start

- **Last-known-good.** Every applied snapshot is written atomically (temp file, fsync, rename,
  mode 0600) to `FLOWSHIELD_CONFIG_CACHE_FILE`, on a volume. At startup, a valid cache takes
  precedence over the local bootstrap configuration. A corrupt cache (hash mismatch, truncation,
  invalid content) is ignored and logged.
- **Confirmation.** When the control plane later publishes exactly the cached revision, the
  source becomes `control_plane` without a rebuild.
- **Cold start** without any valid configuration (no local upstream, no usable cache): the gateway
  **fails closed**.
  - It starts, `/livez` is OK and `/readyz` is `503 not_configured`.
  - Every proxied request gets `503 not_configured` with `Retry-After`.
  - `flowshield_configured` is 0.

  It never forwards to a guessed destination.

### 6. Virtual hosts take precedence in route matching (amends Phase 4)

Applications are isolated by hostname. The Phase 4 classifier ordered routes by literal path
length first. With that order, a host-less route `/api/` of a *default* application would beat
another application's catch-all `/` bound to `shop.example.com`.

Routes with host conditions now sort **before** host-less routes; path specificity applies
within each group. These are the usual virtual-host semantics (nginx `server_name`, Envoy virtual
hosts). Local configurations that mix host-bound and host-less routes and relied on the old order
must add hosts to the host-less route.

### 7. Dial-time destination check

Validation refuses link-local IP literals. The transport's dialer now also refuses connections
whose **resolved** address is link-local (169.254.0.0/16, fe80::/10), unless
`allow_link_local_upstreams` is set. This closes the gap where an allowed host name resolves to a
cloud metadata address.

## Alternatives considered

| Option | Pros | Cons | Why not chosen |
|---|---|---|---|
| Rebuild everything on reload (fresh limiters) | Simplest | In-flight requests are invisible to new limiters: up to 2× the limit right after a reload; learned limits lost | Violates "never assume unlimited capacity" during reloads |
| Mutate the running objects in place | No pointer swap | Requests could see half-applied changes; every structure needs locking | Not atomic, error-prone |
| Hash a canonical re-serialisation on the gateway | No raw-byte handling | Go and Python canonical JSON differ (floats, escaping) | Raw-byte hash is exact and simple |
| Fail open (forward to the bootstrap upstream) when unconfigured | Traffic flows | May send traffic to the wrong place | ADR-0010: never silently bypass protection |
| Push (control plane → gateway) | Faster propagation | Needs inbound reachability and connection state | ADR-0004 |
| Keep path-length-first ordering; forbid mixing default and host applications | No Phase 4 change | A common topology (one fallback application plus host-mapped ones) unsupported | Virtual-host precedence is the established convention |

## Consequences

- Propagation delay is up to one poll interval plus jitter. In development, the integration test
  uses 2 s.
- Reload cost is proportional to configuration size and happens off the request path. It is
  measured by the reload-under-load tests (Go race test; k6 at 100 req/s across 6 publishes:
  0 failed requests).
- Metric series of removed routes or scopes stay until restart (bounded by configuration
  history). Cleanup is future work.
- A queue retired by a reload keeps the old claims of its waiters. Those waiters are bounded by
  `max_wait`.
- Snapshot signing, long-polling and per-application gateway subsets are possible later
  refinements that do not change this model.
