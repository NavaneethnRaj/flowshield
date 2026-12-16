# Phase 2 comparison: direct vs gateway configurations

Source: per-config reports in this directory (direct, proxy). Values are medians across runs when a scenario ran more than once (n shown).

Goodput = successful responses within the SLO. *Rejected* = responses produced by FlowShield (`X-FlowShield-Reject-Reason`). Latency is client-side (k6), in ms.

## overhead

| Configuration | n | Offered/s | Goodput/s | Goodput/offered | Success p50 | Success p95 | Success p99 | Failed p50 | Failed p99 | Timeouts | 5xx | Rejected by FlowShield | Gateway CPU max % | Backend CPU max % |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| Direct to backend | 3 | 500 | 500 | 100.0 % | 2.9 | 4.8 | 9.1 | – | – | 0 | 0 | 0 | – | 135 |
| Gateway, unrestricted | 3 | 500 | 500 | 100.0 % | 3.1 | 5.5 | 10.6 | – | – | 0 | 0 | 0 | 42 | 143 |

## Added latency of the gateway (unrestricted proxy − direct)

| Scenario | n (direct/proxy) | Δ p50 (ms) | Δ p95 (ms) | Δ p99 (ms) | direct p50/p99 | proxy p50/p99 |
|---|---:|---:|---:|---:|---:|---:|
| overhead | 3/3 | +0.17 | +0.66 | +1.54 | 2.9/9.1 | 3.1/10.6 |

Only meaningful where the backend is below capacity (overhead, normal); under overload the difference reflects queueing, not gateway cost.
