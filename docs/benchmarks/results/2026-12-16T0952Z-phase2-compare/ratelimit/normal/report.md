## normal

Normal traffic at 0.5× nominal capacity on /api/slow.

- Schedule: constant 160 req/s for 60s
- Target: `http://gateway:8080`
- SLO 500 ms · client timeout 2s · nominal capacity 320 req/s · duration scale 1 · run 60.1 s

| Measure | Count | Avg rate (/s) |
|---|---:|---:|
| Offered (iterations started + dropped) | 9600 | 159.9 |
| Generated requests | 9600 | 159.9 |
| Dropped iterations | 0 | 0.0 |
| Successful | 9600 | 159.9 |
| **Goodput** (successful ≤ SLO) | 9600 | **159.9** |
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
| All | 9600 | 52.0 | 158.9 | 385.5 | 489.8 |
| Successful | 9600 | 52.0 | 158.9 | 385.5 | 489.8 |
| Failed | 0 | – | – | – | – |

| Container | CPU avg % | CPU max % | Mem max (MiB) | samples |
|---|---:|---:|---:|---:|
| demo-backend | 41.3 | 163.4 | 139 | 29 |
| gateway | 20.4 | 79.7 | 52 | 29 |
| grafana | 1.6 | 14.1 | 97 | 29 |
| k6-bench | 20.9 | 58.6 | 159 | 28 |
| prometheus | 1.9 | 9.9 | 52 | 29 |

CPU % is relative to one core (100 % = one full core).

<details><summary>Timeline (5 s buckets, by completion time)</summary>

| t (s) | completed/s | success/s | goodput/s | timeouts/s | 5xx/s | dropped/s | p95 success (ms) |
|---:|---:|---:|---:|---:|---:|---:|---:|
| 0 | 135 | 135 | 135 | 0 | 0 | 0 | 340 |
| 5 | 160 | 160 | 160 | 0 | 0 | 0 | 177 |
| 10 | 160 | 160 | 160 | 0 | 0 | 0 | 55 |
| 15 | 160 | 160 | 160 | 0 | 0 | 0 | 57 |
| 20 | 160 | 160 | 160 | 0 | 0 | 0 | 378 |
| 25 | 160 | 160 | 160 | 0 | 0 | 0 | 85 |
| 30 | 158 | 158 | 158 | 0 | 0 | 0 | 382 |
| 35 | 162 | 162 | 162 | 0 | 0 | 0 | 61 |
| 40 | 160 | 160 | 160 | 0 | 0 | 0 | 55 |
| 45 | 160 | 160 | 160 | 0 | 0 | 0 | 54 |
| 50 | 160 | 160 | 160 | 0 | 0 | 0 | 53 |
| 55 | 160 | 160 | 160 | 0 | 0 | 0 | 54 |
| 60 | 25 | 25 | 25 | 0 | 0 | 0 | 53 |

</details>
