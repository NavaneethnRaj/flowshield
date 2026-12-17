## Scenario: priority

Two classes (50% interactive, 50% batch, X-Workload header) at 2× nominal capacity on /api/slow.

Schedule: 640 req/s for 120s
Target: http://gateway:8080
Config: capacity_rps=320 slo_ms=500 timeout=2s duration_scale=1

| Metric | Count | Rate (/s, whole run) |
|---|---:|---:|
| Offered iterations (completed + dropped) | 76800 | 638.1 |
| Requests sent | 76800 | 638.1 |
| Dropped iterations (generator could not start) | 0 | 0.0 |
| Successful | 37043 | 307.8 |
| **Goodput** (successful ≤ 500 ms) | 37043 | 307.8 |
| Successful but > SLO | 0 | 0.0 |
| Failed (all) | 39757 | 330.3 |
| ↳ timeouts | 0 | 0.0 |
| ↳ 5xx | 39757 | 330.3 |
| ↳ unexpected 4xx | 0 | 0.0 |
| ↳ other network errors | 0 | 0.0 |
| Of the failures: rejected by FlowShield | 39757 | 330.3 |
| Of the failures: FlowShield upstream errors (502/504) | 0 | 0.0 |

| Latency (ms, client-side) | p50 | p95 | p99 | max |
|---|---:|---:|---:|---:|
| All requests | 251.4 | 345.9 | 357.0 | 403.8 |
| Successful | 317.6 | 351.3 | 363.5 | 403.8 |
| Failed | 250.8 | 251.5 | 251.8 | 265.8 |

Run duration: 120.4 s · peak VUs: 1600

