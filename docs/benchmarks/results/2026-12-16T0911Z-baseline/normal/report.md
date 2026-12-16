## normal

Normal traffic at 0.5× nominal capacity on /api/slow.

- Schedule: constant 160 req/s for 60s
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

Goodput / offered: **100.0 %**

| Client latency (ms) | n | p50 | p95 | p99 | max |
|---|---:|---:|---:|---:|---:|
| All | 9601 | 50.8 | 52.1 | 52.7 | 64.6 |
| Successful | 9601 | 50.8 | 52.1 | 52.7 | 64.6 |
| Failed | 0 | – | – | – | – |

| Container | CPU avg % | CPU max % | Mem max (MiB) | samples |
|---|---:|---:|---:|---:|
| demo-backend | 20.5 | 53.6 | 62 | 29 |
| grafana | 0.9 | 4.2 | 97 | 29 |
| k6-bench | 9.8 | 23.2 | 155 | 29 |
| prometheus | 0.9 | 5.0 | 40 | 29 |

CPU % is relative to one core (100 % = one full core).

<details><summary>Timeline (5 s buckets, by completion time)</summary>

| t (s) | completed/s | success/s | goodput/s | timeouts/s | 5xx/s | dropped/s | p95 success (ms) |
|---:|---:|---:|---:|---:|---:|---:|---:|
| 0 | 158 | 158 | 158 | 0 | 0 | 0 | 52 |
| 5 | 160 | 160 | 160 | 0 | 0 | 0 | 52 |
| 10 | 160 | 160 | 160 | 0 | 0 | 0 | 52 |
| 15 | 160 | 160 | 160 | 0 | 0 | 0 | 52 |
| 20 | 160 | 160 | 160 | 0 | 0 | 0 | 52 |
| 25 | 160 | 160 | 160 | 0 | 0 | 0 | 52 |
| 30 | 160 | 160 | 160 | 0 | 0 | 0 | 52 |
| 35 | 160 | 160 | 160 | 0 | 0 | 0 | 52 |
| 40 | 160 | 160 | 160 | 0 | 0 | 0 | 52 |
| 45 | 160 | 160 | 160 | 0 | 0 | 0 | 52 |
| 50 | 160 | 160 | 160 | 0 | 0 | 0 | 52 |
| 55 | 160 | 160 | 160 | 0 | 0 | 0 | 52 |
| 60 | 3 | 3 | 3 | 0 | 0 | 0 | 52 |

</details>
