## spike

Sudden spike from 0.5× to 3× nominal capacity, then back to 0.5×.

- Schedule: 160 req/s 30s → 960 req/s (2 s ramp) for 30s → 160 req/s for 60s
- Target: `http://demo-backend:8000`
- SLO 500 ms · client timeout 2s · nominal capacity 320 req/s · duration scale 1 · run 124.1 s

| Measure | Count | Avg rate (/s) |
|---|---:|---:|
| Offered (iterations started + dropped) | 45433 | 366.2 |
| Generated requests | 45433 | 366.2 |
| Dropped iterations | 0 | 0.0 |
| Successful | 14209 | 114.5 |
| **Goodput** (successful ≤ SLO) | 13017 | **104.9** |
| Successful but > SLO | 1192 | 9.6 |
| Failed | 31224 | 251.7 |
| ↳ timeouts | 11820 | 95.3 |
| ↳ 5xx | 19404 | 156.4 |
| ↳ unexpected 4xx | 0 | 0.0 |
| ↳ network errors | 0 | 0.0 |
| Failures produced by FlowShield: rejections (429/503/413…) | 0 | 0.0 |
| Failures produced by FlowShield: upstream errors (502/504) | 0 | 0.0 |

Goodput / offered: **28.7 %**

| Client latency (ms) | n | p50 | p95 | p99 | max |
|---|---:|---:|---:|---:|---:|
| All | 45433 | 51.1 | 2000.7 | 2001.1 | 2023.7 |
| Successful | 14209 | 51.1 | 1050.1 | 1821.8 | 1999.5 |
| Failed | 31224 | 51.9 | 2000.8 | 2001.1 | 2023.7 |

| Container | CPU avg % | CPU max % | Mem max (MiB) | samples |
|---|---:|---:|---:|---:|
| demo-backend | 46.5 | 166.9 | 137 | 61 |
| gateway | 1.2 | 11.2 | 11 | 61 |
| grafana | 1.1 | 7.9 | 91 | 61 |
| k6-bench | 40.4 | 276.1 | 899 | 60 |
| prometheus | 0.9 | 7.2 | 44 | 61 |

CPU % is relative to one core (100 % = one full core).

<details><summary>Timeline (5 s buckets, by completion time)</summary>

| t (s) | completed/s | success/s | goodput/s | timeouts/s | 5xx/s | dropped/s | p95 success (ms) |
|---:|---:|---:|---:|---:|---:|---:|---:|
| 0 | 131 | 131 | 131 | 0 | 0 | 0 | 52 |
| 5 | 160 | 160 | 160 | 0 | 0 | 0 | 52 |
| 10 | 160 | 160 | 160 | 0 | 0 | 0 | 52 |
| 15 | 160 | 160 | 160 | 0 | 0 | 0 | 52 |
| 20 | 160 | 160 | 160 | 0 | 0 | 0 | 52 |
| 25 | 160 | 160 | 160 | 0 | 0 | 0 | 52 |
| 30 | 284 | 271 | 130 | 13 | 0 | 0 | 1857 |
| 35 | 1227 | 0 | 0 | 574 | 653 | 0 | – |
| 40 | 953 | 0 | 0 | 287 | 666 | 0 | – |
| 45 | 959 | 0 | 0 | 288 | 671 | 0 | – |
| 50 | 976 | 0 | 0 | 305 | 671 | 0 | – |
| 55 | 957 | 0 | 0 | 252 | 705 | 0 | – |
| 60 | 785 | 0 | 0 | 270 | 516 | 0 | – |
| 65 | 198 | 0 | 0 | 198 | 0 | 0 | – |
| 70 | 160 | 0 | 0 | 160 | 0 | 0 | – |
| 75 | 222 | 205 | 107 | 18 | 0 | 0 | 1835 |
| 80 | 160 | 160 | 160 | 0 | 0 | 0 | 53 |
| 85 | 160 | 160 | 160 | 0 | 0 | 0 | 52 |
| 90 | 160 | 160 | 160 | 0 | 0 | 0 | 53 |
| 95 | 160 | 160 | 160 | 0 | 0 | 0 | 52 |
| 100 | 160 | 160 | 160 | 0 | 0 | 0 | 52 |
| 105 | 160 | 160 | 160 | 0 | 0 | 0 | 53 |
| 110 | 160 | 160 | 160 | 0 | 0 | 0 | 52 |
| 115 | 160 | 160 | 160 | 0 | 0 | 0 | 53 |
| 120 | 155 | 155 | 155 | 0 | 0 | 0 | 52 |

</details>
