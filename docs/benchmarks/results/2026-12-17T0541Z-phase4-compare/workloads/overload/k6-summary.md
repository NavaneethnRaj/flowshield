## Scenario: overload

Sustained overload at 2× nominal capacity on /api/slow.

Schedule: constant 640 req/s for 90s
Target: http://gateway:8080
Config: capacity_rps=320 slo_ms=500 timeout=2s duration_scale=1

| Metric | Count | Rate (/s, whole run) |
|---|---:|---:|
| Offered iterations (completed + dropped) | 57601 | 639.3 |
| Requests sent | 57601 | 639.3 |
| Dropped iterations (generator could not start) | 0 | 0.0 |
| Successful | 27868 | 309.3 |
| **Goodput** (successful ≤ 500 ms) | 27868 | 309.3 |
| Successful but > SLO | 0 | 0.0 |
| Failed (all) | 29733 | 330.0 |
| ↳ timeouts | 0 | 0.0 |
| ↳ 5xx | 29733 | 330.0 |
| ↳ unexpected 4xx | 0 | 0.0 |
| ↳ other network errors | 0 | 0.0 |
| Of the failures: rejected by FlowShield | 29733 | 330.0 |
| Of the failures: FlowShield upstream errors (502/504) | 0 | 0.0 |

| Latency (ms, client-side) | p50 | p95 | p99 | max |
|---|---:|---:|---:|---:|
| All requests | 0.7 | 100.5 | 104.2 | 139.8 |
| Successful | 94.9 | 102.1 | 106.2 | 139.8 |
| Failed | 0.3 | 0.6 | 1.0 | 18.7 |

Run duration: 90.1 s · peak VUs: 1600

