## Scenario: burst

Repeated micro-bursts: 4 s at 0.5× then 1 s at 2.5× nominal capacity (average 0.9×).

Schedule: 24 cycles of 160 req/s (4 s) / 800 req/s (1 s), 120 s total
Target: http://gateway:8080
Config: capacity_rps=320 slo_ms=500 timeout=2s duration_scale=1

| Metric | Count | Rate (/s, whole run) |
|---|---:|---:|
| Offered iterations (completed + dropped) | 34501 | 286.7 |
| Requests sent | 34501 | 286.7 |
| Dropped iterations (generator could not start) | 0 | 0.0 |
| Successful | 25291 | 210.2 |
| **Goodput** (successful ≤ 500 ms) | 25291 | 210.2 |
| Successful but > SLO | 0 | 0.0 |
| Failed (all) | 9210 | 76.5 |
| ↳ timeouts | 0 | 0.0 |
| ↳ 5xx | 9210 | 76.5 |
| ↳ unexpected 4xx | 0 | 0.0 |
| ↳ other network errors | 0 | 0.0 |
| Of the failures: rejected by FlowShield | 9210 | 76.5 |
| Of the failures: FlowShield upstream errors (502/504) | 0 | 0.0 |

| Latency (ms, client-side) | p50 | p95 | p99 | max |
|---|---:|---:|---:|---:|
| All requests | 250.2 | 351.1 | 367.7 | 414.4 |
| Successful | 54.9 | 352.0 | 378.6 | 414.4 |
| Failed | 250.8 | 251.7 | 252.9 | 258.0 |

Run duration: 120.3 s · peak VUs: 2000

