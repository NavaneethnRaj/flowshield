## Scenario: ramp

Gradually increasing traffic from 0.25× to 2× nominal capacity on /api/slow.

Schedule: ramp 80→640 req/s over 120s, hold 15s
Config: capacity_rps=320 slo_ms=500 timeout=2s duration_scale=1

| Metric | Count | Rate (/s, whole run) |
|---|---:|---:|
| Offered iterations (completed + dropped) | 52787 | 385.3 |
| Requests sent | 52787 | 385.3 |
| Dropped iterations (generator could not start) | 0 | 0.0 |
| Successful | 15248 | 111.3 |
| **Goodput** (successful ≤ 500 ms) | 12485 | 91.1 |
| Successful but > SLO | 2763 | 20.2 |
| Failed (all) | 37539 | 274.0 |
| ↳ timeouts | 22365 | 163.2 |
| ↳ 5xx | 15174 | 110.8 |
| ↳ unexpected 4xx | 0 | 0.0 |
| ↳ other network errors | 0 | 0.0 |

| Latency (ms, client-side) | p50 | p95 | p99 | max |
|---|---:|---:|---:|---:|
| All requests | 263.4 | 2000.8 | 2001.2 | 2073.5 |
| Successful | 51.3 | 1533.4 | 1893.4 | 2000.8 |
| Failed | 1998.8 | 2000.9 | 2001.4 | 2073.5 |

Run duration: 137.0 s · peak VUs: 1600

