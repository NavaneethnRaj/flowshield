## Scenario: recovery

Failure and recovery: 30 s full unavailability, then 30 s resource exhaustion (75 % of workers lost), under steady 0.5× load.

Schedule: constant 160 req/s for 180s; unavailable t=30–60s; workers×0.25 t=90–120s
Target: http://gateway:8080
Config: capacity_rps=320 slo_ms=500 timeout=2s duration_scale=1

| Metric | Count | Rate (/s, whole run) |
|---|---:|---:|
| Offered iterations (completed + dropped) | 28803 | 160.0 |
| Requests sent | 28801 | 160.0 |
| Dropped iterations (generator could not start) | 0 | 0.0 |
| Successful | 18665 | 103.7 |
| **Goodput** (successful ≤ 500 ms) | 18074 | 100.4 |
| Successful but > SLO | 591 | 3.3 |
| Failed (all) | 10136 | 56.3 |
| ↳ timeouts | 4229 | 23.5 |
| ↳ 5xx | 5907 | 32.8 |
| ↳ unexpected 4xx | 0 | 0.0 |
| ↳ other network errors | 0 | 0.0 |
| Of the failures: rejected by FlowShield | 1107 | 6.1 |
| Of the failures: FlowShield upstream errors (502/504) | 0 | 0.0 |

| Latency (ms, client-side) | p50 | p95 | p99 | max |
|---|---:|---:|---:|---:|
| All requests | 51.1 | 2000.5 | 2000.9 | 2013.3 |
| Successful | 51.2 | 52.7 | 1452.3 | 1997.9 |
| Failed | 1.2 | 2000.8 | 2001.0 | 2013.3 |

Run duration: 180.1 s · peak VUs: 401

