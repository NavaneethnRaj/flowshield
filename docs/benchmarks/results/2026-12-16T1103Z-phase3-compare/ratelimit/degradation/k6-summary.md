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
| Successful | 17402 | 116.0 |
| **Goodput** (successful ≤ 500 ms) | 15775 | 105.1 |
| Successful but > SLO | 1627 | 10.8 |
| Failed (all) | 16199 | 108.0 |
| ↳ timeouts | 12403 | 82.7 |
| ↳ 5xx | 3796 | 25.3 |
| ↳ unexpected 4xx | 0 | 0.0 |
| ↳ other network errors | 0 | 0.0 |
| Of the failures: rejected by FlowShield | 0 | 0.0 |
| Of the failures: FlowShield upstream errors (502/504) | 0 | 0.0 |

| Latency (ms, client-side) | p50 | p95 | p99 | max |
|---|---:|---:|---:|---:|
| All requests | 51.8 | 2000.7 | 2000.9 | 2019.7 |
| Successful | 51.3 | 1201.3 | 1838.6 | 1999.7 |
| Failed | 2000.1 | 2000.9 | 2001.0 | 2019.7 |

Run duration: 150.1 s · peak VUs: 561

