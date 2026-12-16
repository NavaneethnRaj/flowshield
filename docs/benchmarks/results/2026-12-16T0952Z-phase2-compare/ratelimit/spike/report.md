## spike

Sudden spike from 0.5× to 3× nominal capacity, then back to 0.5×.

- Schedule: 160 req/s 30s → 960 req/s (2 s ramp) for 30s → 160 req/s for 60s
- Target: `http://gateway:8080`
- SLO 500 ms · client timeout 2s · nominal capacity 320 req/s · duration scale 1 · run 124.1 s

| Measure | Count | Avg rate (/s) |
|---|---:|---:|
| Offered (iterations started + dropped) | 45431 | 366.2 |
| Generated requests | 45431 | 366.2 |
| Dropped iterations | 0 | 0.0 |
| Successful | 24570 | 198.0 |
| **Goodput** (successful ≤ SLO) | 24570 | **198.0** |
| Successful but > SLO | 0 | 0.0 |
| Failed | 20861 | 168.1 |
| ↳ timeouts | 0 | 0.0 |
| ↳ 5xx | 0 | 0.0 |
| ↳ unexpected 4xx | 20861 | 168.1 |
| ↳ network errors | 0 | 0.0 |
| Failures produced by FlowShield: rejections (429/503/413…) | 20861 | 168.1 |
| Failures produced by FlowShield: upstream errors (502/504) | 0 | 0.0 |

Goodput / offered: **54.1 %**

| Client latency (ms) | n | p50 | p95 | p99 | max |
|---|---:|---:|---:|---:|---:|
| All | 45431 | 50.6 | 52.9 | 67.9 | 125.7 |
| Successful | 24570 | 51.4 | 53.8 | 92.0 | 125.7 |
| Failed | 20861 | 0.2 | 0.5 | 0.8 | 4.3 |

| Container | CPU avg % | CPU max % | Mem max (MiB) | samples |
|---|---:|---:|---:|---:|
| demo-backend | 32.5 | 124.4 | 140 | 61 |
| gateway | 15.9 | 44.8 | 91 | 61 |
| grafana | 1.1 | 11.1 | 93 | 61 |
| k6-bench | 29.1 | 303.1 | 896 | 60 |
| prometheus | 1.1 | 8.6 | 49 | 61 |

CPU % is relative to one core (100 % = one full core).

<details><summary>Timeline (5 s buckets, by completion time)</summary>

| t (s) | completed/s | success/s | goodput/s | timeouts/s | 5xx/s | dropped/s | p95 success (ms) |
|---:|---:|---:|---:|---:|---:|---:|---:|
| 0 | 153 | 153 | 153 | 0 | 0 | 0 | 56 |
| 5 | 160 | 160 | 160 | 0 | 0 | 0 | 53 |
| 10 | 160 | 160 | 160 | 0 | 0 | 0 | 53 |
| 15 | 160 | 160 | 160 | 0 | 0 | 0 | 54 |
| 20 | 160 | 160 | 160 | 0 | 0 | 0 | 53 |
| 25 | 160 | 160 | 160 | 0 | 0 | 0 | 53 |
| 30 | 773 | 295 | 295 | 0 | 0 | 0 | 115 |
| 35 | 960 | 300 | 300 | 0 | 0 | 0 | 53 |
| 40 | 960 | 300 | 300 | 0 | 0 | 0 | 55 |
| 45 | 960 | 300 | 300 | 0 | 0 | 0 | 55 |
| 50 | 960 | 300 | 300 | 0 | 0 | 0 | 53 |
| 55 | 960 | 300 | 300 | 0 | 0 | 0 | 56 |
| 60 | 667 | 273 | 273 | 0 | 0 | 0 | 53 |
| 65 | 160 | 160 | 160 | 0 | 0 | 0 | 53 |
| 70 | 160 | 160 | 160 | 0 | 0 | 0 | 53 |
| 75 | 160 | 160 | 160 | 0 | 0 | 0 | 53 |
| 80 | 160 | 160 | 160 | 0 | 0 | 0 | 53 |
| 85 | 160 | 160 | 160 | 0 | 0 | 0 | 53 |
| 90 | 160 | 160 | 160 | 0 | 0 | 0 | 53 |
| 95 | 160 | 160 | 160 | 0 | 0 | 0 | 53 |
| 100 | 160 | 160 | 160 | 0 | 0 | 0 | 54 |
| 105 | 160 | 160 | 160 | 0 | 0 | 0 | 53 |
| 110 | 160 | 160 | 160 | 0 | 0 | 0 | 53 |
| 115 | 160 | 160 | 160 | 0 | 0 | 0 | 53 |
| 120 | 133 | 133 | 133 | 0 | 0 | 0 | 53 |

</details>
