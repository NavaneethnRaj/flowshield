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
| Successful | 21908 | 146.0 |
| **Goodput** (successful ≤ 500 ms) | 20002 | 133.3 |
| Successful but > SLO | 1906 | 12.7 |
| Failed (all) | 11693 | 77.9 |
| ↳ timeouts | 6148 | 41.0 |
| ↳ 5xx | 5545 | 37.0 |
| ↳ unexpected 4xx | 0 | 0.0 |
| ↳ other network errors | 0 | 0.0 |
| Of the failures: rejected by FlowShield | 5545 | 37.0 |
| Of the failures: FlowShield upstream errors (502/504) | 0 | 0.0 |

| Latency (ms, client-side) | p50 | p95 | p99 | max |
|---|---:|---:|---:|---:|
| All requests | 51.3 | 2000.5 | 2000.9 | 2016.4 |
| Successful | 51.3 | 1741.0 | 1999.0 | 2014.6 |
| Failed | 1999.9 | 2000.8 | 2001.0 | 2016.4 |

Run duration: 150.1 s · peak VUs: 561

