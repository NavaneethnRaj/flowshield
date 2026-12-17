## Scenario: capacity-shift

Capacity shift under constant 1.5× load: 4 workers (0–50 s), full (50–110 s), slowdown ×2.5 (110–170 s), full (170–220 s).

Schedule: constant 480 req/s for 220s; workers×0.25 t=0–50s; latency×2.5 t=110–170s
Target: http://gateway:8080
Config: capacity_rps=320 slo_ms=500 timeout=2s duration_scale=1

| Metric | Count | Rate (/s, whole run) |
|---|---:|---:|
| Offered iterations (completed + dropped) | 105602 | 478.3 |
| Requests sent | 105600 | 478.2 |
| Dropped iterations (generator could not start) | 0 | 0.0 |
| Successful | 32087 | 145.3 |
| **Goodput** (successful ≤ 500 ms) | 44 | 0.2 |
| Successful but > SLO | 32043 | 145.1 |
| Failed (all) | 73513 | 332.9 |
| ↳ timeouts | 14208 | 64.3 |
| ↳ 5xx | 59305 | 268.6 |
| ↳ unexpected 4xx | 0 | 0.0 |
| ↳ other network errors | 0 | 0.0 |
| Of the failures: rejected by FlowShield | 54156 | 245.3 |
| Of the failures: FlowShield upstream errors (502/504) | 0 | 0.0 |

| Latency (ms, client-side) | p50 | p95 | p99 | max |
|---|---:|---:|---:|---:|
| All requests | 0.4 | 2000.6 | 2001.0 | 2018.9 |
| Successful | 808.2 | 824.5 | 1646.9 | 2015.3 |
| Failed | 0.2 | 2000.7 | 2001.0 | 2018.9 |

Run duration: 220.8 s · peak VUs: 1201

