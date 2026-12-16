## overhead

Overhead: constant 500 req/s on /api/light (2 ms service time), well below capacity.

- Schedule: constant 500 req/s for 60s
- Target: `http://gateway:8080`
- SLO 500 ms · client timeout 2s · nominal capacity 320 req/s · duration scale 1 · run 60.0 s

| Measure | Count | Avg rate (/s) |
|---|---:|---:|
| Offered (iterations started + dropped) | 30001 | 499.9 |
| Generated requests | 30001 | 499.9 |
| Dropped iterations | 0 | 0.0 |
| Successful | 29989 | 499.7 |
| **Goodput** (successful ≤ SLO) | 29989 | **499.7** |
| Successful but > SLO | 0 | 0.0 |
| Failed | 12 | 0.2 |
| ↳ timeouts | 0 | 0.0 |
| ↳ 5xx | 12 | 0.2 |
| ↳ unexpected 4xx | 0 | 0.0 |
| ↳ network errors | 0 | 0.0 |
| Failures produced by FlowShield: rejections (429/503/413…) | 12 | 0.2 |
| Failures produced by FlowShield: upstream errors (502/504) | 0 | 0.0 |

Goodput / offered: **100.0 %**

| Client latency (ms) | n | p50 | p95 | p99 | max |
|---|---:|---:|---:|---:|---:|
| All | 30001 | 3.1 | 5.0 | 8.6 | 55.5 |
| Successful | 29989 | 3.1 | 5.0 | 8.6 | 55.5 |
| Failed | 12 | 1.7 | 3.8 | 3.8 | 3.8 |

| Container | CPU avg % | CPU max % | Mem max (MiB) | samples |
|---|---:|---:|---:|---:|
| demo-backend | 51.7 | 126.2 | 138 | 30 |
| gateway | 26.1 | 47.9 | 48 | 30 |
| grafana | 1.6 | 15.2 | 93 | 30 |
| k6-bench | 33.9 | 108.4 | 455 | 29 |
| prometheus | 1.0 | 6.6 | 45 | 30 |

CPU % is relative to one core (100 % = one full core).

<details><summary>Timeline (5 s buckets, by completion time)</summary>

| t (s) | completed/s | success/s | goodput/s | timeouts/s | 5xx/s | dropped/s | p95 success (ms) |
|---:|---:|---:|---:|---:|---:|---:|---:|
| 0 | 432 | 432 | 432 | 0 | 1 | 0 | 7 |
| 5 | 500 | 500 | 500 | 0 | 0 | 0 | 6 |
| 10 | 500 | 500 | 500 | 0 | 0 | 0 | 5 |
| 15 | 500 | 500 | 500 | 0 | 0 | 0 | 5 |
| 20 | 500 | 500 | 500 | 0 | 0 | 0 | 5 |
| 25 | 500 | 500 | 500 | 0 | 0 | 0 | 4 |
| 30 | 500 | 500 | 500 | 0 | 0 | 0 | 5 |
| 35 | 500 | 500 | 500 | 0 | 0 | 0 | 5 |
| 40 | 500 | 500 | 500 | 0 | 0 | 0 | 4 |
| 45 | 500 | 500 | 500 | 0 | 0 | 0 | 5 |
| 50 | 500 | 499 | 499 | 0 | 2 | 0 | 6 |
| 55 | 500 | 500 | 500 | 0 | 0 | 0 | 5 |
| 60 | 68 | 68 | 68 | 0 | 0 | 0 | 4 |

</details>
