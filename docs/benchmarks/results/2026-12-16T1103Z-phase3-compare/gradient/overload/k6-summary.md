## Scenario: overload

Sustained overload at 2× nominal capacity on /api/slow.

Schedule: constant 640 req/s for 90s
Target: http://gateway:8080
Config: capacity_rps=320 slo_ms=500 timeout=2s duration_scale=1

| Metric | Count | Rate (/s, whole run) |
|---|---:|---:|
| Offered iterations (completed + dropped) | 57601 | 639.2 |
| Requests sent | 57601 | 639.2 |
| Dropped iterations (generator could not start) | 0 | 0.0 |
| Successful | 27884 | 309.4 |
| **Goodput** (successful ≤ 500 ms) | 27884 | 309.4 |
| Successful but > SLO | 0 | 0.0 |
| Failed (all) | 29717 | 329.8 |
| ↳ timeouts | 0 | 0.0 |
| ↳ 5xx | 29717 | 329.8 |
| ↳ unexpected 4xx | 0 | 0.0 |
| ↳ other network errors | 0 | 0.0 |
| Of the failures: rejected by FlowShield | 29717 | 329.8 |
| Of the failures: FlowShield upstream errors (502/504) | 0 | 0.0 |

| Latency (ms, client-side) | p50 | p95 | p99 | max |
|---|---:|---:|---:|---:|
| All requests | 0.4 | 110.9 | 130.2 | 138.6 |
| Successful | 97.3 | 125.7 | 131.8 | 138.6 |
| Failed | 0.2 | 0.3 | 0.5 | 13.2 |

Run duration: 90.1 s · peak VUs: 1600

