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
| Successful | 27799 | 185.3 |
| **Goodput** (successful ≤ 500 ms) | 27613 | 184.0 |
| Successful but > SLO | 186 | 1.2 |
| Failed (all) | 5802 | 38.7 |
| ↳ timeouts | 0 | 0.0 |
| ↳ 5xx | 5802 | 38.7 |
| ↳ unexpected 4xx | 0 | 0.0 |
| ↳ other network errors | 0 | 0.0 |
| Of the failures: rejected by FlowShield | 5802 | 38.7 |
| Of the failures: FlowShield upstream errors (502/504) | 0 | 0.0 |

| Latency (ms, client-side) | p50 | p95 | p99 | max |
|---|---:|---:|---:|---:|
| All requests | 51.3 | 250.3 | 463.3 | 616.5 |
| Successful | 51.5 | 256.2 | 490.0 | 616.5 |
| Failed | 0.3 | 0.6 | 0.9 | 3.8 |

Run duration: 150.1 s · peak VUs: 561

