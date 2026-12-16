## Scenario: normal

Normal traffic at 0.5× nominal capacity on /api/slow.

Schedule: constant 160 req/s for 60s
Target: http://demo-backend:8000
Config: capacity_rps=320 slo_ms=500 timeout=2s duration_scale=1

| Metric | Count | Rate (/s, whole run) |
|---|---:|---:|
| Offered iterations (completed + dropped) | 9601 | 159.9 |
| Requests sent | 9601 | 159.9 |
| Dropped iterations (generator could not start) | 0 | 0.0 |
| Successful | 9601 | 159.9 |
| **Goodput** (successful ≤ 500 ms) | 9601 | 159.9 |
| Successful but > SLO | 0 | 0.0 |
| Failed (all) | 0 | 0.0 |
| ↳ timeouts | 0 | 0.0 |
| ↳ 5xx | 0 | 0.0 |
| ↳ unexpected 4xx | 0 | 0.0 |
| ↳ other network errors | 0 | 0.0 |
| Of the failures: rejected by FlowShield | 0 | 0.0 |
| Of the failures: FlowShield upstream errors (502/504) | 0 | 0.0 |

| Latency (ms, client-side) | p50 | p95 | p99 | max |
|---|---:|---:|---:|---:|
| All requests | 51.1 | 53.4 | 113.3 | 179.3 |
| Successful | 51.1 | 53.4 | 113.3 | 179.3 |
| Failed | NaN | NaN | NaN | NaN |

Run duration: 60.1 s · peak VUs: 400

