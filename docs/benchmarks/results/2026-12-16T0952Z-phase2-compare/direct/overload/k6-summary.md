## Scenario: overload

Sustained overload at 2× nominal capacity on /api/slow.

Schedule: constant 640 req/s for 90s
Target: http://demo-backend:8000
Config: capacity_rps=320 slo_ms=500 timeout=2s duration_scale=1

| Metric | Count | Rate (/s, whole run) |
|---|---:|---:|
| Offered iterations (completed + dropped) | 57601 | 626.1 |
| Requests sent | 57601 | 626.1 |
| Dropped iterations (generator could not start) | 0 | 0.0 |
| Successful | 1130 | 12.3 |
| **Goodput** (successful ≤ 500 ms) | 256 | 2.8 |
| Successful but > SLO | 874 | 9.5 |
| Failed (all) | 56471 | 613.8 |
| ↳ timeouts | 27301 | 296.7 |
| ↳ 5xx | 29170 | 317.1 |
| ↳ unexpected 4xx | 0 | 0.0 |
| ↳ other network errors | 0 | 0.0 |
| Of the failures: rejected by FlowShield | 0 | 0.0 |
| Of the failures: FlowShield upstream errors (502/504) | 0 | 0.0 |

| Latency (ms, client-side) | p50 | p95 | p99 | max |
|---|---:|---:|---:|---:|
| All requests | 839.9 | 2000.9 | 2003.4 | 2063.5 |
| Successful | 1018.6 | 1899.8 | 1977.8 | 2000.1 |
| Failed | 765.0 | 2000.9 | 2003.4 | 2063.5 |

Run duration: 92.0 s · peak VUs: 1600

