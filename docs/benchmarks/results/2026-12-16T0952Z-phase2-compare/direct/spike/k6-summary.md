## Scenario: spike

Sudden spike from 0.5× to 3× nominal capacity, then back to 0.5×.

Schedule: 160 req/s 30s → 960 req/s (2 s ramp) for 30s → 160 req/s for 60s
Target: http://demo-backend:8000
Config: capacity_rps=320 slo_ms=500 timeout=2s duration_scale=1

| Metric | Count | Rate (/s, whole run) |
|---|---:|---:|
| Offered iterations (completed + dropped) | 45433 | 366.2 |
| Requests sent | 45433 | 366.2 |
| Dropped iterations (generator could not start) | 0 | 0.0 |
| Successful | 14209 | 114.5 |
| **Goodput** (successful ≤ 500 ms) | 13017 | 104.9 |
| Successful but > SLO | 1192 | 9.6 |
| Failed (all) | 31224 | 251.7 |
| ↳ timeouts | 11820 | 95.3 |
| ↳ 5xx | 19404 | 156.4 |
| ↳ unexpected 4xx | 0 | 0.0 |
| ↳ other network errors | 0 | 0.0 |
| Of the failures: rejected by FlowShield | 0 | 0.0 |
| Of the failures: FlowShield upstream errors (502/504) | 0 | 0.0 |

| Latency (ms, client-side) | p50 | p95 | p99 | max |
|---|---:|---:|---:|---:|
| All requests | 51.1 | 2000.7 | 2001.1 | 2023.7 |
| Successful | 51.1 | 1048.9 | 1821.7 | 1999.5 |
| Failed | 51.9 | 2000.8 | 2001.1 | 2023.7 |

Run duration: 124.1 s · peak VUs: 2400

