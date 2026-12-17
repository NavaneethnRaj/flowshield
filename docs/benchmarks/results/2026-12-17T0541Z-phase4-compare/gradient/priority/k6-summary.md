## Scenario: priority

Two classes (50% interactive, 50% batch, X-Workload header) at 2× nominal capacity on /api/slow.

Schedule: 640 req/s for 120s
Target: http://gateway:8080
Config: capacity_rps=320 slo_ms=500 timeout=2s duration_scale=1

| Metric | Count | Rate (/s, whole run) |
|---|---:|---:|
| Offered iterations (completed + dropped) | 76800 | 639.4 |
| Requests sent | 76800 | 639.4 |
| Dropped iterations (generator could not start) | 0 | 0.0 |
| Successful | 37170 | 309.5 |
| **Goodput** (successful ≤ 500 ms) | 37170 | 309.5 |
| Successful but > SLO | 0 | 0.0 |
| Failed (all) | 39630 | 330.0 |
| ↳ timeouts | 0 | 0.0 |
| ↳ 5xx | 39630 | 330.0 |
| ↳ unexpected 4xx | 0 | 0.0 |
| ↳ other network errors | 0 | 0.0 |
| Of the failures: rejected by FlowShield | 39630 | 330.0 |
| Of the failures: FlowShield upstream errors (502/504) | 0 | 0.0 |

| Latency (ms, client-side) | p50 | p95 | p99 | max |
|---|---:|---:|---:|---:|
| All requests | 0.7 | 101.9 | 111.0 | 135.2 |
| Successful | 96.7 | 103.6 | 121.9 | 135.2 |
| Failed | 0.2 | 0.6 | 0.9 | 14.6 |

Run duration: 120.1 s · peak VUs: 1600

