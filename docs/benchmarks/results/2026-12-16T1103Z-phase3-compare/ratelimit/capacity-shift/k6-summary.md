## Scenario: capacity-shift

Capacity shift under constant 1.5× load: 4 workers (0–50 s), full (50–110 s), slowdown ×2.5 (110–170 s), full (170–220 s).

Schedule: constant 480 req/s for 220s; workers×0.25 t=0–50s; latency×2.5 t=110–170s
Target: http://gateway:8080
Config: capacity_rps=320 slo_ms=500 timeout=2s duration_scale=1

| Metric | Count | Rate (/s, whole run) |
|---|---:|---:|
| Offered iterations (completed + dropped) | 105602 | 475.7 |
| Requests sent | 105600 | 475.7 |
| Dropped iterations (generator could not start) | 0 | 0.0 |
| Successful | 200 | 0.9 |
| **Goodput** (successful ≤ 500 ms) | 44 | 0.2 |
| Successful but > SLO | 156 | 0.7 |
| Failed (all) | 105400 | 474.8 |
| ↳ timeouts | 48198 | 217.1 |
| ↳ 5xx | 15192 | 68.4 |
| ↳ unexpected 4xx | 42010 | 189.2 |
| ↳ other network errors | 0 | 0.0 |
| Of the failures: rejected by FlowShield | 42010 | 189.2 |
| Of the failures: FlowShield upstream errors (502/504) | 0 | 0.0 |

| Latency (ms, client-side) | p50 | p95 | p99 | max |
|---|---:|---:|---:|---:|
| All requests | 701.9 | 2006.8 | 2057.2 | 4036.7 |
| Successful | 1068.2 | 1899.1 | 1975.0 | 1977.8 |
| Failed | 692.8 | 2006.8 | 2057.2 | 4036.7 |

Run duration: 222.0 s · peak VUs: 1201

