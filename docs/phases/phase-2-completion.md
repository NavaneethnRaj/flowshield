# Phase 2 — Completion Report

- Phase: 2 — Universal reverse proxy and foundational protection
- Date: 2026-12-16
- Result: **Complete**. All acceptance criteria met (§9). Two proposed performance objectives are only partly verified, and one is not met (§6)
- Plan: [phase-2-plan.md](phase-2-plan.md)

## 1. Implemented functionality

- **Go gateway** (`gateway/`, `flowshield-gateway`). Reverse proxy to configured HTTP/HTTPS
  upstreams with all standard methods, byte-exact paths and queries, cookies and auth headers,
  request and response streaming (flush on every write), per-upstream connection pooling and
  keep-alive, client-cancellation propagation, dial / response-header / whole-request deadlines,
  graceful shutdown (readiness off → optional delay → drain → force close), `X-Request-Id`
  correlation, and unchanged upstream status propagation.
- **Configuration**: `FLOWSHIELD_*` environment variables and a strict YAML file. Precedence:
  defaults → file → environment. Whole-config validation runs before startup; the gateway refuses
  to start when invalid. `flowshield-gateway validate` prints the effective configuration. Annotated
  example: [`configs/gateway.example.yaml`](../../configs/gateway.example.yaml).
- **Admission**:
  - Fixed concurrency limits per upstream and per route (atomic CAS, wait-free).
  - Idempotent multi-scope permits, released on completion, client cancellation, upstream failure, timeout and mid-response abort.
  - Token-bucket rate limits, global and per route.
  - Body-size limit (declared and while streaming) and connection limit.
  - Immediate `503 concurrency_limit` / `429 rate_limited` / `413 body_too_large` with
    `Retry-After`, the `X-FlowShield-Reject-Reason` header and a JSON body.
- **Route classes**: longest path prefix on the cleaned path, optional method filter
  (ADR-0013).
- **Security**:
  - Upstream URL validation, allowlist and link-local block.
  - Anti-open-proxy rules (absolute-form, `CONNECT`, `TRACE`, `OPTIONS *`).
  - Trusted-proxy-aware forwarded headers.
  - Upstream TLS verification (CA file, SNI); `insecure_skip_verify` only in development.
  - Redaction of sensitive query parameters and headers; no body logging.
  - A separate admin listener with an optional bearer token (file secret).
  - Optional `allowed_hosts`. WebSocket upgrades are off by default.
- **Telemetry**: incoming, admitted, completed (by outcome), rejections (by reason), upstream
  errors (by kind), in-flight and limits, request duration, upstream time-to-headers, gateway
  pre-dispatch overhead, connections, config/build info, Go and process metrics. Gateway
  rejections and upstream errors are separate series and separate response headers.
- **Docker**: distroless static image (13 MB, uid 65532, health-check sub-command). Compose
  service with `edge` and internal networks, the proxy published on `127.0.0.1:8080` and the admin
  port never published, Prometheus scraping with a bearer token, read-only filesystem and `cap_drop: ALL`.
  The standalone `docker run` from the phase prompt works unchanged.
- **Tooling**: `make test-gateway`, `bench-gateway`, `test-standalone`, `compare`, the k6
  `overhead` scenario, and k6 counting of FlowShield-generated responses.

## 2. Architectural decisions

- [ADR-0013](../adr/0013-phase2-gateway-admission-and-protocol.md): immediate rejection with no queue,
  check order, route classes in Phase 2, no "unlimited" limit, RFC 9112-conformant framing with
  re-serialisation, client body errors treated as client errors, file-based admin secret, development Compose
  limit of 16.
- `GOMEMLIMIT` (200 MiB in Compose) and Go's container-aware `GOMAXPROCS` instead of extra libraries.
- Dependencies: `prometheus/client_golang` v1.25.0 and `gopkg.in/yaml.v3` v3.0.1 only.

## 3. Files created or modified

