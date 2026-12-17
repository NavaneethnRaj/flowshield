## Scenario: overload

Sustained overload at 2× nominal capacity on /api/slow.

Schedule: constant 640 req/s for 90s
Target: http://demo-backend:8000
Config: capacity_rps=320 slo_ms=500 timeout=2s duration_scale=1

| Metric | Count | Rate (/s, whole run) |
|---|---:|---:|
| Offered iterations (completed + dropped) | 57601 | 626.0 |
| Requests sent | 57601 | 626.0 |
| Dropped iterations (generator could not start) | 0 | 0.0 |
| Successful | 1134 | 12.3 |
| **Goodput** (successful ≤ 500 ms) | 262 | 2.8 |
| Successful but > SLO | 872 | 9.5 |
| Failed (all) | 56467 | 613.7 |
| ↳ timeouts | 27740 | 301.5 |
| ↳ 5xx | 28727 | 312.2 |
| ↳ unexpected 4xx | 0 | 0.0 |
| ↳ other network errors | 0 | 0.0 |
| Of the failures: rejected by FlowShield | 0 | 0.0 |
| Of the failures: FlowShield upstream errors (502/504) | 0 | 0.0 |

| Latency (ms, client-side) | p50 | p95 | p99 | max |
|---|---:|---:|---:|---:|
| All requests | 400.0 | 2000.8 | 2001.4 | 2039.5 |
| Successful | 1071.0 | 1916.1 | 1991.0 | 1999.1 |
| Failed | 293.0 | 2000.8 | 2001.5 | 2039.5 |

Run duration: 92.0 s · peak VUs: 1600

