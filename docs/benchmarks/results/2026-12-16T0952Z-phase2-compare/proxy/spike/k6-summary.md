## Scenario: spike

Sudden spike from 0.5× to 3× nominal capacity, then back to 0.5×.

Schedule: 160 req/s 30s → 960 req/s (2 s ramp) for 30s → 160 req/s for 60s
Target: http://gateway:8080
Config: capacity_rps=320 slo_ms=500 timeout=2s duration_scale=1

| Metric | Count | Rate (/s, whole run) |
|---|---:|---:|
| Offered iterations (completed + dropped) | 45433 | 366.2 |
| Requests sent | 45433 | 366.2 |
| Dropped iterations (generator could not start) | 0 | 0.0 |
| Successful | 14183 | 114.3 |
| **Goodput** (successful ≤ 500 ms) | 13011 | 104.9 |
| Successful but > SLO | 1172 | 9.4 |
| Failed (all) | 31250 | 251.9 |
| ↳ timeouts | 11712 | 94.4 |
| ↳ 5xx | 19538 | 157.5 |
| ↳ unexpected 4xx | 0 | 0.0 |
| ↳ other network errors | 0 | 0.0 |
| Of the failures: rejected by FlowShield | 0 | 0.0 |
| Of the failures: FlowShield upstream errors (502/504) | 0 | 0.0 |

| Latency (ms, client-side) | p50 | p95 | p99 | max |
|---|---:|---:|---:|---:|
| All requests | 51.7 | 2000.7 | 2001.0 | 2023.1 |
| Successful | 51.6 | 1040.1 | 1808.7 | 1995.9 |
| Failed | 66.5 | 2000.8 | 2001.1 | 2023.1 |

Run duration: 124.1 s · peak VUs: 2400

