## normal

Normal traffic at 0.5× nominal capacity on /api/slow.

- Schedule: constant 160 req/s for 60s
- Target: `http://gateway:8080`
- SLO 500 ms · client timeout 2s · nominal capacity 320 req/s · duration scale 1 · run 60.1 s

| Measure | Count | Avg rate (/s) |
|---|---:|---:|
| Offered (iterations started + dropped) | 9601 | 159.9 |
| Generated requests | 9601 | 159.9 |
| Dropped iterations | 0 | 0.0 |
| Successful | 9601 | 159.9 |
| **Goodput** (successful ≤ SLO) | 9601 | **159.9** |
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
| All | 9601 | 51.4 | 52.9 | 53.8 | 75.8 |
| Successful | 9601 | 51.4 | 52.9 | 53.8 | 75.8 |
| Failed | 0 | – | – | – | – |

| Container | CPU avg % | CPU max % | Mem max (MiB) | samples |
|---|---:|---:|---:|---:|
| demo-backend | 26.9 | 86.0 | 135 | 29 |
| gateway | 9.8 | 18.4 | 46 | 29 |
| grafana | 0.9 | 6.0 | 91 | 29 |
| k6-bench | 12.1 | 26.2 | 160 | 29 |
| prometheus | 0.8 | 5.3 | 45 | 29 |

CPU % is relative to one core (100 % = one full core).

<details><summary>Timeline (5 s buckets, by completion time)</summary>

| t (s) | completed/s | success/s | goodput/s | timeouts/s | 5xx/s | dropped/s | p95 success (ms) |
|---:|---:|---:|---:|---:|---:|---:|---:|
| 0 | 133 | 133 | 133 | 0 | 0 | 0 | 53 |
| 5 | 160 | 160 | 160 | 0 | 0 | 0 | 53 |
| 10 | 160 | 160 | 160 | 0 | 0 | 0 | 53 |
| 15 | 160 | 160 | 160 | 0 | 0 | 0 | 53 |
| 20 | 160 | 160 | 160 | 0 | 0 | 0 | 53 |
| 25 | 160 | 160 | 160 | 0 | 0 | 0 | 53 |
| 30 | 160 | 160 | 160 | 0 | 0 | 0 | 53 |
| 35 | 160 | 160 | 160 | 0 | 0 | 0 | 53 |
| 40 | 160 | 160 | 160 | 0 | 0 | 0 | 53 |
| 45 | 160 | 160 | 160 | 0 | 0 | 0 | 53 |
| 50 | 160 | 160 | 160 | 0 | 0 | 0 | 53 |
| 55 | 160 | 160 | 160 | 0 | 0 | 0 | 53 |
| 60 | 28 | 28 | 28 | 0 | 0 | 0 | 53 |

</details>
