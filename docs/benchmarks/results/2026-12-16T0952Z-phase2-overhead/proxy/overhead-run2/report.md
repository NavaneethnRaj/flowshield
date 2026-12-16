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
| All | 30001 | 3.1 | 5.3 | 11.4 | 30.8 |
| Successful | 30001 | 3.1 | 5.3 | 11.4 | 30.8 |
| Failed | 0 | – | – | – | – |

| Container | CPU avg % | CPU max % | Mem max (MiB) | samples |
|---|---:|---:|---:|---:|
| demo-backend | 56.3 | 142.6 | 139 | 30 |
| gateway | 27.6 | 40.5 | 48 | 30 |
| grafana | 1.3 | 9.8 | 94 | 30 |
| k6-bench | 38.8 | 142.1 | 456 | 29 |
| prometheus | 1.3 | 15.7 | 47 | 30 |

CPU % is relative to one core (100 % = one full core).

<details><summary>Timeline (5 s buckets, by completion time)</summary>

| t (s) | completed/s | success/s | goodput/s | timeouts/s | 5xx/s | dropped/s | p95 success (ms) |
|---:|---:|---:|---:|---:|---:|---:|---:|
| 0 | 406 | 406 | 406 | 0 | 0 | 0 | 6 |
| 5 | 500 | 500 | 500 | 0 | 0 | 0 | 13 |
| 10 | 500 | 500 | 500 | 0 | 0 | 0 | 5 |
| 15 | 499 | 499 | 499 | 0 | 0 | 0 | 5 |
| 20 | 500 | 500 | 500 | 0 | 0 | 0 | 5 |
| 25 | 500 | 500 | 500 | 0 | 0 | 0 | 5 |
| 30 | 500 | 500 | 500 | 0 | 0 | 0 | 5 |
| 35 | 500 | 500 | 500 | 0 | 0 | 0 | 4 |
| 40 | 500 | 500 | 500 | 0 | 0 | 0 | 6 |
| 45 | 500 | 500 | 500 | 0 | 0 | 0 | 6 |
| 50 | 500 | 500 | 500 | 0 | 0 | 0 | 5 |
| 55 | 500 | 500 | 500 | 0 | 0 | 0 | 5 |
| 60 | 94 | 94 | 94 | 0 | 0 | 0 | 6 |

</details>
