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
| Successful | 21341 | 142.2 |
| **Goodput** (successful ≤ 500 ms) | 20016 | 133.4 |
| Successful but > SLO | 1325 | 8.8 |
| Failed (all) | 12260 | 81.7 |
| ↳ timeouts | 6718 | 44.8 |
| ↳ 5xx | 5542 | 36.9 |
| ↳ unexpected 4xx | 0 | 0.0 |
| ↳ other network errors | 0 | 0.0 |
| Of the failures: rejected by FlowShield | 5542 | 36.9 |
| Of the failures: FlowShield upstream errors (502/504) | 0 | 0.0 |

| Latency (ms, client-side) | p50 | p95 | p99 | max |
|---|---:|---:|---:|---:|
| All requests | 51.2 | 2000.6 | 2000.9 | 2017.8 |
| Successful | 51.2 | 729.8 | 1997.4 | 2006.6 |
| Failed | 1999.9 | 2000.9 | 2001.0 | 2017.8 |

Run duration: 150.1 s · peak VUs: 561

