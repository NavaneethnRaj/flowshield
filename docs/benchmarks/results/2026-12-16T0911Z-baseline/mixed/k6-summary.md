## Scenario: mixed

Mixed workload (40% light, 20% slow, 10% cpu, 10% db, 8% external, 5% contention, 5% booking writes, 2% booking reads).

Schedule: 96 req/s for 20s, ramp to 640 req/s over 120s, hold 20s
Config: capacity_rps=320 slo_ms=500 timeout=2s duration_scale=1

| Metric | Count | Rate (/s, whole run) |
|---|---:|---:|
| Offered iterations (completed + dropped) | 58854 | 367.4 |
| Requests sent | 58854 | 367.4 |
| Dropped iterations (generator could not start) | 0 | 0.0 |
| Successful | 58854 | 367.4 |
| **Goodput** (successful ≤ 500 ms) | 58854 | 367.4 |
| Successful but > SLO | 0 | 0.0 |
| Failed (all) | 0 | 0.0 |
| ↳ timeouts | 0 | 0.0 |
| ↳ 5xx | 0 | 0.0 |
| ↳ unexpected 4xx | 0 | 0.0 |
| ↳ other network errors | 0 | 0.0 |

| Latency (ms, client-side) | p50 | p95 | p99 | max |
|---|---:|---:|---:|---:|
| All requests | 30.5 | 117.3 | 180.8 | 302.8 |
| Successful | 30.5 | 117.3 | 180.8 | 302.8 |
| Failed | NaN | NaN | NaN | NaN |

Run duration: 160.2 s · peak VUs: 1600

