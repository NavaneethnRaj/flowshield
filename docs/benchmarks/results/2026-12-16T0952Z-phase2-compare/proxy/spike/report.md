## spike

Sudden spike from 0.5× to 3× nominal capacity, then back to 0.5×.

- Schedule: 160 req/s 30s → 960 req/s (2 s ramp) for 30s → 160 req/s for 60s
- Target: `http://gateway:8080`
- SLO 500 ms · client timeout 2s · nominal capacity 320 req/s · duration scale 1 · run 124.1 s

| Measure | Count | Avg rate (/s) |
|---|---:|---:|
| Offered (iterations started + dropped) | 45433 | 366.2 |
| Generated requests | 45433 | 366.2 |
| Dropped iterations | 0 | 0.0 |
| Successful | 14183 | 114.3 |
| **Goodput** (successful ≤ SLO) | 13011 | **104.9** |
| Successful but > SLO | 1172 | 9.4 |
| Failed | 31250 | 251.9 |
| ↳ timeouts | 11712 | 94.4 |
| ↳ 5xx | 19538 | 157.5 |
| ↳ unexpected 4xx | 0 | 0.0 |
| ↳ network errors | 0 | 0.0 |
| Failures produced by FlowShield: rejections (429/503/413…) | 0 | 0.0 |
| Failures produced by FlowShield: upstream errors (502/504) | 0 | 0.0 |

Goodput / offered: **28.6 %**

| Client latency (ms) | n | p50 | p95 | p99 | max |
|---|---:|---:|---:|---:|---:|
| All | 45433 | 51.7 | 2000.7 | 2001.0 | 2023.1 |
| Successful | 14183 | 51.6 | 1040.3 | 1808.9 | 1995.9 |
| Failed | 31250 | 66.4 | 2000.8 | 2001.1 | 2023.1 |

| Container | CPU avg % | CPU max % | Mem max (MiB) | samples |
|---|---:|---:|---:|---:|
| demo-backend | 49.9 | 143.1 | 132 | 61 |
| gateway | 30.9 | 114.7 | 184 | 61 |
| grafana | 1.1 | 16.6 | 95 | 61 |
| k6-bench | 41.2 | 263.6 | 909 | 60 |
| prometheus | 1.1 | 13.1 | 45 | 61 |

CPU % is relative to one core (100 % = one full core).

<details><summary>Timeline (5 s buckets, by completion time)</summary>

| t (s) | completed/s | success/s | goodput/s | timeouts/s | 5xx/s | dropped/s | p95 success (ms) |
|---:|---:|---:|---:|---:|---:|---:|---:|
| 0 | 131 | 131 | 131 | 0 | 0 | 0 | 53 |
| 5 | 160 | 160 | 160 | 0 | 0 | 0 | 53 |
| 10 | 160 | 160 | 160 | 0 | 0 | 0 | 53 |
| 15 | 160 | 160 | 160 | 0 | 0 | 0 | 53 |
| 20 | 160 | 160 | 160 | 0 | 0 | 0 | 53 |
| 25 | 160 | 160 | 160 | 0 | 0 | 0 | 53 |
| 30 | 281 | 262 | 126 | 19 | 0 | 0 | 1846 |
| 35 | 1227 | 0 | 0 | 560 | 667 | 0 | – |
| 40 | 920 | 0 | 0 | 290 | 630 | 0 | – |
| 45 | 1008 | 0 | 0 | 272 | 736 | 0 | – |
| 50 | 945 | 0 | 0 | 270 | 676 | 0 | – |
| 55 | 957 | 0 | 0 | 268 | 690 | 0 | – |
| 60 | 800 | 0 | 0 | 290 | 510 | 0 | – |
| 65 | 199 | 0 | 0 | 199 | 0 | 0 | – |
| 70 | 160 | 0 | 0 | 160 | 0 | 0 | – |
| 75 | 222 | 208 | 109 | 15 | 0 | 0 | 1843 |
| 80 | 160 | 160 | 160 | 0 | 0 | 0 | 53 |
| 85 | 160 | 160 | 160 | 0 | 0 | 0 | 54 |
| 90 | 160 | 160 | 160 | 0 | 0 | 0 | 53 |
| 95 | 160 | 160 | 160 | 0 | 0 | 0 | 53 |
| 100 | 160 | 160 | 160 | 0 | 0 | 0 | 54 |
| 105 | 160 | 160 | 160 | 0 | 0 | 0 | 53 |
| 110 | 160 | 160 | 160 | 0 | 0 | 0 | 53 |
| 115 | 160 | 160 | 160 | 0 | 0 | 0 | 53 |
| 120 | 156 | 156 | 156 | 0 | 0 | 0 | 53 |

</details>
