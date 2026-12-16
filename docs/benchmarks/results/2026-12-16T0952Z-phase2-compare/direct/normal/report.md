## normal

Normal traffic at 0.5× nominal capacity on /api/slow.

- Schedule: constant 160 req/s for 60s
- Target: `http://demo-backend:8000`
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
| All | 9601 | 51.1 | 53.4 | 113.3 | 179.3 |
| Successful | 9601 | 51.1 | 53.4 | 113.3 | 179.3 |
| Failed | 0 | – | – | – | – |

| Container | CPU avg % | CPU max % | Mem max (MiB) | samples |
|---|---:|---:|---:|---:|
| demo-backend | 29.8 | 105.6 | 132 | 29 |
| gateway | 1.4 | 11.5 | 7 | 29 |
| grafana | 0.8 | 8.5 | 91 | 29 |
| k6-bench | 14.8 | 85.9 | 158 | 29 |
| prometheus | 0.9 | 6.2 | 44 | 29 |

CPU % is relative to one core (100 % = one full core).

<details><summary>Timeline (5 s buckets, by completion time)</summary>

| t (s) | completed/s | success/s | goodput/s | timeouts/s | 5xx/s | dropped/s | p95 success (ms) |
|---:|---:|---:|---:|---:|---:|---:|---:|
| 0 | 128 | 128 | 128 | 0 | 0 | 0 | 127 |
| 5 | 160 | 160 | 160 | 0 | 0 | 0 | 53 |
| 10 | 160 | 160 | 160 | 0 | 0 | 0 | 56 |
| 15 | 160 | 160 | 160 | 0 | 0 | 0 | 53 |
| 20 | 160 | 160 | 160 | 0 | 0 | 0 | 52 |
| 25 | 160 | 160 | 160 | 0 | 0 | 0 | 52 |
| 30 | 160 | 160 | 160 | 0 | 0 | 0 | 52 |
| 35 | 160 | 160 | 160 | 0 | 0 | 0 | 52 |
| 40 | 160 | 160 | 160 | 0 | 0 | 0 | 52 |
| 45 | 160 | 160 | 160 | 0 | 0 | 0 | 52 |
| 50 | 160 | 160 | 160 | 0 | 0 | 0 | 52 |
| 55 | 160 | 160 | 160 | 0 | 0 | 0 | 52 |
| 60 | 32 | 32 | 32 | 0 | 0 | 0 | 52 |

</details>
