## Scenario: recovery

Failure and recovery: 30 s full unavailability, then 30 s resource exhaustion (75 % of workers lost), under steady 0.5× load.

Schedule: constant 160 req/s for 180s; unavailable t=30–60s; workers×0.25 t=90–120s
Target: http://gateway:8080
Config: capacity_rps=320 slo_ms=500 timeout=2s duration_scale=1

| Metric | Count | Rate (/s, whole run) |
|---|---:|---:|
| Offered iterations (completed + dropped) | 28802 | 160.0 |
| Requests sent | 28800 | 160.0 |
| Dropped iterations (generator could not start) | 0 | 0.0 |
| Successful | 18628 | 103.5 |
| **Goodput** (successful ≤ 500 ms) | 18018 | 100.1 |
| Successful but > SLO | 610 | 3.4 |
| Failed (all) | 10172 | 56.5 |
| ↳ timeouts | 4268 | 23.7 |
| ↳ 5xx | 5904 | 32.8 |
| ↳ unexpected 4xx | 0 | 0.0 |
| ↳ other network errors | 0 | 0.0 |
| Of the failures: rejected by FlowShield | 1105 | 6.1 |
| Of the failures: FlowShield upstream errors (502/504) | 0 | 0.0 |

| Latency (ms, client-side) | p50 | p95 | p99 | max |
|---|---:|---:|---:|---:|
| All requests | 51.6 | 2000.4 | 2000.8 | 2017.4 |
| Successful | 51.8 | 170.4 | 1359.8 | 1998.4 |
| Failed | 1.9 | 2000.7 | 2001.0 | 2017.4 |

Run duration: 180.1 s · peak VUs: 401

