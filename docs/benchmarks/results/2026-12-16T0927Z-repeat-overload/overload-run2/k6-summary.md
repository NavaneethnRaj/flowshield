## Scenario: overload

Sustained overload at 2× nominal capacity on /api/slow.

Schedule: constant 640 req/s for 90s
Config: capacity_rps=320 slo_ms=500 timeout=2s duration_scale=1

| Metric | Count | Rate (/s, whole run) |
|---|---:|---:|
| Offered iterations (completed + dropped) | 57601 | 626.1 |
| Requests sent | 57601 | 626.1 |
| Dropped iterations (generator could not start) | 0 | 0.0 |
| Successful | 1142 | 12.4 |
| **Goodput** (successful ≤ 500 ms) | 265 | 2.9 |
| Successful but > SLO | 877 | 9.5 |
| Failed (all) | 56459 | 613.6 |
| ↳ timeouts | 27559 | 299.5 |
| ↳ 5xx | 28900 | 314.1 |
| ↳ unexpected 4xx | 0 | 0.0 |
| ↳ other network errors | 0 | 0.0 |

| Latency (ms, client-side) | p50 | p95 | p99 | max |
|---|---:|---:|---:|---:|
| All requests | 492.8 | 2000.8 | 2002.0 | 2074.2 |
| Successful | 1048.6 | 1905.0 | 1981.0 | 2000.0 |
| Failed | 355.5 | 2000.9 | 2002.1 | 2074.2 |

Run duration: 92.0 s · peak VUs: 1600

