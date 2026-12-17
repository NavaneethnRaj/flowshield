## Scenario: capacity-shift

Capacity shift under constant 1.5× load: 4 workers (0–50 s), full (50–110 s), slowdown ×2.5 (110–170 s), full (170–220 s).

Schedule: constant 480 req/s for 220s; workers×0.25 t=0–50s; latency×2.5 t=110–170s
Target: http://demo-backend:8000
Config: capacity_rps=320 slo_ms=500 timeout=2s duration_scale=1

| Metric | Count | Rate (/s, whole run) |
|---|---:|---:|
| Offered iterations (completed + dropped) | 105603 | 475.7 |
| Requests sent | 105601 | 475.7 |
| Dropped iterations (generator could not start) | 0 | 0.0 |
| Successful | 184 | 0.8 |
| **Goodput** (successful ≤ 500 ms) | 44 | 0.2 |
| Successful but > SLO | 140 | 0.6 |
| Failed (all) | 105417 | 474.8 |
| ↳ timeouts | 47012 | 211.8 |
| ↳ 5xx | 58405 | 263.1 |
| ↳ unexpected 4xx | 0 | 0.0 |
| ↳ other network errors | 0 | 0.0 |
| Of the failures: rejected by FlowShield | 0 | 0.0 |
| Of the failures: FlowShield upstream errors (502/504) | 0 | 0.0 |

| Latency (ms, client-side) | p50 | p95 | p99 | max |
|---|---:|---:|---:|---:|
| All requests | 3.3 | 2000.8 | 2001.1 | 2048.3 |
| Successful | 1022.9 | 1888.6 | 1972.1 | 1974.1 |
| Failed | 3.2 | 2000.8 | 2001.1 | 2048.3 |

Run duration: 222.0 s · peak VUs: 1201

