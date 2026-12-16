# ADR-0001: Go for the data plane

- Status: Accepted (demo-backend language amended by [ADR-0012](0012-demo-backend-fastapi-simulation.md))
- Date: 2026-12-16
- Phase: 0

## Context

The gateway handles every request to the protected application. It needs low and
predictable per-request overhead, efficient handling of many concurrent connections,
correct and strict HTTP parsing, context-based cancellation, simple static
deployment and a mature reverse-proxy implementation. It must stay maintainable by
a small team and be easy to test for concurrency bugs.

## Decision

Implement the gateway (and the demo backend) in **Go**, using the standard library
(`net/http`, `net/http/httputil.ReverseProxy`, `context`, `sync`, `sync/atomic`)
and as few third-party dependencies as possible (a Prometheus client library is the
expected exception). Build static binaries and ship them in minimal non-root images.

## Alternatives considered

| Option | Pros | Cons | Why not chosen |
|---|---|---|---|
| Rust (hyper/tokio, Pingora) | Highest performance, no GC, memory safety | Steeper learning curve, slower iteration, async complexity | Overhead target (PO-1) is reachable in Go; development speed and team accessibility matter more here |
| Envoy / NGINX / HAProxy + extensions (Lua, WASM, ext_proc) | Battle-tested proxy core | Adaptive admission logic split across a foreign extension model; harder to test deterministically; ext_proc adds a network hop to the request path | Core innovation (adaptive admission) needs first-class, testable code |
| Java/Kotlin (Netty) | Mature, Netflix concurrency-limits library exists | Larger memory footprint, JVM tuning, slower cold start | Resource-efficiency and sidecar-size goals |
| Node.js / Python | Fast to write | Single-threaded event loop or GIL; weaker for CPU-bound proxying at high concurrency | Overhead and tail-latency goals |

## Consequences

- Go's race detector (`go test -race`) and the `testing` package become mandatory
  tools for concurrency-sensitive code.
- GC pauses are a source of tail latency; mitigated by keeping allocations
  low on the hot path and setting `GOMEMLIMIT`. They are measured in PO-1/PO-8.
- We inherit Go `net/http` parsing strictness, which helps against smuggling (T-07),
  and we must follow Go security releases.
