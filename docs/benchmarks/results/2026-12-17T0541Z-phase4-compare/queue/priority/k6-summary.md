## Scenario: priority

Two classes (50% interactive, 50% batch, X-Workload header) at 2× nominal capacity on /api/slow.

Schedule: 640 req/s for 120s
Target: http://gateway:8080
Config: capacity_rps=320 slo_ms=500 timeout=2s duration_scale=1

| Metric | Count | Rate (/s, whole run) |
|---|---:|---:|
| Offered iterations (completed + dropped) | 76801 | 637.7 |
| Requests sent | 76801 | 637.7 |
| Dropped iterations (generator could not start) | 0 | 0.0 |
| Successful | 34912 | 289.9 |
| **Goodput** (successful ≤ 500 ms) | 34835 | 289.2 |
| Successful but > SLO | 77 | 0.6 |
| Failed (all) | 41889 | 347.8 |
| ↳ timeouts | 0 | 0.0 |
| ↳ 5xx | 41889 | 347.8 |
| ↳ unexpected 4xx | 0 | 0.0 |
| ↳ other network errors | 0 | 0.0 |
| Of the failures: rejected by FlowShield | 41889 | 347.8 |
| Of the failures: FlowShield upstream errors (502/504) | 0 | 0.0 |

| Latency (ms, client-side) | p50 | p95 | p99 | max |
|---|---:|---:|---:|---:|
| All requests | 258.4 | 434.4 | 448.1 | 818.3 |
| Successful | 408.8 | 439.7 | 466.2 | 818.3 |
| Failed | 251.0 | 267.3 | 326.9 | 632.3 |

Run duration: 120.4 s · peak VUs: 1600

