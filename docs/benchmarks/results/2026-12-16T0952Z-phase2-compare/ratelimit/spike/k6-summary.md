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
| Successful | 24570 | 198.0 |
| **Goodput** (successful ≤ 500 ms) | 24570 | 198.0 |
| Successful but > SLO | 0 | 0.0 |
| Failed (all) | 20861 | 168.1 |
| ↳ timeouts | 0 | 0.0 |
| ↳ 5xx | 0 | 0.0 |
| ↳ unexpected 4xx | 20861 | 168.1 |
| ↳ other network errors | 0 | 0.0 |
| Of the failures: rejected by FlowShield | 20861 | 168.1 |
| Of the failures: FlowShield upstream errors (502/504) | 0 | 0.0 |

| Latency (ms, client-side) | p50 | p95 | p99 | max |
|---|---:|---:|---:|---:|
| All requests | 50.6 | 52.9 | 67.8 | 125.7 |
| Successful | 51.4 | 53.8 | 91.9 | 125.7 |
| Failed | 0.2 | 0.5 | 0.8 | 4.3 |

Run duration: 124.1 s · peak VUs: 2400

