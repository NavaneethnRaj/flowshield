## Scenario: overload

Sustained overload at 2× nominal capacity on /api/slow.

Schedule: constant 640 req/s for 90s
Target: http://gateway:8080
Config: capacity_rps=320 slo_ms=500 timeout=2s duration_scale=1

| Metric | Count | Rate (/s, whole run) |
|---|---:|---:|
| Offered iterations (completed + dropped) | 57601 | 626.0 |
| Requests sent | 57601 | 626.0 |
| Dropped iterations (generator could not start) | 0 | 0.0 |
| Successful | 1125 | 12.2 |
| **Goodput** (successful ≤ 500 ms) | 272 | 3.0 |
| Successful but > SLO | 853 | 9.3 |
| Failed (all) | 56476 | 613.8 |
| ↳ timeouts | 26356 | 286.5 |
| ↳ 5xx | 30120 | 327.4 |
| ↳ unexpected 4xx | 0 | 0.0 |
| ↳ other network errors | 0 | 0.0 |
| Of the failures: rejected by FlowShield | 0 | 0.0 |
| Of the failures: FlowShield upstream errors (502/504) | 0 | 0.0 |

| Latency (ms, client-side) | p50 | p95 | p99 | max |
|---|---:|---:|---:|---:|
| All requests | 693.9 | 2000.8 | 2002.0 | 2020.5 |
| Successful | 996.7 | 1905.0 | 1982.0 | 1988.2 |
| Failed | 645.1 | 2000.9 | 2002.0 | 2020.5 |

Run duration: 92.0 s · peak VUs: 1600

