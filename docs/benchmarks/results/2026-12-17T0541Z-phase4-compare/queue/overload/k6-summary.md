## Scenario: overload

Sustained overload at 2× nominal capacity on /api/slow.

Schedule: constant 640 req/s for 90s
Target: http://gateway:8080
Config: capacity_rps=320 slo_ms=500 timeout=2s duration_scale=1

| Metric | Count | Rate (/s, whole run) |
|---|---:|---:|
| Offered iterations (completed + dropped) | 57601 | 637.7 |
| Requests sent | 57601 | 637.7 |
| Dropped iterations (generator could not start) | 0 | 0.0 |
| Successful | 28041 | 310.4 |
| **Goodput** (successful ≤ 500 ms) | 28041 | 310.4 |
| Successful but > SLO | 0 | 0.0 |
| Failed (all) | 29560 | 327.3 |
| ↳ timeouts | 0 | 0.0 |
| ↳ 5xx | 29560 | 327.3 |
| ↳ unexpected 4xx | 0 | 0.0 |
| ↳ other network errors | 0 | 0.0 |
| Of the failures: rejected by FlowShield | 29560 | 327.3 |
| Of the failures: FlowShield upstream errors (502/504) | 0 | 0.0 |

| Latency (ms, client-side) | p50 | p95 | p99 | max |
|---|---:|---:|---:|---:|
| All requests | 251.7 | 347.8 | 351.8 | 359.8 |
| Successful | 341.2 | 349.7 | 353.1 | 359.8 |
| Failed | 250.9 | 251.6 | 252.0 | 261.3 |

Run duration: 90.3 s · peak VUs: 1600

