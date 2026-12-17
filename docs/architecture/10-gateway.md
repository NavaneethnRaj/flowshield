# 10 — Gateway (Data Plane) Reference: Phase 2

Status: **Implemented (Phase 2)** · Last reviewed: 2026-12-16

The FlowShield gateway is a Go reverse proxy (`gateway/`) with foundational
admission control. This document describes what it does, which protocols it
supports, how it is configured and how it fails. Architecture intent is in
[03 — Data plane](03-data-plane.md). Integration steps are in
[`docs/integration/standalone.md`](../integration/standalone.md).

## 1. Request pipeline (as implemented)

| # | Stage | On failure | Status | `X-FlowShield-Reject-Reason` |
|---|---|---|---|---|
| 1 | Connection limit (`server.max_connections`) | connection accepted and closed immediately | — | — (metric `flowshield_connections_rejected_total`) |
| 2 | Go HTTP parsing: header size/timeout, strict framing (CL/TE conflicts, bad chunking, obs-fold) | Go server answers | 400 / 431 / 501 | — |
| 3 | Request ID: keep a valid incoming `X-Request-Id` (`[A-Za-z0-9._:-]{1,128}`), else generate | — | — | — |
| 4 | Classification: longest `path_prefix` match on the **cleaned** path (+ optional method filter) → route | — | — | — |
| 5 | Validation: method allowlist; no `CONNECT`, `TRACE`, `OPTIONS *`; no absolute-form request targets; optional `allowed_hosts`; `Upgrade` refused unless `allow_websocket` | reject | 405 / 400 / 421 / 501 | `method_not_allowed`, `invalid_request`, `proxy_request_denied`, `host_not_allowed`, `upgrade_not_supported` |
| 6 | Declared body size > limit | reject before admission | 413 | `body_too_large` |
| 7 | Rate limit: route bucket, then global bucket | reject | 429 + `Retry-After` | `rate_limited` |
| 8 | Concurrency: route limit (optional), then upstream limit; atomic CAS, never blocks. Limits are adaptive since Phase 3 ([11](11-adaptive-concurrency.md)) | reject | 503 + `Retry-After: 1` | `concurrency_limit` |
| 9 | Proxy to configured upstream; deadline = `request_timeout`; streamed body limit | upstream failure | 502 / 504 | none; instead `X-FlowShield-Error: upstream_connect \| upstream_timeout \| upstream_tls \| upstream_protocol` |
| 10 | Release permit (completion, error, client cancel, mid-response abort); metrics; access log | — | — | — |

