## Scenario: recovery

Failure and recovery: 30 s full unavailability, then 30 s resource exhaustion (75 % of workers lost), under steady 0.5× load.

Schedule: constant 160 req/s for 180s; unavailable t=30–60s; workers×0.25 t=90–120s
Target: http://demo-backend:8000
Config: capacity_rps=320 slo_ms=500 timeout=2s duration_scale=1

| Metric | Count | Rate (/s, whole run) |
|---|---:|---:|
| Offered iterations (completed + dropped) | 28803 | 160.0 |
| Requests sent | 28801 | 160.0 |
| Dropped iterations (generator could not start) | 0 | 0.0 |
| Successful | 18096 | 100.5 |
| **Goodput** (successful ≤ 500 ms) | 17374 | 96.5 |
| Successful but > SLO | 722 | 4.0 |
| Failed (all) | 10705 | 59.5 |
| ↳ timeouts | 5469 | 30.4 |
| ↳ 5xx | 5236 | 29.1 |
| ↳ unexpected 4xx | 0 | 0.0 |
| ↳ other network errors | 0 | 0.0 |
| Of the failures: rejected by FlowShield | 0 | 0.0 |
| Of the failures: FlowShield upstream errors (502/504) | 0 | 0.0 |

| Latency (ms, client-side) | p50 | p95 | p99 | max |
|---|---:|---:|---:|---:|
| All requests | 51.1 | 2000.5 | 2000.9 | 2016.4 |
| Successful | 51.1 | 120.3 | 1617.1 | 1999.2 |
| Failed | 1999.7 | 2000.8 | 2001.0 | 2016.4 |

Run duration: 180.1 s · peak VUs: 401

