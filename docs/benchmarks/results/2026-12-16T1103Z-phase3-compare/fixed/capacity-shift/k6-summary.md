## Scenario: capacity-shift

Capacity shift under constant 1.5× load: 4 workers (0–50 s), full (50–110 s), slowdown ×2.5 (110–170 s), full (170–220 s).

Schedule: constant 480 req/s for 220s; workers×0.25 t=0–50s; latency×2.5 t=110–170s
Target: http://gateway:8080
Config: capacity_rps=320 slo_ms=500 timeout=2s duration_scale=1

| Metric | Count | Rate (/s, whole run) |
|---|---:|---:|
| Offered iterations (completed + dropped) | 105603 | 479.9 |
| Requests sent | 105601 | 479.9 |
| Dropped iterations (generator could not start) | 0 | 0.0 |
| Successful | 40400 | 183.6 |
| **Goodput** (successful ≤ 500 ms) | 40386 | 183.5 |
| Successful but > SLO | 14 | 0.1 |
| Failed (all) | 65201 | 296.3 |
| ↳ timeouts | 0 | 0.0 |
| ↳ 5xx | 65201 | 296.3 |
| ↳ unexpected 4xx | 0 | 0.0 |
| ↳ other network errors | 0 | 0.0 |
| Of the failures: rejected by FlowShield | 65201 | 296.3 |
| Of the failures: FlowShield upstream errors (502/504) | 0 | 0.0 |

| Latency (ms, client-side) | p50 | p95 | p99 | max |
|---|---:|---:|---:|---:|
| All requests | 2.9 | 131.8 | 257.0 | 836.1 |
| Successful | 52.6 | 210.3 | 287.6 | 836.1 |
| Failed | 0.4 | 17.9 | 81.1 | 670.9 |

Run duration: 220.1 s · peak VUs: 1201