Created: `gateway/` (cmd, internal/{config,admission,gateway,telemetry,logging}, tests,
benchmarks, Dockerfile, go.mod/go.sum), `configs/gateway.example.yaml`,
`docs/architecture/10-gateway.md`, `docs/integration/standalone.md`, `docs/adr/0013-*.md`,
`docs/phases/phase-2-{plan,completion}.md`, `scripts/{standalone-test,compare}.sh`,
`load-tests/scenarios/overhead.js`, `load-tests/analysis/compare.py`, benchmark results.
Modified: `compose.yaml`, `.env.example`, `scripts/{init-env,benchmark,smoke-test}.sh`,
`load-tests/lib/common.js`, `load-tests/analysis/analyze.py`,
`observability/prometheus/prometheus.yml`, `Makefile`, `README.md`, `DEVELOPMENT.md`,
`CHANGELOG.md`, `PROJECT_STATUS.md`, the threat model, `02-system-overview.md`, the ADR index and the roadmap.

## 4. Test execution results

| Suite | Command | Result |
|---|---|---|
| Gateway: `gofmt`, `go vet`, `go test -race` | `make test-gateway` | **Pass**: 46 tests (62 with subtests); also passed `-race -count=5` |
| Demo backend + ruff | `make test-unit` | 55 passed |
| Compose config, docs | `make test-config`, `make docs-check` | OK |
| Integration (stack incl. gateway, PostgreSQL profile) | `make test-integration` | **69 passed, 0 failed** |
| Standalone `docker run` (documented command) | `make test-standalone` | **8 passed, 0 failed** |
| Diagrams | `make diagrams-check` | OK |

What the gateway tests cover:
- **HTTP correctness:** methods, encoded paths, queries, bodies, auth, cookies, `Set-Cookie`, HEAD,
  15 status codes passed through, streaming both ways, hop-by-hop removal, Host handling, request IDs.
- **Security:** forwarded headers (untrusted and trusted), absolute-form, `CONNECT`, `TRACE` and `OPTIONS *`, the Host header never
  selecting the destination, smuggling defences, `allowed_hosts`, WebSocket off and on, admin
  separation and token, log redaction, TLS verify / CA / SNI mismatch.
- **Admission:** 503 and recovery, a 400-request stress test that never exceeds the limit, per-route limits including dot-segment
  bypass attempts, 429, body limits (declared, at-limit, chunked).
- **Permit release:** on client cancel, connect failure, header and request timeouts, and mid-response abort.
- **Behaviour under failure:** POST never replayed (with and without `Idempotency-Key`), max connections, graceful drain.

Defects found and fixed during this phase:
- A data race on the body-limit flag, which is written by the transport goroutine.
- A duplicated `X-Request-Id` header.
- Go's built-in `OPTIONS *` handler bypassing validation.
- Malformed client bodies being reported as 502 upstream errors.
- A 32 KiB buffer allocated per request: adding a buffer pool cut allocations from 46 KB to 14 KB per op.
- The Compose read-only-container secret limitation, which led to the file secret.

## 5. Docker validation

- `docker compose up --build -d` / `make dev`: gateway, backend, Prometheus and Grafana all healthy.
  Prometheus targets `gateway`, `demo-backend` and `prometheus` are all `up` (gateway scraped with a bearer token).
- Standalone: the documented `docker run -e FLOWSHIELD_UPSTREAM_URL=http://backend:8000 flowshield-gateway:dev`
  protects an unmodified application (the demo backend in production mode). The container is healthy and non-root,
  the admin port is unpublished, an invalid upstream gives exit 2, and graceful stop works.
- Image `flowshield-gateway:dev`: 13.3 MB. Idle memory: 8.1 MiB.

## 6. Measured performance

