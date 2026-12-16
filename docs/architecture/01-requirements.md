# 01 — Product, Functional and Non-Functional Requirements

Status: **Baseline (Phase 0)** · Owner: Architecture · Last reviewed: 2026-12-16

This document turns the product vision in [`AGENTS.md`](../../AGENTS.md) into
requirements that can be checked. Each requirement has a stable identifier so that
later phases, tests and benchmark reports can refer to it.

Keywords **MUST**, **SHOULD** and **MAY** follow RFC 2119 meaning.

---

## 1. Product requirements

### 1.1 Problem statement

HTTP applications fail in a familiar way during sudden demand surges (ticket
releases, flash sales, deadline-driven government portals, viral API usage).
When load exceeds what the backend can handle, queues build up inside the
application, latency rises past client timeouts, and clients retry. The backend
then spends its resources on work whose results nobody receives. Throughput may
stay high while **goodput** (useful completed work) drops towards zero, and the
failure spreads to dependent services.

### 1.2 Product goal

FlowShield is a self-hosted gateway that sits in front of an existing HTTP
application and keeps that application in its productive operating region. It
admits only as much work as the backend can complete within an acceptable latency
objective, and quickly and explicitly rejects or briefly queues the rest. It does
this **without changes to application code**, and it learns the operating region
from observed behaviour instead of requiring the operator to know it in advance.

### 1.3 Primary success metric — goodput

> **Goodput** = the number of requests per second that complete with a successful
> outcome (by default HTTP status `< 500`, excluding gateway rejections) **and**
> within the configured latency objective (`latency_slo`), measured end-to-end
> at the gateway.

Supporting metrics that are always reported alongside goodput:

| Metric | Definition |
|---|---|
| Offered load | Requests per second arriving at the gateway. |
| Throughput | Requests per second forwarded upstream and completed, any outcome. |
| Rejection rate | Requests per second rejected by FlowShield (429/503), by reason. |
| SLO-violating successes | Successful upstream responses that exceeded `latency_slo`. |
| Upstream error rate | Upstream 5xx, timeouts and connection failures per second. |

A configuration that accepts more requests but completes fewer of them within the
SLO is **worse**, even if its throughput is higher.

### 1.4 Personas

| Persona | Need |
|---|---|
| Application operator | Drop-in overload protection with safe defaults and no code changes. |
| Platform/SRE engineer | Explainable behaviour, metrics, controlled degradation, predictable failure modes. |
| Security engineer | No open proxy, no new attack surface, no leakage of sensitive data. |
| Researcher/evaluator | Reproducible benchmarks comparing protection strategies. |

### 1.5 Scope

