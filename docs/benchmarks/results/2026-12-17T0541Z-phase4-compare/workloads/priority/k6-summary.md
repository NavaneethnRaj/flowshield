## Scenario: priority

Two classes (50% interactive, 50% batch, X-Workload header) at 2× nominal capacity on /api/slow.

Schedule: 640 req/s for 120s
Target: http://gateway:8080
Config: capacity_rps=320 slo_ms=500 timeout=2s duration_scale=1

| Metric | Count | Rate (/s, whole run) |
|---|---:|---:|
| Offered iterations (completed + dropped) | 76800 | 638.2 |
| Requests sent | 76800 | 638.2 |
| Dropped iterations (generator could not start) | 0 | 0.0 |
| Successful | 37341 | 310.3 |
| **Goodput** (successful ≤ 500 ms) | 37341 | 310.3 |
| Successful but > SLO | 0 | 0.0 |
| Failed (all) | 39459 | 327.9 |
| ↳ timeouts | 0 | 0.0 |
| ↳ 5xx | 39459 | 327.9 |
| ↳ unexpected 4xx | 0 | 0.0 |
| ↳ other network errors | 0 | 0.0 |
| Of the failures: rejected by FlowShield | 39459 | 327.9 |
| Of the failures: FlowShield upstream errors (502/504) | 0 | 0.0 |

| Latency (ms, client-side) | p50 | p95 | p99 | max |
|---|---:|---:|---:|---:|
| All requests | 251.3 | 354.0 | 369.5 | 411.1 |
| Successful | 339.4 | 361.5 | 376.2 | 411.1 |
| Failed | 250.7 | 251.3 | 251.5 | 260.6 |

Run duration: 120.3 s · peak VUs: 1600