Results:
- [`2026-12-16T0952Z-phase2-compare/COMPARISON.md`](../benchmarks/results/2026-12-16T0952Z-phase2-compare/COMPARISON.md) (one run per cell).
- [`2026-12-16T0952Z-phase2-overhead/COMPARISON.md`](../benchmarks/results/2026-12-16T0952Z-phase2-overhead/COMPARISON.md) (3 runs per configuration).
- [`2026-12-16T1025Z-phase2-ratelimit-recheck/COMPARISON.md`](../benchmarks/results/2026-12-16T1025Z-phase2-ratelimit-recheck/COMPARISON.md) (2 runs per configuration).

Environment as in Phase 1: backend 2 CPU and 16 workers (320 req/s nominal), gateway 2 CPU / 256 MiB,
SLO 500 ms, client timeout 2 s. Gateway configurations: *unrestricted* (`max_concurrency` 10 000,
non-binding), *fixed* (`max_concurrency` 16), *rate limit* (300 req/s, burst 30).

### 6.1 Goodput under overload

| Scenario | Direct | Gateway, unrestricted | Gateway, fixed 16 | Gateway, rate limit 300/s |
|---|---:|---:|---:|---:|
| spike (0.5×→3×→0.5×), goodput/s (share of offered) | 105 (28.7 %) | 105 (28.6 %) | 187 (51.1 %) | 198 (54.1 %) |
| overload (2×), goodput/s (share of offered) | **3 (0.4 %)** | 3 (0.5 %) | **265 (41.4 %)** | **300 (46.9 %)** |
| overload: success p99 (ms) | 1 978 | 1 982 | 167 | 101 |
| overload: client timeouts | 27 301 | 26 356 | 0 | 0 |
| overload: FlowShield rejections, p50 latency (ms) | – | – | 33 759, 0.5 | 30 578, 0.2 |

- With a binding fixed limit, overload goodput rises from 3 to 265 req/s (about 88× in this
  run). Admitted requests stay within the SLO (p99 167 ms), and excess requests are rejected in under 1 ms
  instead of timing out after 2 s. The unrestricted proxy reproduces the direct-access
  collapse exactly; a proxy alone does not protect.
