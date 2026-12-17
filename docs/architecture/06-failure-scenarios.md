# 06 — Failure Scenarios and Conservative Behaviour

Status: **Baseline (Phase 0); F-08, F-09, F-16 and F-21 implemented and tested in Phase 5** · Last reviewed: 2026-12-17

Guiding rule (ADR-0010): **when FlowShield is uncertain, it protects the upstream
more, not less, and it says so.** No failure silently turns protection off.
Where an operator deliberately chooses fail-open, that choice is explicit in the
configuration, logged at startup, and visible in metrics.

| # | Scenario | Detection | Behaviour | Signals |
|---|---|---|---|---|
| F-01 | Upstream slow (latency rising) | Window latency > SLO / gradient < 1 | Adaptive limit decreases; excess queued briefly then rejected `503` | `limit_changes_total{reason="latency_slo_exceeded"}` |
| F-02 | Upstream returning 5xx | Error ratio over window | Limit decreases (AIMD β); circuit opens past threshold | `circuit_state`, `rejections_total{reason="circuit_open"}` |
| F-03 | Upstream down (connection refused) | Dial errors | Immediate `502`; circuit opens quickly; half-open probes after cool-down | as above |
| F-04 | Upstream hangs | Upstream response timeout | `504` after timeout; counted as failure; slot freed | `upstream_duration_seconds` tail |
| F-05 | Upstream recovers | Half-open probes succeed | Circuit closes; limit grows from current (not reset to max) | `limit_changes_total{reason="recovery_probe"}` |
| F-06 | Traffic surge (≫ capacity) | Inflight = limit, queue filling | Bounded queue absorbs short bursts; remainder rejected fast with `Retry-After` | `queue_length`, `rejections_total{reason="queue_full"}` |
| F-07 | Client disconnects while queued/in-flight | `ctx.Done()` | Waiter removed; upstream request cancelled; slot released | `queue_wait_seconds{result="cancelled"}` |
| F-08 | Control plane unreachable | Pull errors | Keep the active snapshot; back off ×2 up to 60 s; readiness unaffected; a restart uses the last-known-good cache (Phase 5, tested) | `flowshield_config_sync_total{result="error"}`, admin `/config` |
| F-09 | Invalid configuration received | Hash, schema or validation fails | Reject it; keep the current snapshot; ack `rejected` with the error; the revision is not fetched again (Phase 5, tested) | log "configuration from control plane rejected", `flowshield_config_reloads_total{result="rejected"}`, instance `degraded` |
| F-10 | Invalid configuration at startup | Validation fails | **Refuse to start** (non-zero exit) with a clear error; never start unprotected | container restarts, logs |
| F-11 | Adaptive controller fault (panic, NaN, invalid estimate) | Recover + sanity checks | Freeze the limit at the last valid value clamped to `[min,max]`; if that is not available, use the static `fallback_limit`; emit `controller_fault` | `limit_changes_total{reason="controller_fault"}` |
| F-12 | Telemetry backend down (Prometheus) | n/a (pull) | No effect on the request path | — |
| F-13 | Telemetry buffers full | Non-blocking send fails | Drop and count | `telemetry_dropped_total` |
| F-14 | Gateway memory pressure | Bounded structures + optional `GOMEMLIMIT` | Bounds prevent unbounded growth; rate-limit key LRU evicts; new connections refused past `max_connections` | RSS, `go_memstats_*` |
| F-15 | Gateway shutdown (SIGTERM) | Signal | `readyz` → failing; stop accepting; queued → `503`; in-flight drained up to `shutdown_timeout` | logs |
| F-16 | Database down (control plane) | DB errors | Control plane `/readyz` 503, API errors; gateways unaffected and keep their configuration (Phase 5, tested) | control plane `/readyz` |
| F-17 | Redis down (Phase 8) | Command errors / timeouts | Fall back to local `budget / expected_instances` share (conservative) | `distributed_fallback` gauge |
| F-18 | Clock jumps | Monotonic clock used for all durations | No effect (Go `time` monotonic readings) | — |
| F-19 | Retry storm from clients | Rising arrival rate with same keys | Rate limiter per key; fast rejections are cheap; `Retry-After` with jitter | `rejections_total{reason="rate_limited"}` |
| F-20 | Non-idempotent request fails mid-flight | Error after bytes were sent | **Never retried**; `502`/`504` returned to the client | — |
| F-21 | Gateway cold start without any valid configuration (no local upstream, no usable cache, control plane unreachable) | No snapshot | **Fail closed**: start, `/livez` OK, `/readyz` 503, every request `503 not_configured`; never forward to a guessed destination (Phase 5, tested) | `flowshield_configured 0` |

## Failure-mode decision flow (admission)

```mermaid
flowchart TD
    A[Request arrives] --> B{Config snapshot valid?}
    B -- no: impossible after startup --> X[Refuse to start / keep LKG]
    B -- yes --> C{Circuit open?}
    C -- yes --> R1[503 circuit_open + Retry-After]
    C -- no --> D{Rate limit OK?}
    D -- no --> R2[429 rate_limited]
    D -- yes --> E{Controller healthy?}
    E -- no --> F[Use frozen / fallback limit<br/>emit controller_fault]
    E -- yes --> G[Use adaptive limit]
    F --> H{Slot available?}
    G --> H
    H -- yes --> P[Proxy]
    H -- no --> I{Queue has room?}
    I -- no --> R3[503 queue_full]
    I -- yes --> J{Slot before max wait / ctx done?}
    J -- yes --> P
    J -- no --> R4[503 queue_timeout / client_cancelled]
```
