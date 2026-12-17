## Scenario: degradation

Backend slowdown (latency ×2.5, effective capacity ≈ 0.4×) under steady 0.7× load, then recovery.

Schedule: constant 224 req/s for 150s; slowdown ×2.5 from t=30s for 60s
Target: http://gateway:8080
Config: capacity_rps=320 slo_ms=500 timeout=2s duration_scale=1

| Metric | Count | Rate (/s, whole run) |
|---|---:|---:|
| Offered iterations (completed + dropped) | 33602 | 223.9 |
| Requests sent | 33601 | 223.9 |
| Dropped iterations (generator could not start) | 0 | 0.0 |
| Successful | 27778 | 185.1 |
| **Goodput** (successful ≤ 500 ms) | 27778 | 185.1 |
| Successful but > SLO | 0 | 0.0 |
| Failed (all) | 5823 | 38.8 |
| ↳ timeouts | 0 | 0.0 |
| ↳ 5xx | 5823 | 38.8 |
| ↳ unexpected 4xx | 0 | 0.0 |
| ↳ other network errors | 0 | 0.0 |
| Of the failures: rejected by FlowShield | 5823 | 38.8 |
| Of the failures: FlowShield upstream errors (502/504) | 0 | 0.0 |

| Latency (ms, client-side) | p50 | p95 | p99 | max |
|---|---:|---:|---:|---:|
| All requests | 51.1 | 238.1 | 246.7 | 312.4 |
| Successful | 51.4 | 239.5 | 247.4 | 312.4 |
| Failed | 0.3 | 0.4 | 0.5 | 3.4 |

Run duration: 150.1 s · peak VUs: 561

