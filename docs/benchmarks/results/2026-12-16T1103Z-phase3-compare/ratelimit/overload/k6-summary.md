## Scenario: overload

Sustained overload at 2× nominal capacity on /api/slow.

Schedule: constant 640 req/s for 90s
Target: http://gateway:8080
Config: capacity_rps=320 slo_ms=500 timeout=2s duration_scale=1

| Metric | Count | Rate (/s, whole run) |
|---|---:|---:|
| Offered iterations (completed + dropped) | 57600 | 639.6 |
| Requests sent | 57600 | 639.6 |
| Dropped iterations (generator could not start) | 0 | 0.0 |
| Successful | 27018 | 300.0 |
| **Goodput** (successful ≤ 500 ms) | 27018 | 300.0 |
| Successful but > SLO | 0 | 0.0 |
| Failed (all) | 30582 | 339.6 |
| ↳ timeouts | 0 | 0.0 |
| ↳ 5xx | 0 | 0.0 |
| ↳ unexpected 4xx | 30582 | 339.6 |
| ↳ other network errors | 0 | 0.0 |
| Of the failures: rejected by FlowShield | 30582 | 339.6 |
| Of the failures: FlowShield upstream errors (502/504) | 0 | 0.0 |

| Latency (ms, client-side) | p50 | p95 | p99 | max |
|---|---:|---:|---:|---:|
| All requests | 0.5 | 52.7 | 68.5 | 158.7 |
| Successful | 51.3 | 54.3 | 103.6 | 158.7 |
| Failed | 0.2 | 0.5 | 0.8 | 7.9 |

Run duration: 90.1 s · peak VUs: 1600

