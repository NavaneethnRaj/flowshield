## Scenario: overload

Sustained overload at 2× nominal capacity on /api/slow.

Schedule: constant 640 req/s for 90s
Config: capacity_rps=320 slo_ms=500 timeout=2s duration_scale=1

| Metric | Count | Rate (/s, whole run) |
|---|---:|---:|
| Offered iterations (completed + dropped) | 57601 | 626.1 |
| Requests sent | 57601 | 626.1 |
| Dropped iterations (generator could not start) | 0 | 0.0 |
| Successful | 1116 | 12.1 |
| **Goodput** (successful ≤ 500 ms) | 272 | 3.0 |
| Successful but > SLO | 844 | 9.2 |
| Failed (all) | 56485 | 614.0 |
| ↳ timeouts | 27570 | 299.7 |
| ↳ 5xx | 28915 | 314.3 |
| ↳ unexpected 4xx | 0 | 0.0 |
| ↳ other network errors | 0 | 0.0 |

| Latency (ms, client-side) | p50 | p95 | p99 | max |
|---|---:|---:|---:|---:|
| All requests | 402.6 | 2000.8 | 2001.6 | 2028.6 |
| Successful | 1068.5 | 1911.5 | 1977.6 | 2000.1 |
| Failed | 287.0 | 2000.9 | 2001.7 | 2028.6 |

Run duration: 92.0 s · peak VUs: 1600

