# FlowShield Threat Model

Status: **Baseline (Phase 0); implementation status per phase in §4, §4a, §4b** · Method: asset/boundary analysis with STRIDE categories · Last reviewed: 2026-12-17

The threat model is reviewed at the end of every phase that adds an attack
surface. Each phase report states which threats it mitigated and how this was
tested.

## 1. Assets

| Asset | Why it matters |
|---|---|
| A1 Upstream availability | The thing FlowShield exists to protect |
| A2 Gateway availability | A failed gateway takes the application down with it |
| A3 Gateway configuration | Controls where traffic goes and how much is admitted |
| A4 Control-plane credentials & admin accounts | Grant control over A3 |
| A5 In-transit request data | May contain credentials, personal data, payment data |
| A6 Internal network reachability | The gateway sits on networks clients cannot reach |
| A7 Telemetry & logs | Can leak A5 data if done carelessly |

## 2. Trust boundaries

See the diagram in [`../architecture/02-system-overview.md` §5](../architecture/02-system-overview.md#5-security-boundaries-trust-zones).

| ID | Boundary | Assumption |
|---|---|---|
| TB1 | Client → proxy listener | Every byte is attacker-controlled |
| TB2 | Gateway → upstream | Only configured destinations; upstream is trusted to be the customer's app but may be slow or broken |
| TB3 | Gateway ↔ control plane | Mutually untrusted networks; authenticated pull, TLS in production |
| TB4 | Prometheus → admin listener | Internal network only; not exposed to clients |
| TB5 | Operator → dashboard/control plane | Authenticated, role-checked, audited |

## 3. Threats

Legend — Likelihood / Impact: L = low, M = medium, H = high. Phase = where the
mitigation is implemented and tested.

| ID | Threat | STRIDE | Boundary | L / I | Mitigations | Phase | Residual risk |
|---|---|---|---|---|---|---|---|
| T-01 | **Volumetric denial of service** (request floods) against the gateway | D | TB1 | H / H | Fast, cheap rejections; per-key and global rate limits; concurrency limits; connection limits; rejection log rate-limiting. A network-layer DDoS still needs upstream protection (CDN/scrubbing). | 2, 4 | Gateway cannot absorb floods larger than its own network/CPU; documented. |
| T-02 | **Gateway resource exhaustion** (slowloris, huge headers, large bodies, many idle connections, log flooding) | D | TB1 | H / H | `ReadHeaderTimeout`, `ReadTimeout`, `IdleTimeout`, `MaxHeaderBytes`, body limit via `MaxBytesReader`, `max_connections` listener limit, bounded goroutines per connection, `GOMEMLIMIT`, container memory/CPU limits, sampled logging. | 2 | Tuning needed per deployment. |
| T-03 | **SSRF** — attacker causes the gateway to connect to internal destinations | S, I, E | TB1→TB2 | M / H | Destination taken only from configuration. Absolute-form request URIs and `Host` header never select the upstream. No redirect following. Upstream URL validated at config time (scheme allowlist `http`/`https`, no userinfo); optional denylist of link-local/metadata ranges (e.g. `169.254.169.254`). | 2 | A malicious *admin* could configure an internal upstream → covered by T-11 controls. |
| T-04 | **Unauthorised proxying / open proxy** (CONNECT tunnelling, proxy-style requests to arbitrary hosts) | E | TB1 | M / H | `CONNECT` rejected (405). Absolute-form URIs to foreign hosts rejected (400). Optional `allowed_hosts` check on `Host`. Regression tests assert no egress to non-configured hosts. | 2 | — |
| T-05 | **Configuration compromise** (tampered file, malicious control-plane response, MITM) | T | TB3 | L / H | Authenticated pull with per-gateway token; TLS required outside development; content hash verified; gateway-side validation with hard bounds (e.g. `max_limit` ceiling, timeout ceilings); config file mounted read-only; last-known-good kept. | 5 | Compromise of the control plane itself → T-11. |
| T-06 | **Sensitive data leakage** via logs, metrics, status endpoint, error pages | I | all | M / H | Bodies never logged; redaction of `Authorization`, `Cookie`, `Set-Cookie`, `Proxy-Authorization`, configured headers/query params; metric labels from config/enumerations only; generic error bodies; `/status` shows no secrets; secrets never in audit records. Tests assert redaction. | 2, 5 | Custom headers containing secrets must be added to the redaction list by operators. |
| T-07 | **HTTP request smuggling / desync** (CL.TE, TE.CL, duplicate CL, obs-fold) | T, E | TB1→TB2 | M / H | Go `net/http` parsing (rejects duplicate conflicting CL, unknown TE, invalid syntax; resolves CL+TE and obs-fold per RFC 9112); requests are re-serialised by the Go transport, not passed through raw; hop-by-hop headers stripped; tests assert gateway↔upstream framing agreement (ADR-0013). Front load balancers must reject CL+TE. | 2 | Discrepancies between a third-party front LB and Go remain possible; documented in the integration guide. |
| T-08 | **Spoofed forwarded headers** (`X-Forwarded-For`, `X-Real-IP`, `Forwarded`) to evade rate limits or forge client identity | S | TB1 | H / M | Incoming forwarding headers ignored unless the TCP peer is in `trusted_proxies` (CIDR list, empty by default); client IP for rate limiting taken from the rightmost untrusted hop; gateway rebuilds forwarding headers. | 2, 4 | Misconfigured `trusted_proxies` re-opens the risk; warn at startup when set to broad ranges. |
| T-09 | **Queue exhaustion** — attacker fills queues so legitimate requests time out | D | TB1 | M / H | Bounded queue length and max wait; rate limiting *before* queueing; per-class queues so one endpoint cannot starve others; priority/weights (Phase 4); cancelled waiters removed immediately. | 4 | Distributed attackers within rate limits can still compete for capacity; that is inherent to the problem. |
| T-10 | **Retry amplification** — gateway or client retries multiply load during incidents | D | TB2 | M / H | Gateway retries off by default; only safe methods, only before request bytes are sent, bounded retry budget (≤ 10 %), deadline-aware; `Retry-After` with jitter on rejections; circuit breaker prevents hammering a failed upstream. Non-idempotent requests are never replayed. | 4 | Client-side retry behaviour is outside FlowShield's control. |
| T-11 | **Control-plane compromise** (stolen admin credentials, injection, privilege escalation) | S, T, E | TB5 | L / H | Not exposed publicly by default; strong password hashing; RBAC; audit log; parameterised queries via SQLAlchemy; input validation via Pydantic; bearer tokens, no cookies (no CSRF surface); rate-limited login; gateway tokens scoped to config pull only; gateway-side hard bounds limit what a malicious config can do (cannot disable `max_connections` etc. beyond ceilings); dependency scanning. | 5, 7 | A full admin compromise can redirect traffic to any destination the gateway can reach; operators may pin allowed upstream hosts in the gateway's local file (overrides control plane). |
| T-12 | **Admin/metrics endpoint exposure** | I, D | TB4 | M / M | Admin listener on a separate port, never published by default; bound to internal network; `/status` read-only; optional auth token. | 2 | — |
| T-13 | **Supply-chain / container risk** | T, E | build | L / H | Pinned dependencies and image digests/tags; minimal (distroless/slim) runtime images; non-root users; read-only root filesystem where possible; `govulncheck`, `pip-audit`, `npm audit`, image scanning (e.g. Trivy) in Phase 7. | 1–7 | — |
| T-14 | **Header/response injection** via reflected values in rejection responses | T | TB1 | L / M | Rejection bodies are static templates; no request data reflected; reason codes from closed enumeration. | 2 | — |
| T-17 | **Adversarial manipulation of adaptive limits**: clients send deliberately slow or expensive requests (or a slow-responding endpoint is targeted) to inflate latency and drive a shared scope's limit down, denying service to others | D | TB1→TB2 | M / M | Per-route scopes isolate expensive endpoints; `min_limit` floor; gateway rejections never count as failures; rate limits; decision events expose the cause. Per-client limits in Phase 4 | 3 | Within one shared scope, the attack can still reduce the limit to `min_limit` while it lasts |
| T-16 | **Development fault-injection API reachable in a real deployment** (demo backend `/admin`) | T, D | internal | L / M | Router mounted only when `DEMO_ENV=development` (production default); constant-time token check (`DEMO_ADMIN_TOKEN`, random per `.env`); backend has no published port; tests assert 404 in production mode and 401 without token. The demo backend is never a production component. | 1 | Anyone on the internal dev network with the token can degrade the demo backend; this is by design. |
| T-15 | **Distributed coordination tampering** (Redis) | T, D | internal | L / M | Redis internal-only, authenticated; data plane treats Redis as advisory with conservative local fallback (ADR-0011). | 8 | — |

## 4. Phase 2 implementation status (gateway)

| Threat | Implemented mitigation | Verified by |
|---|---|---|
| T-02 resource exhaustion | Header/body/connection limits, timeouts, `GOMEMLIMIT`, container limits, rate-limited rejection logs | `TestBodySizeLimits`, `TestMaxConnections`, `TestUpstreamTimeouts` |
| T-03 SSRF / T-04 open proxy | Destination from config only; absolute-form, `CONNECT`, `TRACE`, `OPTIONS *` refused; upstream URL validation incl. link-local block and allowlist; proxy env vars ignored | `TestUnauthorizedProxyingIsRefused`, `TestValidationErrors`, standalone test (metadata IP refused) |
| T-06 data leakage | Redacted query params/headers, no bodies, static rejection bodies, `/status` without secrets | `TestLogsRedactSensitiveData`, `TestAdminEndpointsSeparateAndProtected` |
| T-07 smuggling | Go parser + RFC 9112 handling + re-serialisation (ADR-0013); front-proxy requirement documented | `TestRequestSmugglingDefences` |
| T-08 spoofed forwarded headers | Untrusted `X-Forwarded-*`, `Forwarded`, `X-Real-Ip` replaced; trusted chain extended; rightmost-untrusted client IP | `TestForwardedHeadersUntrustedPeer`, `TestForwardedHeadersTrustedPeerAndPreserveHost` |
| T-10 retry amplification | No gateway retries; bodies never replayed | `TestNonIdempotentRequestIsNeverReplayed` |
| T-12 admin exposure | Separate unpublished listener; bearer token (file secret) for `/metrics` and `/status`; proxy port never serves them | `TestAdminEndpointsSeparateAndProtected`, smoke and standalone tests |
| T-14 response injection | Closed-enum reasons; only the validated request ID is reflected | `TestRequestIDGeneratedAndPropagated` |
| TLS to upstream | Verification always on in production; CA file; SNI override; TLS ≥ 1.2 | `TestHTTPSUpstreamVerification` |

Still open after Phase 2: per-client (keyed) rate limiting for T-01/T-09 (Phase 4),
dependency and image scanning (Phase 7).

## 4a. Phase 4 implementation status

| Threat | Implemented mitigation | Verified by |
|---|---|---|
| T-01 / T-09 floods, queue exhaustion | Per-client token buckets (IP, IPv6 /64, or header identity only from trusted proxies); bounded client table with LRU and idle expiry; rate limits run before queueing; per-workload bounded queues plus a global cap; overflow rejected at once; cancelled waiters removed | `TestClientRateLimitAndTrustedIdentity`, `TestClientLimiterBoundedAndExpires`, `TestQueueOverflowTimeoutAndCancellation`, `TestOverflowAndGlobalCap` |
| T-08 spoofed identity / classification | Identity headers and route header conditions believed only from trusted proxies by default | `TestClassificationTemplatesHostsHeadersAndDefault`, `TestClientRateLimitAndTrustedIdentity` |
| T-10 amplification during outages | Circuit breaker on by default; only upstream failures count; open circuit rejects waiters; still no gateway retries | `TestCircuitOpensFastFailsAndRecovers`, `TestLocalRejectionsDoNotTripCircuit` |
| T-12 admin mutation | Circuit reset/open only on the admin listener, only with a token (403 without one, 401 with a wrong one) | `TestCircuitManualControlAndQueuedRejection`, `TestCircuitControlRefusedWithoutToken` |
| T-17 adaptive-limit manipulation | Per-workload scopes and budgets; per-client limits; long-lived streams excluded from samples | `TestLongLivedStreamsUseStreamSlotsAndMaxDuration` |
| T-06 leakage | No paths, header values or client identities in metric labels; `/status` shows header-condition names only | `TestClassificationTemplatesHostsHeadersAndDefault`, `TestStatusAndQueuesEndpoints` |

New residual risk: a client that can reach the gateway only through an unlisted load balancer shares
that balancer's identity (per-client limits then act as a per-balancer limit).

## 4b. Phase 5 implementation status (control plane and distribution)

| Threat | Control | Evidence |
|---|---|---|
| T-05 configuration compromise | Per-gateway credential (`fsg_`, hashed, rotatable, scoped to `/api/v1/gateway/*`); TLS required outside development; SHA-256 of the exact config bytes verified; strict decoding (unknown fields, unknown major schema refused); gateway re-validates against its local ceilings; last-known-good written atomically (0600) and hash-checked on load | `TestParseSnapshotVerifiesHashAndSchema`, `TestSyncRejectsInvalidSnapshotAndKeepsServing`, `TestLastKnownGoodSurvivesRestart`, integration "gateway-side rejection" |
| T-03 SSRF via configured upstreams | Destinations checked by the control plane (scheme, credentials, query, link-local, `CP_ALLOWED_UPSTREAM_HOSTS`) **and** each gateway (local `allowed_upstream_hosts`, mandatory outside development with a control plane; link-local literal block; **dial-time** check of resolved addresses); remote snapshots cannot set file paths (`tls.ca_file`) or disable TLS verification | `test_link_local_and_disallowed_upstreams_are_rejected`, `test_upstream_allowlist`, `TestRemoteUpstreamMustPassLocalAllowlist`, `TestDialGuardBlocksLinkLocalAddresses`, shared fixtures `link-local-upstream`, `remote-ca-file`, `insecure-tls` |
| T-11 control-plane compromise | Argon2id; lockout (5 failures, 15 min); sessions are opaque tokens hashed at rest, expiring and revocable; RBAC (viewer, operator, admin) on every endpoint, denials audited; no cookies, so no CSRF surface; SQLAlchemy parameterised queries; Pydantic strict models; login, API and gateway rate limits; client CIDR allowlist; API published on 127.0.0.1 only; database on an internal network; no default credentials (bootstrap from file secrets) | `test_auth.py` (role matrix, lockout, expiry, revocation, bounded sessions), `test_platform.py` (network restriction, forwarded-for, rate limits), integration "authentication and authorization" |
| Repudiation (audit) | Append-only `audit_events` (trigger refuses UPDATE/DELETE); actor, action, target, outcome, IP, request ID; secrets redacted | `test_audit_log_is_append_only`, integration "audit" (no secret appears in the log) |
| T-12 management exposure | Control plane: loopback publish, CIDR allowlist, `/api/docs` can be disabled (`CP_DOCS_ENABLED=false`); gateway `/config` behind the admin token | integration checks "published on 127.0.0.1 only", "database unreachable from the gateway network" |
| Availability of management (DoS on admin API) | Rate limits; bounded tables (instances 200 per gateway, sync events 50 per instance, sessions 10 per admin); snapshot cache LRU 256; statement timeouts (10 s) | `test_api_rate_limit_and_headers`, `test_session_count_is_bounded` |

Residual risks:
- A fully compromised control plane can route traffic to any destination the gateway's local
  allowlist permits. Snapshots are not signed.
- The database owner can `TRUNCATE` the audit table. Separating the migration and runtime roles
  is planned for Phase 7.
- Rate limits are per control-plane process.
- In development, the gateway ↔ control plane link is plain HTTP on an internal network.

## 5. Security requirements derived for Phase 2 (gateway)

1. Upstream from configuration only; validate the URL at startup.
2. Reject `CONNECT`; reject absolute-form URIs whose host is not allowed.
3. All server and transport timeouts set to safe non-zero defaults.
4. Header, body and connection limits enabled by default.
5. `trusted_proxies` empty by default; forwarding headers rebuilt.
6. Admin listener separate, unpublished; no secrets on any endpoint.
7. Redacting structured logger; no body logging.
8. Static rejection bodies; closed-enum reason header.
9. Container: non-root, minimal image, read-only filesystem compatible.
10. Tests: SSRF/open-proxy regression, smuggling payload suite, redaction tests,
    limit enforcement tests.
