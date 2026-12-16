## Scenario: degradation

Backend slowdown (latency ×2.5, effective capacity ≈ 0.4×) under steady 0.7× load, then recovery.

Schedule: constant 224 req/s for 150s; slowdown ×2.5 from t=30s for 60s
Config: capacity_rps=320 slo_ms=500 timeout=2s duration_scale=1

| Metric | Count | Rate (/s, whole run) |
|---|---:|---:|
| Offered iterations (completed + dropped) | 33602 | 223.9 |
| Requests sent | 33601 | 223.9 |
| Dropped iterations (generator could not start) | 0 | 0.0 |
| Successful | 17389 | 115.9 |
| **Goodput** (successful ≤ 500 ms) | 15757 | 105.0 |
| Successful but > SLO | 1632 | 10.9 |
| Failed (all) | 16212 | 108.0 |
| ↳ timeouts | 12398 | 82.6 |
| ↳ 5xx | 3814 | 25.4 |
| ↳ unexpected 4xx | 0 | 0.0 |
| ↳ other network errors | 0 | 0.0 |

| Latency (ms, client-side) | p50 | p95 | p99 | max |
|---|---:|---:|---:|---:|
| All requests | 51.7 | 2000.8 | 2001.0 | 2020.5 |
| Successful | 51.2 | 1203.1 | 1835.9 | 1998.9 |
| Failed | 2000.1 | 2000.9 | 2001.1 | 2020.5 |

Run duration: 150.1 s · peak VUs: 561

