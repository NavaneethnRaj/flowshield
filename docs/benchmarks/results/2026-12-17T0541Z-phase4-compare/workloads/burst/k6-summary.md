## Scenario: burst

Repeated micro-bursts: 4 s at 0.5× then 1 s at 2.5× nominal capacity (average 0.9×).

Schedule: 24 cycles of 160 req/s (4 s) / 800 req/s (1 s), 120 s total
Target: http://gateway:8080
Config: capacity_rps=320 slo_ms=500 timeout=2s duration_scale=1

| Metric | Count | Rate (/s, whole run) |
|---|---:|---:|
| Offered iterations (completed + dropped) | 34483 | 287.1 |
| Requests sent | 34483 | 287.1 |
| Dropped iterations (generator could not start) | 0 | 0.0 |
| Successful | 23514 | 195.8 |
| **Goodput** (successful ≤ 500 ms) | 23514 | 195.8 |
| Successful but > SLO | 0 | 0.0 |
| Failed (all) | 10969 | 91.3 |
| ↳ timeouts | 0 | 0.0 |
| ↳ 5xx | 10969 | 91.3 |
| ↳ unexpected 4xx | 0 | 0.0 |
| ↳ other network errors | 0 | 0.0 |
| Of the failures: rejected by FlowShield | 10969 | 91.3 |
| Of the failures: FlowShield upstream errors (502/504) | 0 | 0.0 |

| Latency (ms, client-side) | p50 | p95 | p99 | max |
|---|---:|---:|---:|---:|
| All requests | 51.8 | 104.7 | 110.4 | 146.4 |
| Successful | 52.8 | 106.3 | 111.5 | 146.4 |
| Failed | 0.3 | 0.6 | 0.9 | 2.9 |

Run duration: 120.1 s · peak VUs: 2000

