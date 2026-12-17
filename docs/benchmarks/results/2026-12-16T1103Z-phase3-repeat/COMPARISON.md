# Comparison: direct vs gateway configurations

Source: per-config reports in this directory (aimd, gradient). Values are medians across runs when a scenario ran more than once (n shown).

Goodput = successful responses within the SLO. *Rejected* = responses produced by FlowShield (`X-FlowShield-Reject-Reason`). Latency is client-side (k6), in ms.

## capacity-shift

| Configuration | n | Offered/s | Goodput/s | Goodput/offered | Success p50 | Success p95 | Success p99 | Failed p50 | Failed p99 | Timeouts | 5xx | Rejected by FlowShield | Gateway CPU avg/max % | Gateway mem max MiB | Limit min/mean/max | Limit reversals |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| Gateway, AIMD | 3 | 479 | 206 | 43.0 % | 232.1 | 257.4 | 574.3 | 0.2 | 0.5 | 0 | 59531 | 59531 | 13/23 | 54 | 17/50/80 | 22 |
| Gateway, gradient | 3 | 480 | 207 | 43.1 % | 172.2 | 246.4 | 404.6 | 0.2 | 0.4 | 0 | 59580 | 59580 | 13/35 | 53 | 17/37/70 | 16 |

## Added latency of the gateway (unrestricted proxy − direct)

| Scenario | n (direct/proxy) | Δ p50 (ms) | Δ p95 (ms) | Δ p99 (ms) | direct p50/p99 | proxy p50/p99 |
|---|---:|---:|---:|---:|---:|---:|

Only meaningful where the backend is below capacity (overhead, normal); under overload the difference reflects queueing, not gateway cost.
