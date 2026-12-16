# 05 — Telemetry Lifecycle

Status: **Baseline (Phase 0)** · Implementation phases: 2 (core), 3 (decision events), 6 (dashboards/tracing) · Last reviewed: 2026-12-16

## 1. Telemetry types

| Type | Produced by | Transport | Consumer |
|---|---|---|---|
| Metrics | Gateway, demo backend, control plane | Prometheus pull from internal admin listeners | Prometheus → Grafana, dashboard |
| Decision events | Admission/concurrency controllers, circuit breaker, config provider | In-memory ring buffer exposed at `/status`; also structured log lines | Dashboard, operators |
| Structured logs | All components | JSON to stdout (Docker log driver) | Operator's log pipeline |
| Traces (optional) | Gateway | `traceparent` propagation always; OTLP export only when enabled | Operator's tracing backend |

## 2. Lifecycle

```mermaid
flowchart LR
    subgraph REQ[Request path — must never block]
        S[Outcome sample<br/>latency, status, class, reason]
    end
    subgraph GW[Gateway process]
        H[Lock-free counters &<br/>fixed-bucket histograms]
        RB[Decision event ring buffer<br/>fixed size, overwrite oldest]
        LG[Async log writer<br/>bounded channel, drop + count on full]
    end
    S --> H
    S -->|rejections, limit changes| RB
    S -->|sampled access log| LG
    H -->|scrape :8081/metrics| P[Prometheus<br/>retention: 15d dev]
    RB -->|GET :8081/status| D[Dashboard via control plane]
    LG --> O[stdout → log driver]
    P --> G[Grafana dashboards]
```

Rules:

1. **Non-blocking.** Recording telemetry never waits on I/O or on a lock held
   across I/O. If a bounded buffer is full, the item is dropped and
   `flowshield_telemetry_dropped_total{kind}` is incremented.
2. **Bounded cardinality.** Label values come only from configuration
   (`application`, `upstream`, `class`) or from closed enumerations
   (`outcome`, `reason`, `method` normalised to a fixed set). Raw paths, client IPs
   and user IDs are **never** label values.
3. **Honest accounting.** Rejected requests are counted and their latency is
   recorded in a separate histogram. Reports never mix the two silently.
4. **Redaction.** Logs never contain bodies, `Authorization`, `Cookie`,
   `Set-Cookie`, `Proxy-Authorization`, or configured sensitive headers or query
   parameters. Query strings are logged with values redacted by default.

## 3. Planned core metrics (gateway)

| Metric | Type | Labels |
|---|---|---|
| `flowshield_requests_total` | counter | app, class, outcome (`success`, `slo_violation`, `upstream_error`, `rejected`) |
| `flowshield_rejections_total` | counter | app, class, reason |
| `flowshield_request_duration_seconds` | histogram | app, class, outcome |
| `flowshield_upstream_duration_seconds` | histogram | app, upstream |
| `flowshield_queue_wait_seconds` | histogram | app, class, result (`admitted`, `timeout`, `cancelled`) |
| `flowshield_queue_length` | gauge | app, class |
| `flowshield_inflight` | gauge | scope |
| `flowshield_concurrency_limit` | gauge | scope, algorithm |
| `flowshield_limit_changes_total` | counter | scope, reason |
| `flowshield_capacity_estimate` | gauge | scope, kind (`concurrency`, `throughput_rps`) |
| `flowshield_circuit_state` | gauge (0/1/2) | upstream |
| `flowshield_config_version` | gauge | source |
| `flowshield_config_sync_failures_total` | counter | — |
| `flowshield_telemetry_dropped_total` | counter | kind |

Goodput is derived as `rate(flowshield_requests_total{outcome="success"}[1m])`.
The `success` outcome already requires latency ≤ `latency_slo`.

## 4. Logging format

One JSON object per line. Common fields: `ts` (RFC 3339 nanos), `level`,
`component`, `msg`, `app`, `class`, `request_id`, `trace_id` (if present).
Access logs are sampled (configurable rate). Rejections are rate-limited when
logged, so that a log flood cannot become a DoS vector (threat T-02).
