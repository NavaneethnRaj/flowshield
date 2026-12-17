## Scenario: overload

Sustained overload at 2× nominal capacity on /api/slow.

Schedule: constant 640 req/s for 90s
Target: http://gateway:8080
Config: capacity_rps=320 slo_ms=500 timeout=2s duration_scale=1

| Metric | Count | Rate (/s, whole run) |
|---|---:|---:|
| Offered iterations (completed + dropped) | 57600 | 634.3 |
| Requests sent | 57600 | 634.3 |
| Dropped iterations (generator could not start) | 0 | 0.0 |
| Successful | 28349 | 312.2 |
| **Goodput** (successful ≤ 500 ms) | 274 | 3.0 |
| Successful but > SLO | 28075 | 309.2 |
| Failed (all) | 29251 | 322.1 |
| ↳ timeouts | 0 | 0.0 |
| ↳ 5xx | 29251 | 322.1 |
| ↳ unexpected 4xx | 0 | 0.0 |
| ↳ other network errors | 0 | 0.0 |
| Of the failures: rejected by FlowShield | 29251 | 322.1 |
| Of the failures: FlowShield upstream errors (502/504) | 0 | 0.0 |

| Latency (ms, client-side) | p50 | p95 | p99 | max |
|---|---:|---:|---:|---:|
| All requests | 0.4 | 821.6 | 828.2 | 841.7 |
| Successful | 811.6 | 825.0 | 830.2 | 841.7 |
| Failed | 0.2 | 0.3 | 0.5 | 13.7 |

Run duration: 90.8 s · peak VUs: 1600

