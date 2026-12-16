## Scenario: spike

Sudden spike from 0.5× to 3× nominal capacity, then back to 0.5×.

Schedule: 160 req/s 30s → 960 req/s (2 s ramp) for 30s → 160 req/s for 60s
Target: http://gateway:8080
Config: capacity_rps=320 slo_ms=500 timeout=2s duration_scale=1

| Metric | Count | Rate (/s, whole run) |
|---|---:|---:|
| Offered iterations (completed + dropped) | 45431 | 366.2 |
| Requests sent | 45431 | 366.2 |
| Dropped iterations (generator could not start) | 0 | 0.0 |
| Successful | 23233 | 187.3 |
| **Goodput** (successful ≤ 500 ms) | 23233 | 187.3 |
| Successful but > SLO | 0 | 0.0 |
| Failed (all) | 22198 | 178.9 |
| ↳ timeouts | 0 | 0.0 |
| ↳ 5xx | 22198 | 178.9 |
| ↳ unexpected 4xx | 0 | 0.0 |
| ↳ other network errors | 0 | 0.0 |
| Of the failures: rejected by FlowShield | 22198 | 178.9 |
| Of the failures: FlowShield upstream errors (502/504) | 0 | 0.0 |

| Latency (ms, client-side) | p50 | p95 | p99 | max |
|---|---:|---:|---:|---:|
| All requests | 50.5 | 66.5 | 153.9 | 444.9 |
| Successful | 52.1 | 87.4 | 197.5 | 444.9 |
| Failed | 0.3 | 18.3 | 46.3 | 117.4 |

Run duration: 124.1 s · peak VUs: 2400

