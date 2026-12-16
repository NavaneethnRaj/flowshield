# Phase 2 — Implementation Plan

- Phase: 2 — Universal reverse proxy and foundational protection
- Date: 2026-12-16
- Status: see [completion report](phase-2-completion.md)

## Prerequisites reviewed

| Item | Finding |
|---|---|
| Phase 1 | Completed before Phase 2 work began; report written; baseline + repeatability results available |
| Architecture | 03-data-plane pipeline, 07-core-interfaces contracts (reverse proxy, admission, concurrency, rate limiter, classifier, config provider, telemetry), threat model §4 Phase 2 requirements |
| Host | Go not installed; everything built and tested in `golang:1.27.5-trixie` containers |
| Git | Nothing committed yet (not authorised) |

## Scope

In: Go gateway (proxy, streaming, pooling, timeouts, cancellation, graceful shutdown, request IDs),
env + YAML configuration with validation and precedence, fixed concurrency limits (upstream
and per route), token-bucket rate limits (global and per route), body/connection limits,
429/503 with machine-readable reasons, security (allowlists, forwarded headers, trusted
proxies, anti-open-proxy, upstream TLS verification, redaction, protected admin listener),
Prometheus telemetry separating rejections from upstream errors, Dockerfile, Compose
integration, standalone deployment, tests, comparison benchmarks, documentation.

Out (later phases): adaptive concurrency, capacity estimation (3); queues, priorities, keyed
rate limits, circuit breaker, retries (4); control-plane configuration (5).

## Design

- Packages: `config` (defaults → YAML → env, strict, validated), `admission` (atomic CAS limiter,
  idempotent multi-scope permit, token bucket), `gateway` (pipeline, `httputil.ReverseProxy` with
  `Rewrite`, error classification, listeners, admin), `telemetry`, `logging`.
- Interfaces only where needed (none yet beyond `http.RoundTripper` instrumentation), per
  07-core-interfaces.
- Dependencies: `prometheus/client_golang`, `gopkg.in/yaml.v3`, nothing else.

## Test plan

Unit (config, admission), integration with in-process upstreams (HTTP semantics, streaming,
forwarding, smuggling, anti-proxy, limits, release on every path, timeouts, TLS, admin,
redaction, shutdown), `-race` ×5, microbenchmarks, Compose smoke test, standalone `docker run`
test, k6 comparison of direct / unrestricted / fixed / rate-limited.
