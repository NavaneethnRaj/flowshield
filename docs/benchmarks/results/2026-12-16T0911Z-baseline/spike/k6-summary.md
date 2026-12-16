## Scenario: spike

Sudden spike from 0.5× to 3× nominal capacity, then back to 0.5×.

Schedule: 160 req/s 30s → 960 req/s (2 s ramp) for 30s → 160 req/s for 60s
Config: capacity_rps=320 slo_ms=500 timeout=2s duration_scale=1

| Metric | Count | Rate (/s, whole run) |
|---|---:|---:|
| Offered iterations (completed + dropped) | 45435 | 366.2 |
| Requests sent | 45435 | 366.2 |
| Dropped iterations (generator could not start) | 0 | 0.0 |
| Successful | 14251 | 114.9 |
| **Goodput** (successful ≤ 500 ms) | 13040 | 105.1 |
| Successful but > SLO | 1211 | 9.8 |
| Failed (all) | 31184 | 251.4 |
| ↳ timeouts | 12415 | 100.1 |
| ↳ 5xx | 18769 | 151.3 |
| ↳ unexpected 4xx | 0 | 0.0 |
| ↳ other network errors | 0 | 0.0 |

| Latency (ms, client-side) | p50 | p95 | p99 | max |
|---|---:|---:|---:|---:|
| All requests | 50.6 | 2000.7 | 2001.0 | 2018.8 |
| Successful | 50.8 | 1098.4 | 1821.6 | 1999.8 |
| Failed | 5.0 | 2000.8 | 2001.1 | 2018.8 |

Run duration: 124.1 s · peak VUs: 2400

