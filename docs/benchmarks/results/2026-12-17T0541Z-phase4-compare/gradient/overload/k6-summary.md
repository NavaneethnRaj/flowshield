## Scenario: overload

Sustained overload at 2× nominal capacity on /api/slow.

Schedule: constant 640 req/s for 90s
Target: http://gateway:8080
Config: capacity_rps=320 slo_ms=500 timeout=2s duration_scale=1

| Metric | Count | Rate (/s, whole run) |
|---|---:|---:|
| Offered iterations (completed + dropped) | 57600 | 638.6 |
| Requests sent | 57600 | 638.6 |
| Dropped iterations (generator could not start) | 0 | 0.0 |
| Successful | 26177 | 290.2 |
| **Goodput** (successful ≤ 500 ms) | 26177 | 290.2 |
| Successful but > SLO | 0 | 0.0 |
| Failed (all) | 31423 | 348.4 |
| ↳ timeouts | 0 | 0.0 |
| ↳ 5xx | 31423 | 348.4 |
| ↳ unexpected 4xx | 0 | 0.0 |
| ↳ other network errors | 0 | 0.0 |
| Of the failures: rejected by FlowShield | 31423 | 348.4 |
| Of the failures: FlowShield upstream errors (502/504) | 0 | 0.0 |

| Latency (ms, client-side) | p50 | p95 | p99 | max |
|---|---:|---:|---:|---:|
| All requests | 3.0 | 164.5 | 190.1 | 484.1 |
| Successful | 98.5 | 183.8 | 195.6 | 484.1 |
| Failed | 0.5 | 4.5 | 11.9 | 40.2 |

Run duration: 90.2 s · peak VUs: 1600

