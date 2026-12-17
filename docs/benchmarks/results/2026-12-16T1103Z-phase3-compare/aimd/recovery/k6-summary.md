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
| Successful | 21321 | 118.4 |
| **Goodput** (successful ≤ 500 ms) | 21321 | 118.4 |
| Successful but > SLO | 0 | 0.0 |
| Failed (all) | 7479 | 41.5 |
| ↳ timeouts | 0 | 0.0 |
| ↳ 5xx | 7479 | 41.5 |
| ↳ unexpected 4xx | 0 | 0.0 |
| ↳ other network errors | 0 | 0.0 |
| Of the failures: rejected by FlowShield | 2681 | 14.9 |
| Of the failures: FlowShield upstream errors (502/504) | 0 | 0.0 |

| Latency (ms, client-side) | p50 | p95 | p99 | max |
|---|---:|---:|---:|---:|
| All requests | 51.2 | 237.0 | 251.6 | 298.3 |
| Successful | 51.6 | 241.5 | 253.7 | 298.3 |
| Failed | 0.9 | 1.5 | 2.4 | 8.7 |

Run duration: 180.0 s · peak VUs: 401

