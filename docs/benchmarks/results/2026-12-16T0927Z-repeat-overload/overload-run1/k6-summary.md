## Scenario: overload

Sustained overload at 2× nominal capacity on /api/slow.

Schedule: constant 640 req/s for 90s
Config: capacity_rps=320 slo_ms=500 timeout=2s duration_scale=1

| Metric | Count | Rate (/s, whole run) |
|---|---:|---:|
| Offered iterations (completed + dropped) | 57601 | 626.2 |
| Requests sent | 57601 | 626.2 |
| Dropped iterations (generator could not start) | 0 | 0.0 |
| Successful | 1148 | 12.5 |
| **Goodput** (successful ≤ 500 ms) | 272 | 3.0 |
| Successful but > SLO | 876 | 9.5 |
| Failed (all) | 56453 | 613.7 |
| ↳ timeouts | 26900 | 292.4 |
| ↳ 5xx | 29553 | 321.3 |
| ↳ unexpected 4xx | 0 | 0.0 |
| ↳ other network errors | 0 | 0.0 |

| Latency (ms, client-side) | p50 | p95 | p99 | max |
|---|---:|---:|---:|---:|
| All requests | 1016.1 | 2000.9 | 2002.1 | 2060.8 |
| Successful | 976.1 | 1902.6 | 1978.2 | 1999.6 |
| Failed | 1039.8 | 2000.9 | 2002.2 | 2060.8 |

Run duration: 92.0 s · peak VUs: 1600

