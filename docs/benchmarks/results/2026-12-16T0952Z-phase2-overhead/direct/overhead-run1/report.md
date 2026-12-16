## overhead

Overhead: constant 500 req/s on /api/light (2 ms service time), well below capacity.

- Schedule: constant 500 req/s for 60s
- Target: `http://demo-backend:8000`
- SLO 500 ms · client timeout 2s · nominal capacity 320 req/s · duration scale 1 · run 60.0 s

| Measure | Count | Avg rate (/s) |
|---|---:|---:|
| Offered (iterations started + dropped) | 30001 | 499.9 |
| Generated requests | 30001 | 499.9 |
| Dropped iterations | 0 | 0.0 |
| Successful | 30001 | 499.9 |
| **Goodput** (successful ≤ SLO) | 30001 | **499.9** |
| Successful but > SLO | 0 | 0.0 |
| Failed | 0 | 0.0 |
| ↳ timeouts | 0 | 0.0 |
| ↳ 5xx | 0 | 0.0 |
| ↳ unexpected 4xx | 0 | 0.0 |
| ↳ network errors | 0 | 0.0 |
| Failures produced by FlowShield: rejections (429/503/413…) | 0 | 0.0 |
| Failures produced by FlowShield: upstream errors (502/504) | 0 | 0.0 |

Goodput / offered: **100.0 %**

| Client latency (ms) | n | p50 | p95 | p99 | max |
|---|---:|---:|---:|---:|---:|
| All | 30001 | 2.9 | 4.8 | 12.3 | 88.0 |
| Successful | 30001 | 2.9 | 4.8 | 12.3 | 88.0 |
| Failed | 0 | – | – | – | – |

| Container | CPU avg % | CPU max % | Mem max (MiB) | samples |
|---|---:|---:|---:|---:|
| demo-backend | 49.7 | 112.3 | 141 | 30 |
| gateway | 1.3 | 12.2 | 7 | 30 |
| grafana | 1.2 | 12.5 | 93 | 30 |
| k6-bench | 30.5 | 113.7 | 450 | 29 |
| prometheus | 1.1 | 8.2 | 47 | 30 |

CPU % is relative to one core (100 % = one full core).

<details><summary>Timeline (5 s buckets, by completion time)</summary>

| t (s) | completed/s | success/s | goodput/s | timeouts/s | 5xx/s | dropped/s | p95 success (ms) |
|---:|---:|---:|---:|---:|---:|---:|---:|
| 0 | 442 | 442 | 442 | 0 | 0 | 0 | 9 |
| 5 | 500 | 500 | 500 | 0 | 0 | 0 | 4 |
| 10 | 500 | 500 | 500 | 0 | 0 | 0 | 5 |
| 15 | 500 | 500 | 500 | 0 | 0 | 0 | 4 |
| 20 | 500 | 500 | 500 | 0 | 0 | 0 | 6 |
| 25 | 500 | 500 | 500 | 0 | 0 | 0 | 4 |
| 30 | 500 | 500 | 500 | 0 | 0 | 0 | 4 |
| 35 | 500 | 500 | 500 | 0 | 0 | 0 | 4 |
| 40 | 500 | 500 | 500 | 0 | 0 | 0 | 5 |
| 45 | 500 | 500 | 500 | 0 | 0 | 0 | 6 |
| 50 | 500 | 500 | 500 | 0 | 0 | 0 | 6 |
| 55 | 500 | 500 | 500 | 0 | 0 | 0 | 5 |
| 60 | 58 | 58 | 58 | 0 | 0 | 0 | 5 |

</details>
