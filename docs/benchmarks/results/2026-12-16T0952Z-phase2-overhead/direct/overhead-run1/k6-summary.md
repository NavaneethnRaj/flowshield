## Scenario: overhead

Overhead: constant 500 req/s on /api/light (2 ms service time), well below capacity.

Schedule: constant 500 req/s for 60s
Target: http://demo-backend:8000
Config: capacity_rps=320 slo_ms=500 timeout=2s duration_scale=1

| Metric | Count | Rate (/s, whole run) |
|---|---:|---:|
| Offered iterations (completed + dropped) | 30001 | 499.9 |
| Requests sent | 30001 | 499.9 |
| Dropped iterations (generator could not start) | 0 | 0.0 |
| Successful | 30001 | 499.9 |
| **Goodput** (successful ≤ 500 ms) | 30001 | 499.9 |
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
| All requests | 2.9 | 4.8 | 12.3 | 88.0 |
| Successful | 2.9 | 4.8 | 12.3 | 88.0 |
| Failed | NaN | NaN | NaN | NaN |

Run duration: 60.0 s · peak VUs: 1250

