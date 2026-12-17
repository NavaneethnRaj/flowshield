## Scenario: capacity-shift

Capacity shift under constant 1.5× load: 4 workers (0–50 s), full (50–110 s), slowdown ×2.5 (110–170 s), full (170–220 s).

Schedule: constant 480 req/s for 220s; workers×0.25 t=0–50s; latency×2.5 t=110–170s
Target: http://gateway:8080
Config: capacity_rps=320 slo_ms=500 timeout=2s duration_scale=1

| Metric | Count | Rate (/s, whole run) |
|---|---:|---:|
| Offered iterations (completed + dropped) | 105603 | 478.2 |
| Requests sent | 105601 | 478.2 |
| Dropped iterations (generator could not start) | 0 | 0.0 |
| Successful | 31991 | 144.9 |
| **Goodput** (successful ≤ 500 ms) | 44 | 0.2 |
| Successful but > SLO | 31947 | 144.7 |
| Failed (all) | 73610 | 333.4 |
| ↳ timeouts | 14204 | 64.3 |
| ↳ 5xx | 59406 | 269.0 |
| ↳ unexpected 4xx | 0 | 0.0 |
| ↳ other network errors | 0 | 0.0 |
| Of the failures: rejected by FlowShield | 54021 | 244.6 |
| Of the failures: FlowShield upstream errors (502/504) | 0 | 0.0 |

| Latency (ms, client-side) | p50 | p95 | p99 | max |
|---|---:|---:|---:|---:|
| All requests | 0.6 | 2000.5 | 2001.0 | 2021.1 |
| Successful | 809.8 | 831.5 | 1597.1 | 2000.7 |
| Failed | 0.3 | 2000.7 | 2001.0 | 2021.1 |

Run duration: 220.8 s · peak VUs: 1201