Rejection bodies are static JSON: `{"error":"<reason>","request_id":"<id>"}`, with
`Cache-Control: no-store`. **Gateway rejections and upstream failures are distinct**:
rejections carry `X-FlowShield-Reject-Reason` and are counted in
`flowshield_rejections_total`. Upstream failures carry `X-FlowShield-Error` and are
counted in `flowshield_upstream_errors_total`. Upstream responses (including the
upstream's own 5xx) are passed through unchanged.

By default there is **no queue**: when a concurrency limit is reached, the request is rejected
immediately. Phase 4 adds opt-in bounded queues per workload, together with workloads, budgets,
per-client rate limits and circuit breakers ([12 — Traffic management](12-traffic-management.md)).

## 2. Protocol support

| Feature | Support | Notes |
|---|---|---|
| HTTP/1.1 from clients | ✅ | Keep-alive, pipelining handled by Go `net/http` |
| HTTP/2 from clients | ✅ over TLS only | When `server.tls_cert_file`/`tls_key_file` are set. No h2c |
| HTTP/1.1 to upstream | ✅ | Connection pooling per upstream (`max_idle_conns_per_host`), keep-alive |
| HTTP/2 to HTTPS upstreams | ✅ | Negotiated via ALPN (`ForceAttemptHTTP2`) |
| HTTPS upstreams | ✅ | TLS ≥ 1.2, system CAs + optional `tls.ca_file`, `tls.server_name`. Verification is **always on** in production mode |
| Methods | GET, HEAD, POST, PUT, PATCH, DELETE, OPTIONS | Configurable subset. `CONNECT` and `TRACE` are never proxied |
| Paths, query strings | ✅ preserved byte-for-byte | Encoded characters (`%2F`) are kept in the upstream request |
| Cookies, `Authorization`, custom headers | ✅ passed through | Never logged (redacted) |
| Hop-by-hop headers | removed | `Connection`, `Keep-Alive`, `TE`, `Trailer` (as a header), `Upgrade` (unless upgrading), and headers named in `Connection` |
| Trailers | ✅ | Via Go `ReverseProxy` |
| Request body streaming | ✅ | Chunked and large bodies streamed. Limit enforced while streaming |
| Response streaming | ✅ | Every write is flushed immediately (`FlushInterval: -1`) |
| `Expect: 100-continue` | ✅ | Forwarded. Transport waits up to 1 s |
| Server-Sent Events / long polling | ✅ with limits | Each open stream **holds a concurrency permit** for its whole life and is cut at `request_timeout` (default 60 s). For SSE, use a dedicated route on a dedicated upstream with a longer `request_timeout` and its own `max_concurrency` |
| WebSockets (`Upgrade`) | ⚠️ off by default (`501 upgrade_not_supported`) | `server.allow_websocket: true` enables tunnelling. An upgraded connection holds a permit until it closes and is cut at `request_timeout`. No per-message admission |
| gRPC | ❌ not supported | Needs HTTP/2 end-to-end with trailers semantics; untested |
| `OPTIONS *`, absolute-form, `CONNECT` | ❌ refused | Anti-open-proxy rules |
| Response compression | passed through | Gateway never re-encodes (`DisableCompression`) |
| Automatic retries | ❌ none by FlowShield | Non-idempotent requests are never replayed (tested with and without `Idempotency-Key`). See §6 for Go transport behaviour |

## 3. Configuration

### 3.1 Precedence

1. Built-in defaults (`internal/config/config.go: Default()`)
2. YAML file at `FLOWSHIELD_CONFIG_FILE`. Strict: unknown keys are errors
3. `FLOWSHIELD_*` environment variables. Unknown `FLOWSHIELD_*` names are errors

The merged result is validated as a whole. **Any error prevents startup** (exit 2), with
every problem listed. `flowshield-gateway validate` prints the effective configuration
without starting.

Environment variables configure the upstream named `default` (created if the
file has none). Upstreams without explicit `max_concurrency` inherit `limits.max_concurrency`.

### 3.2 Environment variables

| Variable | Config path | Default |
|---|---|---|
| `FLOWSHIELD_UPSTREAM_URL` | `upstreams[default].url` | **required** (no default) |
| `FLOWSHIELD_CONFIG_FILE` | — | unset |
| `FLOWSHIELD_MODE` | `mode` | `production` |
| `FLOWSHIELD_LISTEN` / `FLOWSHIELD_ADMIN_LISTEN` | `server.listen` / `admin.listen` | `:8080` / `:8081` |
| `FLOWSHIELD_ADMIN_TOKEN` / `_FILE` | admin bearer token | unset (admin open on its private port) |
| `FLOWSHIELD_MAX_CONCURRENCY` | `limits.max_concurrency` (safety bound; the limit for `fixed`) | `256` |
| `FLOWSHIELD_CONCURRENCY_ALGORITHM` / `_MODE` | `limits.concurrency.algorithm` / `.mode` | `gradient` / `protect` (Phase 3, [11](11-adaptive-concurrency.md)) |
| `FLOWSHIELD_INITIAL_CONCURRENCY` / `FLOWSHIELD_MIN_CONCURRENCY` | `limits.concurrency.initial_limit` / `.min_limit` | `8` / `2` |
| `FLOWSHIELD_LATENCY_TARGET` | `limits.concurrency.latency_target` | `1s` |
| `FLOWSHIELD_ADMISSION` | default workload `admission` (`reject` / `queue`) | `reject` |
| `FLOWSHIELD_QUEUE_MAX_LENGTH` / `FLOWSHIELD_QUEUE_MAX_WAIT` | default workload `queue.max_length` / `.max_wait` | `128` / `250ms` |
| `FLOWSHIELD_CLIENT_RATE_LIMIT_RPS` / `_BURST` | default workload `client_rate_limit` | off |
| `FLOWSHIELD_CLIENT_IDENTITY` | `limits.client_identity` (`ip` or `header:<Name>`) | `ip` |
| `FLOWSHIELD_CIRCUIT_BREAKER` | `limits.circuit_breaker.enabled` | `true` |
| `FLOWSHIELD_RATE_LIMIT_RPS` / `_BURST` | `limits.rate_limit` | `0` (off) |
| `FLOWSHIELD_MAX_REQUEST_BODY_BYTES` | `limits.max_request_body_bytes` | `10MiB` |
| `FLOWSHIELD_MAX_CONNECTIONS` | `server.max_connections` | `10000` |
| `FLOWSHIELD_UPSTREAM_REQUEST_TIMEOUT` | `upstreams[default].request_timeout` | `60s` |
| `FLOWSHIELD_UPSTREAM_RESPONSE_HEADER_TIMEOUT` | `…response_header_timeout` | `30s` |
| `FLOWSHIELD_UPSTREAM_DIAL_TIMEOUT` | `…dial_timeout` | `5s` |
| `FLOWSHIELD_UPSTREAM_CA_FILE` / `_TLS_SERVER_NAME` | `…tls.ca_file` / `…tls.server_name` | unset |
| `FLOWSHIELD_UPSTREAM_INSECURE_SKIP_VERIFY` | `…tls.insecure_skip_verify` | `false` (development mode only) |
| `FLOWSHIELD_PRESERVE_HOST` | `…preserve_host` | `false` |
| `FLOWSHIELD_TRUSTED_PROXIES` | `security.trusted_proxies` (comma list of IP/CIDR) | empty |
| `FLOWSHIELD_ALLOWED_UPSTREAM_HOSTS` | `security.allowed_upstream_hosts` | empty |
| `FLOWSHIELD_ALLOWED_HOSTS` | `security.allowed_hosts` | empty |
| `FLOWSHIELD_ALLOW_WEBSOCKET` | `server.allow_websocket` | `false` |
| `FLOWSHIELD_TLS_CERT_FILE` / `_KEY_FILE` | `server.tls_*` | unset |
| `FLOWSHIELD_SHUTDOWN_TIMEOUT` / `_DELAY` | `server.shutdown_timeout` / `shutdown_delay` | `30s` / `0s` |
| `FLOWSHIELD_LOG_LEVEL`, `FLOWSHIELD_ACCESS_LOG`, `FLOWSHIELD_ACCESS_LOG_SAMPLE_RATE` | `logging.*` | `info`, `true`, `1.0` |

The complete annotated file format is [`configs/gateway.example.yaml`](../../configs/gateway.example.yaml).

### 3.3 Validation rules (selection)

- Upstream URL: `http`/`https` only, host required, no credentials, query or fragment.
  Link-local addresses (`169.254.0.0/16`, `fe80::/10`, cloud metadata) are refused unless
  explicitly allowed. When `allowed_upstream_hosts` is set, every upstream must be in it.
- `max_concurrency` in `[1, 100000]`: there is no "unlimited".
- All timeouts > 0 and ≤ 24 h (server write/read timeout may be 0 = disabled).
- `insecure_skip_verify` only with `mode: development`.
- Admin token ≥ 16 characters. Admin and proxy listeners must differ.
- Route names unique (not `default`), prefixes start with `/`, methods within the allowlist,
  referenced upstreams exist. At most 1000 routes and 100 upstreams.

## 4. Security behaviour

| Concern | Behaviour |
|---|---|
| Unauthorized proxying / SSRF | Destination only from configuration (`ProxyRequest.SetURL`). `Host`, absolute-form URIs and `CONNECT` never select a destination. Absolute-form and `CONNECT` are refused. Redirects are passed to the client, never followed. `HTTP(S)_PROXY` environment variables are ignored |
| Forwarded headers | From untrusted peers, `X-Forwarded-For/Host/Proto`, `Forwarded` and `X-Real-Ip` are discarded and rebuilt from the TCP connection. From peers in `trusted_proxies`, the XFF chain is extended and `X-Forwarded-Proto/Host` kept. Client IP = rightmost untrusted hop |
| Request smuggling | Go's parser rejects conflicting duplicate `Content-Length`, unknown `Transfer-Encoding`, invalid header syntax. CL + chunked TE is resolved per RFC 9112 §6.3 (TE wins, CL removed) and obs-fold is unfolded per §5.2. Every request is re-serialised, so the upstream sees exactly the boundaries the gateway parsed (tested). A front proxy that prefers CL over TE could still disagree with the gateway, so front proxies must reject CL+TE (ADR-0013) |
| Malformed request body | A body error found while streaming (bad chunking, truncated upload) → `400 invalid_request`, counted as a rejection. The upstream may observe an aborted upload |
| Sizes and slow clients | `max_header_bytes` (64 KiB), `read_header_timeout` (10 s), `read_timeout` (60 s), `idle_timeout` (120 s), body limit, `max_connections` |
| Upstream TLS | Verified (system CAs + `ca_file`); hostname checked; TLS ≥ 1.2 |
| Logs | JSON. No bodies. Query values of sensitive parameters redacted. Headers logged only with `logging.log_headers: true`, with `Authorization`, `Cookie`, `Set-Cookie`, API-key headers redacted. Rejection logs rate-limited (`rejection_logs_per_sec`) |
| Management endpoints | Separate listener (`:8081`), never published by default. `/livez`, `/readyz` open; `/metrics`, `/status` require `Authorization: Bearer <token>` when a token is configured. The proxy port never serves them |
| Container | distroless static, uid 65532, read-only root FS, `cap_drop: ALL`, `no-new-privileges` |

## 5. Telemetry

| Metric | Meaning |
|---|---|
| `flowshield_requests_incoming_total{route}` | Every request that reached the handler |
| `flowshield_requests_admitted_total{route,upstream}` | Passed admission and forwarded |
| `flowshield_requests_completed_total{route,outcome,code}` | `outcome`: `success`, `upstream_5xx`, `upstream_error`, `rejected`, `client_cancelled`. `code`: status class |
| `flowshield_rejections_total{route,reason}` | Gateway rejections only |
| `flowshield_upstream_errors_total{upstream,kind}` | `connect`, `timeout`, `tls`, `protocol`, `response_aborted`, `http_5xx` |
| `flowshield_inflight{scope}`, `flowshield_concurrency_limit{scope,algorithm}` | Live admission state |
| `flowshield_request_duration_seconds{route,outcome}` | Total time in gateway |
| `flowshield_upstream_duration_seconds{upstream}` | Dispatch → upstream response headers |
| `flowshield_gateway_overhead_seconds{route}` | Arrival → dispatch (validation, classification, admission, proxy setup) |
| `flowshield_connections_active`, `flowshield_connections_rejected_total` | Client connections |
| `flowshield_config_info{hash,mode}`, `flowshield_build_info`, `flowshield_draining` | Identity and state |
| `go_*`, `process_*` | Runtime, CPU, memory |

## 6. Failure behaviour

| Situation | Behaviour |
|---|---|
| Invalid configuration | Refuse to start (exit 2), all errors listed |
| Upstream refuses connections | `502 upstream_connect`; permit released |
| No response headers within `response_header_timeout` / overall `request_timeout` | `504 upstream_timeout`; upstream request cancelled |
| Upstream TLS failure | `502 upstream_tls` |
| Upstream closes mid-response | Client connection aborted (status already sent); `upstream_errors_total{kind="response_aborted"}` |
| Client disconnects | Upstream request cancelled; permit released; outcome `client_cancelled` (logged as 499) |
| Limits reached | Immediate 503 / 429 with reason; never queued (Phase 2) |
| SIGTERM | `/readyz` → 503; optional `shutdown_delay`; stop accepting; drain in-flight up to `shutdown_timeout`; then force-close |
| Retries | FlowShield never retries. Go's `http.Transport` may transparently re-send a request **only** when a pooled keep-alive connection turns out to be dead *before any byte of the request was written* (so the upstream cannot have received it), and only if Go considers it replayable: method `GET`/`HEAD`/`OPTIONS` (or any method carrying an `Idempotency-Key` / `X-Idempotency-Key` header) **and** no request body (proxied bodies are not rewindable). Requests with bodies are never re-sent, and a request the upstream may have received is never re-sent (test `TestNonIdempotentRequestIsNeverReplayed`) |
