## Scenario: degradation

Backend slowdown (latency ×2.5, effective capacity ≈ 0.4×) under steady 0.7× load, then recovery.

Schedule: constant 224 req/s for 150s; slowdown ×2.5 from t=30s for 60s
Target: http://gateway:8080
Config: capacity_rps=320 slo_ms=500 timeout=2s duration_scale=1

| Metric | Count | Rate (/s, whole run) |
|---|---:|---:|
| Offered iterations (completed + dropped) | 33601 | 223.8 |
| Requests sent | 33600 | 223.8 |
| Dropped iterations (generator could not start) | 0 | 0.0 |
| Successful | 25175 | 167.7 |
| **Goodput** (successful ≤ 500 ms) | 25175 | 167.7 |
| Successful but > SLO | 0 | 0.0 |
| Failed (all) | 8425 | 56.1 |
| ↳ timeouts | 0 | 0.0 |
| ↳ 5xx | 8425 | 56.1 |
| ↳ unexpected 4xx | 0 | 0.0 |
| ↳ other network errors | 0 | 0.0 |
| Of the failures: rejected by FlowShield | 8425 | 56.1 |
| Of the failures: FlowShield upstream errors (502/504) | 0 | 0.0 |

| Latency (ms, client-side) | p50 | p95 | p99 | max |
|---|---:|---:|---:|---:|
| All requests | 52.9 | 129.3 | 194.3 | 326.1 |
| Successful | 55.0 | 136.4 | 203.4 | 326.1 |
| Failed | 0.4 | 8.8 | 23.1 | 67.6 |

Run duration: 150.1 s · peak VUs: 561

