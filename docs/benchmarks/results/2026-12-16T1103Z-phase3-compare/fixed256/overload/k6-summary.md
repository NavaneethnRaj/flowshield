## Scenario: overload

Sustained overload at 2× nominal capacity on /api/slow.

Schedule: constant 640 req/s for 90s
Target: http://gateway:8080
Config: capacity_rps=320 slo_ms=500 timeout=2s duration_scale=1

| Metric | Count | Rate (/s, whole run) |
|---|---:|---:|
| Offered iterations (completed + dropped) | 57601 | 634.4 |
| Requests sent | 57601 | 634.4 |
| Dropped iterations (generator could not start) | 0 | 0.0 |
| Successful | 28374 | 312.5 |
| **Goodput** (successful ≤ 500 ms) | 263 | 2.9 |
| Successful but > SLO | 28111 | 309.6 |
| Failed (all) | 29227 | 321.9 |
| ↳ timeouts | 0 | 0.0 |
| ↳ 5xx | 29227 | 321.9 |
| ↳ unexpected 4xx | 0 | 0.0 |
| ↳ other network errors | 0 | 0.0 |
| Of the failures: rejected by FlowShield | 29227 | 321.9 |
| Of the failures: FlowShield upstream errors (502/504) | 0 | 0.0 |

| Latency (ms, client-side) | p50 | p95 | p99 | max |
|---|---:|---:|---:|---:|
| All requests | 0.5 | 821.2 | 827.7 | 841.5 |
| Successful | 811.6 | 824.4 | 830.1 | 841.5 |
| Failed | 0.2 | 0.4 | 0.6 | 4.3 |

Run duration: 90.8 s · peak VUs: 1600

