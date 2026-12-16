## Scenario: recovery

Failure and recovery: 30 s full unavailability, then 30 s resource exhaustion (75 % of workers lost), under steady 0.5× load.

Schedule: constant 160 req/s for 180s; unavailable t=30–60s; workers×0.25 t=90–120s
Config: capacity_rps=320 slo_ms=500 timeout=2s duration_scale=1

| Metric | Count | Rate (/s, whole run) |
|---|---:|---:|
| Offered iterations (completed + dropped) | 28803 | 160.0 |
| Requests sent | 28801 | 160.0 |
| Dropped iterations (generator could not start) | 0 | 0.0 |
| Successful | 18091 | 100.5 |
| **Goodput** (successful ≤ 500 ms) | 17367 | 96.5 |
| Successful but > SLO | 724 | 4.0 |
| Failed (all) | 10710 | 59.5 |
| ↳ timeouts | 5434 | 30.2 |
| ↳ 5xx | 5276 | 29.3 |
| ↳ unexpected 4xx | 0 | 0.0 |
| ↳ other network errors | 0 | 0.0 |

| Latency (ms, client-side) | p50 | p95 | p99 | max |
|---|---:|---:|---:|---:|
| All requests | 51.2 | 2000.5 | 2001.0 | 2028.8 |
| Successful | 51.2 | 127.1 | 1625.8 | 1996.1 |
| Failed | 1998.1 | 2000.8 | 2001.6 | 2028.8 |

Run duration: 180.1 s · peak VUs: 401

