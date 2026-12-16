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
| Successful | 27023 | 300.1 |
| **Goodput** (successful ≤ 500 ms) | 27023 | 300.1 |
| Successful but > SLO | 0 | 0.0 |
| Failed (all) | 30578 | 339.5 |
| ↳ timeouts | 0 | 0.0 |
| ↳ 5xx | 0 | 0.0 |
| ↳ unexpected 4xx | 30578 | 339.5 |
| ↳ other network errors | 0 | 0.0 |
| Of the failures: rejected by FlowShield | 30578 | 339.5 |
| Of the failures: FlowShield upstream errors (502/504) | 0 | 0.0 |

| Latency (ms, client-side) | p50 | p95 | p99 | max |
|---|---:|---:|---:|---:|
| All requests | 0.5 | 53.1 | 74.9 | 142.0 |
| Successful | 51.4 | 57.3 | 100.9 | 142.0 |
| Failed | 0.2 | 0.6 | 0.9 | 12.6 |

Run duration: 90.1 s · peak VUs: 1600

