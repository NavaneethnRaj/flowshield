## Scenario: capacity-shift

Capacity shift under constant 1.5× load: 4 workers (0–50 s), full (50–110 s), slowdown ×2.5 (110–170 s), full (170–220 s).

Schedule: constant 480 req/s for 220s; workers×0.25 t=0–50s; latency×2.5 t=110–170s
Target: http://gateway:8080
Config: capacity_rps=320 slo_ms=500 timeout=2s duration_scale=1

| Metric | Count | Rate (/s, whole run) |
|---|---:|---:|
| Offered iterations (completed + dropped) | 105603 | 479.6 |
| Requests sent | 105601 | 479.6 |
| Dropped iterations (generator could not start) | 0 | 0.0 |
| Successful | 46021 | 209.0 |
| **Goodput** (successful ≤ 500 ms) | 45555 | 206.9 |
| Successful but > SLO | 466 | 2.1 |
| Failed (all) | 59580 | 270.6 |
| ↳ timeouts | 0 | 0.0 |
| ↳ 5xx | 59580 | 270.6 |
| ↳ unexpected 4xx | 0 | 0.0 |
| ↳ other network errors | 0 | 0.0 |
| Of the failures: rejected by FlowShield | 59580 | 270.6 |
| Of the failures: FlowShield upstream errors (502/504) | 0 | 0.0 |

| Latency (ms, client-side) | p50 | p95 | p99 | max |
|---|---:|---:|---:|---:|
| All requests | 0.3 | 237.9 | 251.4 | 914.9 |
| Successful | 156.7 | 245.7 | 500.8 | 914.9 |
| Failed | 0.2 | 0.3 | 0.4 | 4.7 |

Run duration: 220.2 s · peak VUs: 1201

