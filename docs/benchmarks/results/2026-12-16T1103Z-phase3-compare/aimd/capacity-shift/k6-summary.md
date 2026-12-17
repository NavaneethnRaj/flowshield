## Scenario: capacity-shift

Capacity shift under constant 1.5× load: 4 workers (0–50 s), full (50–110 s), slowdown ×2.5 (110–170 s), full (170–220 s).

Schedule: constant 480 req/s for 220s; workers×0.25 t=0–50s; latency×2.5 t=110–170s
Target: http://gateway:8080
Config: capacity_rps=320 slo_ms=500 timeout=2s duration_scale=1

| Metric | Count | Rate (/s, whole run) |
|---|---:|---:|
| Offered iterations (completed + dropped) | 105602 | 479.5 |
| Requests sent | 105600 | 479.5 |
| Dropped iterations (generator could not start) | 0 | 0.0 |
| Successful | 46064 | 209.2 |
| **Goodput** (successful ≤ 500 ms) | 45894 | 208.4 |
| Successful but > SLO | 170 | 0.8 |
| Failed (all) | 59536 | 270.3 |
| ↳ timeouts | 0 | 0.0 |
| ↳ 5xx | 59536 | 270.3 |
| ↳ unexpected 4xx | 0 | 0.0 |
| ↳ other network errors | 0 | 0.0 |
| Of the failures: rejected by FlowShield | 59536 | 270.3 |
| Of the failures: FlowShield upstream errors (502/504) | 0 | 0.0 |

| Latency (ms, client-side) | p50 | p95 | p99 | max |
|---|---:|---:|---:|---:|
| All requests | 0.3 | 248.7 | 300.3 | 623.7 |
| Successful | 232.6 | 252.8 | 377.4 | 623.7 |
| Failed | 0.2 | 0.4 | 0.6 | 6.8 |

Run duration: 220.2 s · peak VUs: 1201