- The static rate limit did slightly better here (300 req/s) **because it was tuned to this
  single endpoint's known capacity**. On a different endpoint it is wrong: in the `overhead`
  scenario (500 req/s on the cheap `/api/light`, far below that endpoint's capacity) it rejected
  40 % of perfectly serviceable traffic (goodput 298 of 498 req/s), while the concurrency limit
  rejected 12 of 30 000. This is why concurrency, not rate, is the primary control (ADR-0008).
- Fixed 16 reaches 265 rather than 320 req/s because the limit equals the worker count exactly:
  any gap between a slot's release and the next admission is lost capacity. Phase 3 adaptive
  limits address this.

### 6.2 Gateway overhead

| Measurement | Result |
|---|---|
| Added client latency at 500 req/s (`/api/light`), median of 3 runs each: Δ p50 / Δ p95 / Δ p99 | **+0.17 ms / +0.66 ms / +1.54 ms** |
| Added client latency at 160 req/s (`/api/slow`), 1 run: Δ p50 | +0.24 ms (p95/p99 noise exceeds the difference) |
| In-process microbenchmark (4 CPUs shared by client, gateway and upstream, 1 KiB responses): direct vs through gateway | 23 µs vs 68 µs per request; 14 KB and 182 allocations per request through the gateway |
| Route classification | ≈ 90 ns, 0 allocations |
| Gateway CPU at 500 req/s (`docker stats`, avg of 3 runs) | ≈ 0.27 core → ≈ 1 core per 1 850 req/s |
| Gateway memory | 8 MiB idle; 48–51 MiB at 500 req/s; peak 184 MiB (unrestricted spike, ~2 000 open client connections) |

### 6.3 Status of proposed objectives

| Objective | Status |
|---|---|
| PO-1 overhead (Δp50 ≤ 1 ms, Δp99 ≤ 5 ms **at 2 000 req/s**) | **Partly verified**: met at 500 req/s (+0.17 / +1.54 ms). 2 000 req/s not measured, because the single-process demo backend cannot serve it |
| PO-3 memory (idle ≤ 64 MiB) | Idle part verified (8 MiB). 10 k-connection and soak parts not measured |
| PO-4 CPU (≤ 1 vCPU per 5 000 req/s) | **Not met** as measured: ≈ 1 core per 1 850 req/s. The `docker stats` figure includes kernel network time. Profiling is planned for Phase 7 |
| PO-8 tail latency of rejections (p99 ≤ 5 ms) | **Partly met**: rejection p50 0.2–0.5 ms in all runs; p99 0.8–0.9 ms with the rate limit, but **46 ms** with the fixed limit (spike and overload). Cause not yet isolated (gateway vs k6 client at ~2× load); to be investigated in Phase 3/7 |
| PO-2, PO-5, PO-6, PO-7 | Not applicable yet (adaptive limits, queues) |

Notes:
- The first rate-limit run showed p95 159 ms in the `normal` scenario, with no rejections. A
  repeat (2 runs, back-to-back with the unrestricted proxy) measured p95 53.2 ms vs 53.0 ms, so the
  first value was host interference and is reported but not attributed to the rate limiter.
- Comparison cells are single runs. Only the overhead and repeat results use several runs.

## 7. Security considerations

Mitigations implemented and tested for T-02, T-03, T-04, T-06, T-07, T-08, T-10, T-12, T-14 and
upstream TLS (threat model §4). Residual risks:
- A front proxy that prefers CL over TE could still desync from the gateway; this is documented as an integration requirement.
- Per-client rate limits do not exist yet (Phase 4).
- The admin token file is mode 0644 inside a 0700 directory, which is acceptable for local development. Production should use orchestrator secrets.
- No dependency or image scanning yet (Phase 7).

## 8. Known limitations

- **No queueing**: every request beyond a limit is rejected immediately (Phase 4).
- **Fixed limits** must be chosen by the operator. A wrong value either wastes capacity or fails to protect (Phase 3).
- Rate limits are global or per route, not per client.
- SSE, long polling and WebSockets hold a concurrency permit for their whole lifetime and are cut at
  `request_timeout`. WebSockets are off by default. gRPC and h2c are unsupported.
- HTTP/2 from clients only over TLS. No hot reload of configuration (Phase 5).
- Path-prefix classification only (no regex or host-based routes).
- Overhead was measured at 500 req/s only. Gateway CPU per request is above the proposed target.
- Benchmarks are single-host, and comparison cells are single runs.
- Git: Phase 0 and part of Phase 1 were committed by the user (`9f764d0`). Phase 1 completion and all Phase 2 work are uncommitted.

## 9. Acceptance criteria

| Criterion | Status | Evidence |
|---|---|---|
| Gateway operates independently | Met | Standalone test: no control plane, DB or dashboard; env-only configuration |
| Existing HTTP backend protected without source changes | Met | Standalone test uses the unmodified backend image; compose routes clients via the gateway |
| Docker installation works | Met | Documented `docker run` verified; compose healthy |
| Fixed concurrency limits correctly enforced | Met | Stress test (peak never > limit); overload benchmark: 0 timeouts, admitted p99 167 ms |
| Gateway rejects overload gracefully | Met | Immediate 503/429 with `Retry-After`, reason header and JSON; rejection p50 ≤ 0.5 ms |
| Request semantics preserved | Met | HTTP correctness tests (§4) |
| Concurrency and race-detection tests pass | Met | `go test -race`, ×5 repetitions |
| Gateway overhead measured and documented | Met | §6.2 (end-to-end, microbenchmark, CPU, memory) |

## 10. Readiness for Phase 3

Ready. Phase 3 can replace the fixed limit with adaptive algorithms behind the existing
`admission.Limiter` scope model (one scope per upstream and route), using outcome samples from the
`finish` path, and compare against the Phase 2 fixed-limit results.
