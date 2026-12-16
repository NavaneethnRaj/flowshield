## Scenario: overhead

Overhead: constant 500 req/s on /api/light (2 ms service time), well below capacity.

Schedule: constant 500 req/s for 60s
Target: http://gateway:8080
Config: capacity_rps=320 slo_ms=500 timeout=2s duration_scale=1

| Metric | Count | Rate (/s, whole run) |
|---|---:|---:|
| Offered iterations (completed + dropped) | 30001 | 498.1 |
| Requests sent | 30001 | 498.1 |
| Dropped iterations (generator could not start) | 0 | 0.0 |
| Successful | 18025 | 299.3 |
| **Goodput** (successful ≤ 500 ms) | 17955 | 298.1 |
| Successful but > SLO | 70 | 1.2 |
| Failed (all) | 11976 | 198.8 |
| ↳ timeouts | 0 | 0.0 |
| ↳ 5xx | 0 | 0.0 |
| ↳ unexpected 4xx | 11976 | 198.8 |
| ↳ other network errors | 0 | 0.0 |
| Of the failures: rejected by FlowShield | 11976 | 198.8 |
| Of the failures: FlowShield upstream errors (502/504) | 0 | 0.0 |

| Latency (ms, client-side) | p50 | p95 | p99 | max |
|---|---:|---:|---:|---:|
| All requests | 2.9 | 5.1 | 264.4 | 900.3 |
| Successful | 3.1 | 6.9 | 339.9 | 900.3 |
| Failed | 0.2 | 0.7 | 6.3 | 109.8 |

Run duration: 60.2 s · peak VUs: 1250

