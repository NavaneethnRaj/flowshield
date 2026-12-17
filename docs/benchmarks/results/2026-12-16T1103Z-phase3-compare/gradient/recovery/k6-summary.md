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
| Successful | 21092 | 117.1 |
| **Goodput** (successful ≤ 500 ms) | 21092 | 117.1 |
| Successful but > SLO | 0 | 0.0 |
| Failed (all) | 7709 | 42.8 |
| ↳ timeouts | 0 | 0.0 |
| ↳ 5xx | 7709 | 42.8 |
| ↳ unexpected 4xx | 0 | 0.0 |
| ↳ other network errors | 0 | 0.0 |
| Of the failures: rejected by FlowShield | 2909 | 16.2 |
| Of the failures: FlowShield upstream errors (502/504) | 0 | 0.0 |

| Latency (ms, client-side) | p50 | p95 | p99 | max |
|---|---:|---:|---:|---:|
| All requests | 50.9 | 233.0 | 250.5 | 291.8 |
| Successful | 51.2 | 238.7 | 251.7 | 291.8 |
| Failed | 0.9 | 1.4 | 1.6 | 4.8 |

Run duration: 180.1 s · peak VUs: 401

