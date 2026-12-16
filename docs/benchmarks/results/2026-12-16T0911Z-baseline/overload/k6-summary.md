## Scenario: overload

Sustained overload at 2× nominal capacity on /api/slow.

Schedule: constant 640 req/s for 90s
Config: capacity_rps=320 slo_ms=500 timeout=2s duration_scale=1

| Metric | Count | Rate (/s, whole run) |
|---|---:|---:|
| Offered iterations (completed + dropped) | 57601 | 626.1 |
| Requests sent | 57601 | 626.1 |
| Dropped iterations (generator could not start) | 0 | 0.0 |
| Successful | 1193 | 13.0 |
| **Goodput** (successful ≤ 500 ms) | 274 | 3.0 |
| Successful but > SLO | 919 | 10.0 |
| Failed (all) | 56408 | 613.1 |
| ↳ timeouts | 27321 | 297.0 |
| ↳ 5xx | 29087 | 316.2 |
| ↳ unexpected 4xx | 0 | 0.0 |
| ↳ other network errors | 0 | 0.0 |

| Latency (ms, client-side) | p50 | p95 | p99 | max |
|---|---:|---:|---:|---:|
| All requests | 927.6 | 2000.9 | 2003.4 | 2298.3 |
| Successful | 1028.4 | 1908.0 | 1985.0 | 1989.6 |
| Failed | 793.8 | 2000.9 | 2003.7 | 2298.3 |

Run duration: 92.0 s · peak VUs: 1600

