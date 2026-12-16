# Phase 2 comparison: direct vs gateway configurations

Source: per-config reports in this directory (proxy, ratelimit). Values are medians across runs when a scenario ran more than once (n shown).

Goodput = successful responses within the SLO. *Rejected* = responses produced by FlowShield (`X-FlowShield-Reject-Reason`). Latency is client-side (k6), in ms.

## normal

| Configuration | n | Offered/s | Goodput/s | Goodput/offered | Success p50 | Success p95 | Success p99 | Failed p50 | Failed p99 | Timeouts | 5xx | Rejected by FlowShield | Gateway CPU max % | Backend CPU max % |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| Gateway, unrestricted | 2 | 160 | 160 | 100.0 % | 51.4 | 53.0 | 53.9 | – | – | 0 | 0 | 0 | 17 | 82 |
| Gateway, static rate limit | 2 | 160 | 160 | 100.0 % | 51.5 | 53.2 | 60.8 | – | – | 0 | 0 | 0 | 19 | 92 |

## Added latency of the gateway (unrestricted proxy − direct)

| Scenario | n (direct/proxy) | Δ p50 (ms) | Δ p95 (ms) | Δ p99 (ms) | direct p50/p99 | proxy p50/p99 |
|---|---:|---:|---:|---:|---:|---:|

Only meaningful where the backend is below capacity (overhead, normal); under overload the difference reflects queueing, not gateway cost.
