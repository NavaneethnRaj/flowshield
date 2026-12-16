## Scenario: overload

Sustained overload at 2× nominal capacity on /api/slow.

Schedule: constant 640 req/s for 90s
Target: http://gateway:8080
Config: capacity_rps=320 slo_ms=500 timeout=2s duration_scale=1

| Metric | Count | Rate (/s, whole run) |
|---|---:|---:|
| Offered iterations (completed + dropped) | 57601 | 639.6 |
| Requests sent | 57601 | 639.6 |
| Dropped iterations (generator could not start) | 0 | 0.0 |
| Successful | 23842 | 264.7 |
| **Goodput** (successful ≤ 500 ms) | 23842 | 264.7 |
| Successful but > SLO | 0 | 0.0 |
| Failed (all) | 33759 | 374.8 |
| ↳ timeouts | 0 | 0.0 |
| ↳ 5xx | 33759 | 374.8 |
| ↳ unexpected 4xx | 0 | 0.0 |
| ↳ other network errors | 0 | 0.0 |
| Of the failures: rejected by FlowShield | 33759 | 374.8 |
| Of the failures: FlowShield upstream errors (502/504) | 0 | 0.0 |

| Latency (ms, client-side) | p50 | p95 | p99 | max |
|---|---:|---:|---:|---:|
| All requests | 2.6 | 74.1 | 124.3 | 468.3 |
| Successful | 52.2 | 95.7 | 167.2 | 468.3 |
| Failed | 0.5 | 7.4 | 45.6 | 318.8 |

Run duration: 90.1 s · peak VUs: 1600