**In scope (initial development release, Phases 0–7):** HTTP/1.1 reverse
proxying (HTTP/2 from clients where Go's standard server supports it), one or more
statically configured upstreams per application, endpoint classification,
fixed and adaptive concurrency limits, bounded queueing, rate limiting, circuit
breaking, control plane, dashboard, observability, simulation and benchmarking.

**Deferred:** distributed coordination across gateway instances (Phase 8).

**Out of scope:** TLS certificate management automation (operators terminate TLS
at the gateway with provided certificates or in front of it), WAF/bot detection,
service discovery integrations, gRPC/WebSocket-specific admission (WebSocket
upgrades MAY be passed through but are not admission-controlled per message),
business transaction guarantees, and ML in the request path.

---

## 2. Functional requirements

### 2.1 Data plane (gateway)

| ID | Requirement | Phase |
|---|---|---|
| FR-DP-01 | MUST reverse-proxy HTTP requests to configured upstream(s) and nowhere else. | 2 |
| FR-DP-02 | MUST run standalone using only environment variables (`FLOWSHIELD_UPSTREAM_URL`) with safe default policies. | 2 |
| FR-DP-03 | MUST support a declarative configuration file as a richer alternative to environment variables. | 2 |
| FR-DP-04 | MUST enforce request header size, body size, and connection count limits. | 2 |
| FR-DP-05 | MUST enforce client read/write/idle and upstream connect/response timeouts with safe defaults. | 2 |
| FR-DP-06 | MUST classify each request into an endpoint class (method + route pattern) using in-memory rules. | 2 |
| FR-DP-07 | MUST enforce a fixed concurrency limit per upstream and, optionally, per endpoint class. | 2 |
| FR-DP-08 | MUST reject excess requests with an explicit status (`503` with `Retry-After`, or `429` for rate limits) and a machine-readable reason header. | 2 |
| FR-DP-09 | MUST provide bounded queues with a maximum length and a maximum wait time per class. | 4 |
| FR-DP-10 | MUST support AIMD and gradient-based adaptive concurrency limits. | 3 |
| FR-DP-11 | MUST publish a capacity estimate derived from observed behaviour, with the basis for the estimate. | 3 |
| FR-DP-12 | MUST record a reason for every significant concurrency-limit change. | 3 |
| FR-DP-13 | MUST support per-key rate limiting (client IP, header-derived key) with bounded key cardinality. | 4 |
| FR-DP-14 | MUST support a circuit breaker per upstream with closed/open/half-open states. | 4 |
| FR-DP-15 | MUST support shared workload budgets (several classes drawing on one upstream budget with weights/priorities). | 4 |
| FR-DP-16 | MUST NOT automatically retry non-idempotent requests. Retries, if enabled, apply only to safe methods and only when no response bytes were received. | 4 |
| FR-DP-17 | MUST expose Prometheus metrics, health (`/livez`, `/readyz`) and a read-only status endpoint on a separate admin listener that is not published by default. | 2 |
| FR-DP-18 | MUST hot-reload configuration atomically without dropping in-flight requests, and MUST keep the last-known-good configuration when a new one is invalid. | 5 |
| FR-DP-19 | MUST pull configuration from the control plane when configured to, and keep working on the last-known-good configuration when the control plane is unreachable. | 5 |
| FR-DP-20 | MUST shut down gracefully: stop accepting, drain in-flight requests up to a deadline, reject queued requests with 503. | 2 |

### 2.2 Control plane

| ID | Requirement | Phase |
|---|---|---|
| FR-CP-01 | MUST register applications (name, upstream URL(s), owning team, environment). | 5 |
| FR-CP-02 | MUST manage policies (protection profiles) and per-endpoint overrides. | 5 |
| FR-CP-03 | MUST validate configuration with the same schema rules that the gateway enforces. | 5 |
| FR-CP-04 | MUST version every configuration change immutably, support diff and rollback. | 5 |
| FR-CP-05 | MUST distribute configuration to gateways via authenticated, versioned pull. | 5 |
| FR-CP-06 | MUST authenticate and authorise administrative users (roles: viewer, operator, admin). | 5 |
| FR-CP-07 | MUST write an append-only audit log of administrative actions. | 5 |
| FR-CP-08 | SHOULD track which configuration version each gateway instance is running. | 5 |

### 2.3 Presentation layer

| ID | Requirement | Phase |
|---|---|---|
| FR-UI-01 | MUST show per-application goodput, throughput, rejections, latency percentiles and current limits. | 6 |
| FR-UI-02 | MUST show concurrency-limit changes with their recorded reasons. | 6 |
| FR-UI-03 | MUST allow application registration and policy editing within the user's role. | 6 |
| FR-UI-04 | MUST present integration instructions (docker run / compose snippets) per application. | 6 |

### 2.4 Observability

| ID | Requirement | Phase |
|---|---|---|
| FR-OB-01 | MUST emit structured JSON logs with redaction of sensitive headers and no request bodies. | 2 |
| FR-OB-02 | MUST expose bounded-cardinality Prometheus metrics (labels: application, upstream, class, outcome, reason). | 2 |
| FR-OB-03 | SHOULD support trace-context propagation (`traceparent`) unchanged, and MAY emit OpenTelemetry spans when enabled. | 6 |
| FR-OB-04 | MUST provide Grafana dashboards for the goodput-centred metrics in §1.3. | 6 |

### 2.5 Simulation and benchmarking

| ID | Requirement | Phase |
|---|---|---|
| FR-SB-01 | MUST provide a demo backend with configurable capacity, service-time distributions, per-endpoint costs and fault injection. | 1 |
| FR-SB-02 | MUST provide reproducible k6 scenarios using open-model (arrival-rate) load generation. | 1 |
| FR-SB-03 | MUST support comparison runs: direct-to-backend, gateway passthrough, fixed limit, AIMD, gradient. | 7 |
| FR-SB-04 | MUST store raw benchmark outputs alongside reports, with environment metadata. | 7 |

---

## 3. Non-functional requirements

Numeric targets are **proposed** and are tracked in
[`08-performance-objectives.md`](08-performance-objectives.md). None is verified yet.

| ID | Category | Requirement |
|---|---|---|
| NFR-01 | Independence | The data plane MUST work with the control plane, database, dashboard and observability stack all unavailable. |
| NFR-02 | Hot-path isolation | No database, network call to the control plane, or blocking disk I/O in the per-request admission path. |
| NFR-03 | Boundedness | Every queue, buffer, map keyed by client input, and goroutine pool MUST have a configured upper bound. |
| NFR-04 | Overhead | Added latency and CPU per request MUST be small relative to typical upstream service times (see PO-1, PO-4). |
| NFR-05 | Predictable failure | Each failure mode MUST have a documented, conservative behaviour (see [`06-failure-scenarios.md`](06-failure-scenarios.md)). |
| NFR-06 | Explainability | Every admission rejection MUST carry a reason; every significant limit change MUST record a reason. |
| NFR-07 | Security | Secure by default: no open proxying, admin surfaces not published, secrets from environment only. |
| NFR-08 | Portability | Runs on any Docker host (linux/amd64 and linux/arm64); no cloud-provider dependency. |
| NFR-09 | Operability | Graceful shutdown, health checks, structured logs, versioned configuration. |
| NFR-10 | Reproducibility | Pinned dependencies and images; benchmarks reproducible from committed scripts. |
| NFR-11 | Scalability by design | Gateway instances are stateless apart from local admission state, so they can be replicated; global coordination is optional (ADR-0011). |
| NFR-12 | Resource efficiency | Bounded memory under sustained overload; idle footprint suitable for a sidecar-sized container. |
| NFR-13 | Testability | Concurrency-sensitive components tested with `go test -race`; algorithms testable with a simulated clock. |
| NFR-14 | Neutrality | No domain-specific assumptions (ticketing, e-commerce) in core logic. |

---

## 4. Requirement traceability

Each phase's completion report lists the requirement IDs it satisfied and how they
were verified (test name, benchmark run, or manual check).
[`docs/phases/roadmap.md`](../phases/roadmap.md) maps requirement groups to phases.
