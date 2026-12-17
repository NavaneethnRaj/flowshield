## Scenario: burst

Repeated micro-bursts: 4 s at 0.5× then 1 s at 2.5× nominal capacity (average 0.9×).

Schedule: 24 cycles of 160 req/s (4 s) / 800 req/s (1 s), 120 s total
Target: http://gateway:8080
Config: capacity_rps=320 slo_ms=500 timeout=2s duration_scale=1

| Metric | Count | Rate (/s, whole run) |
|---|---:|---:|
| Offered iterations (completed + dropped) | 34517 | 287.3 |
| Requests sent | 34517 | 287.3 |
| Dropped iterations (generator could not start) | 0 | 0.0 |
| Successful | 23217 | 193.3 |
| **Goodput** (successful ≤ 500 ms) | 23217 | 193.3 |
| Successful but > SLO | 0 | 0.0 |
| Failed (all) | 11300 | 94.1 |
| ↳ timeouts | 0 | 0.0 |
| ↳ 5xx | 11300 | 94.1 |
| ↳ unexpected 4xx | 0 | 0.0 |
| ↳ other network errors | 0 | 0.0 |
| Of the failures: rejected by FlowShield | 11300 | 94.1 |
| Of the failures: FlowShield upstream errors (502/504) | 0 | 0.0 |

| Latency (ms, client-side) | p50 | p95 | p99 | max |
|---|---:|---:|---:|---:|
| All requests | 52.1 | 104.9 | 122.2 | 182.6 |
| Successful | 54.6 | 108.2 | 127.0 | 182.6 |
| Failed | 0.4 | 2.5 | 6.7 | 42.8 |

Run duration: 120.1 s · peak VUs: 2000

