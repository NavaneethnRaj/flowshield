## Scenario: overhead

Overhead: constant 500 req/s on /api/light (2 ms service time), well below capacity.

Schedule: constant 500 req/s for 60s
Target: http://gateway:8080
Config: capacity_rps=320 slo_ms=500 timeout=2s duration_scale=1

| Metric | Count | Rate (/s, whole run) |
|---|---:|---:|
| Offered iterations (completed + dropped) | 30001 | 499.9 |
| Requests sent | 30001 | 499.9 |
| Dropped iterations (generator could not start) | 0 | 0.0 |
| Successful | 29989 | 499.7 |
| **Goodput** (successful ≤ 500 ms) | 29989 | 499.7 |
| Successful but > SLO | 0 | 0.0 |
| Failed (all) | 12 | 0.2 |
| ↳ timeouts | 0 | 0.0 |
| ↳ 5xx | 12 | 0.2 |
| ↳ unexpected 4xx | 0 | 0.0 |
| ↳ other network errors | 0 | 0.0 |
| Of the failures: rejected by FlowShield | 12 | 0.2 |
| Of the failures: FlowShield upstream errors (502/504) | 0 | 0.0 |

| Latency (ms, client-side) | p50 | p95 | p99 | max |
|---|---:|---:|---:|---:|
| All requests | 3.1 | 5.0 | 8.6 | 55.5 |
| Successful | 3.1 | 5.0 | 8.6 | 55.5 |
| Failed | 1.7 | 3.8 | 3.8 | 3.8 |

Run duration: 60.0 s · peak VUs: 1250

