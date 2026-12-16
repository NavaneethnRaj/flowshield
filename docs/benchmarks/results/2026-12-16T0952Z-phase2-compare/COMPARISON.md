# Phase 2 comparison: direct vs gateway configurations

Source: per-config reports in this directory (direct, proxy, fixed, ratelimit). Values are medians across runs when a scenario ran more than once (n shown).

Goodput = successful responses within the SLO. *Rejected* = responses produced by FlowShield (`X-FlowShield-Reject-Reason`). Latency is client-side (k6), in ms.

## overhead

| Configuration | n | Offered/s | Goodput/s | Goodput/offered | Success p50 | Success p95 | Success p99 | Failed p50 | Failed p99 | Timeouts | 5xx | Rejected by FlowShield | Gateway CPU max % | Backend CPU max % |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| Direct to backend | 1 | 500 | 500 | 100.0 % | 2.8 | 4.2 | 6.4 | – | – | 0 | 0 | 0 | – | 99 |
| Gateway, unrestricted | 1 | 500 | 500 | 100.0 % | 3.0 | 4.8 | 7.3 | – | – | 0 | 0 | 0 | 51 | 136 |
| Gateway, fixed concurrency | 1 | 500 | 500 | 100.0 % | 3.1 | 5.0 | 8.6 | 1.7 | 3.8 | 0 | 12 | 12 | 48 | 126 |
| Gateway, static rate limit | 1 | 498 | 298 | 59.8 % | 3.1 | 7.0 | 340.0 | 0.2 | 6.3 | 0 | 0 | 11976 | 109 | 97 |

## normal

| Configuration | n | Offered/s | Goodput/s | Goodput/offered | Success p50 | Success p95 | Success p99 | Failed p50 | Failed p99 | Timeouts | 5xx | Rejected by FlowShield | Gateway CPU max % | Backend CPU max % |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| Direct to backend | 1 | 160 | 160 | 100.0 % | 51.1 | 53.4 | 113.3 | – | – | 0 | 0 | 0 | – | 106 |
| Gateway, unrestricted | 1 | 160 | 160 | 100.0 % | 51.4 | 52.9 | 53.8 | – | – | 0 | 0 | 0 | 18 | 86 |
| Gateway, fixed concurrency | 1 | 160 | 160 | 100.0 % | 51.4 | 53.0 | 53.8 | – | – | 0 | 0 | 0 | 18 | 90 |
| Gateway, static rate limit | 1 | 160 | 160 | 100.0 % | 52.0 | 158.9 | 385.5 | – | – | 0 | 0 | 0 | 80 | 163 |

## spike

| Configuration | n | Offered/s | Goodput/s | Goodput/offered | Success p50 | Success p95 | Success p99 | Failed p50 | Failed p99 | Timeouts | 5xx | Rejected by FlowShield | Gateway CPU max % | Backend CPU max % |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| Direct to backend | 1 | 366 | 105 | 28.7 % | 51.1 | 1050.1 | 1821.8 | 51.9 | 2001.1 | 11820 | 19404 | 0 | – | 167 |
| Gateway, unrestricted | 1 | 366 | 105 | 28.6 % | 51.6 | 1040.3 | 1808.9 | 66.4 | 2001.1 | 11712 | 19538 | 0 | 115 | 143 |
| Gateway, fixed concurrency | 1 | 366 | 187 | 51.1 % | 52.1 | 87.5 | 197.6 | 0.3 | 46.3 | 0 | 22198 | 22198 | 88 | 160 |
| Gateway, static rate limit | 1 | 366 | 198 | 54.1 % | 51.4 | 53.8 | 92.0 | 0.2 | 0.8 | 0 | 0 | 20861 | 45 | 124 |

## overload

| Configuration | n | Offered/s | Goodput/s | Goodput/offered | Success p50 | Success p95 | Success p99 | Failed p50 | Failed p99 | Timeouts | 5xx | Rejected by FlowShield | Gateway CPU max % | Backend CPU max % |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| Direct to backend | 1 | 626 | 3 | 0.4 % | 1018.2 | 1900.0 | 1978.1 | 765.0 | 2003.5 | 27301 | 29170 | 0 | – | 184 |
| Gateway, unrestricted | 1 | 626 | 3 | 0.5 % | 996.7 | 1905.1 | 1982.1 | 644.7 | 2002.0 | 26356 | 30120 | 0 | 205 | 203 |
| Gateway, fixed concurrency | 1 | 640 | 265 | 41.4 % | 52.2 | 95.7 | 167.3 | 0.5 | 45.7 | 0 | 33759 | 33759 | 123 | 139 |
| Gateway, static rate limit | 1 | 640 | 300 | 46.9 % | 51.4 | 57.3 | 100.9 | 0.2 | 0.9 | 0 | 0 | 30578 | 43 | 135 |

## Added latency of the gateway (unrestricted proxy − direct)

| Scenario | n (direct/proxy) | Δ p50 (ms) | Δ p95 (ms) | Δ p99 (ms) | direct p50/p99 | proxy p50/p99 |
|---|---:|---:|---:|---:|---:|---:|
| overhead | 1/1 | +0.12 | +0.64 | +0.86 | 2.8/6.4 | 3.0/7.3 |
| normal | 1/1 | +0.24 | -0.52 | -59.46 | 51.1/113.3 | 51.4/53.8 |
| spike | 1/1 | +0.53 | -9.76 | -12.92 | 51.1/1821.8 | 51.6/1808.9 |
| overload | 1/1 | -21.53 | +5.03 | +4.00 | 1018.2/1978.1 | 996.7/1982.1 |

Only meaningful where the backend is below capacity (overhead, normal); under overload the difference reflects queueing, not gateway cost.
