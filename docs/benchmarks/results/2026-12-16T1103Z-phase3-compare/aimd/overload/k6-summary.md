## Scenario: overload

Sustained overload at 2× nominal capacity on /api/slow.

Schedule: constant 640 req/s for 90s
Target: http://gateway:8080
Config: capacity_rps=320 slo_ms=500 timeout=2s duration_scale=1

| Metric | Count | Rate (/s, whole run) |
|---|---:|---:|
| Offered iterations (completed + dropped) | 57601 | 638.4 |
| Requests sent | 57601 | 638.4 |
| Dropped iterations (generator could not start) | 0 | 0.0 |
| Successful | 27447 | 304.2 |
| **Goodput** (successful ≤ 500 ms) | 27447 | 304.2 |
| Successful but > SLO | 0 | 0.0 |
| Failed (all) | 30154 | 334.2 |
| ↳ timeouts | 0 | 0.0 |
| ↳ 5xx | 30154 | 334.2 |
| ↳ unexpected 4xx | 0 | 0.0 |
| ↳ other network errors | 0 | 0.0 |
| Of the failures: rejected by FlowShield | 30154 | 334.2 |
| Of the failures: FlowShield upstream errors (502/504) | 0 | 0.0 |

| Latency (ms, client-side) | p50 | p95 | p99 | max |
|---|---:|---:|---:|---:|
| All requests | 1.8 | 245.4 | 276.1 | 462.4 |
| Successful | 210.6 | 251.1 | 309.2 | 462.4 |
| Failed | 0.3 | 1.6 | 6.6 | 65.3 |

Run duration: 90.2 s · peak VUs: 1600

