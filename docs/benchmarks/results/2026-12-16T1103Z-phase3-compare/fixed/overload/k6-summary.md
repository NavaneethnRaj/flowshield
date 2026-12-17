## Scenario: overload

Sustained overload at 2× nominal capacity on /api/slow.

Schedule: constant 640 req/s for 90s
Target: http://gateway:8080
Config: capacity_rps=320 slo_ms=500 timeout=2s duration_scale=1

| Metric | Count | Rate (/s, whole run) |
|---|---:|---:|
| Offered iterations (completed + dropped) | 57601 | 639.7 |
| Requests sent | 57601 | 639.7 |
| Dropped iterations (generator could not start) | 0 | 0.0 |
| Successful | 27129 | 301.3 |
| **Goodput** (successful ≤ 500 ms) | 27129 | 301.3 |
| Successful but > SLO | 0 | 0.0 |
| Failed (all) | 30472 | 338.4 |
| ↳ timeouts | 0 | 0.0 |
| ↳ 5xx | 30472 | 338.4 |
| ↳ unexpected 4xx | 0 | 0.0 |
| ↳ other network errors | 0 | 0.0 |
| Of the failures: rejected by FlowShield | 30472 | 338.4 |
| Of the failures: FlowShield upstream errors (502/504) | 0 | 0.0 |

| Latency (ms, client-side) | p50 | p95 | p99 | max |
|---|---:|---:|---:|---:|
| All requests | 0.6 | 53.1 | 58.7 | 190.0 |
| Successful | 51.2 | 55.2 | 61.8 | 190.0 |
| Failed | 0.2 | 0.7 | 2.4 | 35.1 |

Run duration: 90.0 s · peak VUs: 1600

