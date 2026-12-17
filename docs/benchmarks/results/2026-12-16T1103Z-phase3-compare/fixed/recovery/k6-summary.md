## Scenario: recovery

Failure and recovery: 30 s full unavailability, then 30 s resource exhaustion (75 % of workers lost), under steady 0.5× load.

Schedule: constant 160 req/s for 180s; unavailable t=30–60s; workers×0.25 t=90–120s
Target: http://gateway:8080
Config: capacity_rps=320 slo_ms=500 timeout=2s duration_scale=1

| Metric | Count | Rate (/s, whole run) |
|---|---:|---:|
| Offered iterations (completed + dropped) | 28803 | 160.0 |
| Requests sent | 28801 | 159.9 |
| Dropped iterations (generator could not start) | 0 | 0.0 |
| Successful | 19237 | 106.8 |
| **Goodput** (successful ≤ 500 ms) | 19237 | 106.8 |
| Successful but > SLO | 0 | 0.0 |
| Failed (all) | 9564 | 53.1 |
| ↳ timeouts | 0 | 0.0 |
| ↳ 5xx | 9564 | 53.1 |
| ↳ unexpected 4xx | 0 | 0.0 |
| ↳ other network errors | 0 | 0.0 |
| Of the failures: rejected by FlowShield | 5228 | 29.0 |
| Of the failures: FlowShield upstream errors (502/504) | 0 | 0.0 |

| Latency (ms, client-side) | p50 | p95 | p99 | max |
|---|---:|---:|---:|---:|
| All requests | 52.6 | 200.9 | 231.5 | 360.9 |
| Successful | 54.2 | 203.6 | 242.3 | 360.9 |
| Failed | 3.8 | 137.9 | 193.5 | 270.4 |

Run duration: 180.1 s · peak VUs: 401

