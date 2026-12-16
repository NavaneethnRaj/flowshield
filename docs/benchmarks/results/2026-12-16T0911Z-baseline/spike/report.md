## spike

Sudden spike from 0.5× to 3× nominal capacity, then back to 0.5×.

- Schedule: 160 req/s 30s → 960 req/s (2 s ramp) for 30s → 160 req/s for 60s
- SLO 500 ms · client timeout 2s · nominal capacity 320 req/s · duration scale 1 · run 124.1 s

| Measure | Count | Avg rate (/s) |
|---|---:|---:|
| Offered (iterations started + dropped) | 45435 | 366.2 |
| Generated requests | 45435 | 366.2 |
| Dropped iterations | 0 | 0.0 |
| Successful | 14251 | 114.9 |
| **Goodput** (successful ≤ SLO) | 13040 | **105.1** |
| Successful but > SLO | 1211 | 9.8 |
| Failed | 31184 | 251.4 |
| ↳ timeouts | 12415 | 100.1 |
| ↳ 5xx | 18769 | 151.3 |
| ↳ unexpected 4xx | 0 | 0.0 |
| ↳ network errors | 0 | 0.0 |

Goodput / offered: **28.7 %**

| Client latency (ms) | n | p50 | p95 | p99 | max |
|---|---:|---:|---:|---:|---:|
| All | 45435 | 50.6 | 2000.7 | 2001.0 | 2018.8 |
| Successful | 14251 | 50.8 | 1100.3 | 1822.8 | 1999.8 |
| Failed | 31184 | 5.0 | 2000.8 | 2001.1 | 2018.8 |

| Container | CPU avg % | CPU max % | Mem max (MiB) | samples |
|---|---:|---:|---:|---:|
| demo-backend | 38.3 | 131.0 | 136 | 62 |
| grafana | 0.9 | 7.9 | 95 | 62 |
| k6-bench | 29.3 | 173.8 | 871 | 61 |
| prometheus | 0.9 | 8.1 | 44 | 62 |

CPU % is relative to one core (100 % = one full core).

<details><summary>Timeline (5 s buckets, by completion time)</summary>

| t (s) | completed/s | success/s | goodput/s | timeouts/s | 5xx/s | dropped/s | p95 success (ms) |
|---:|---:|---:|---:|---:|---:|---:|---:|
| 0 | 144 | 144 | 144 | 0 | 0 | 0 | 52 |
| 5 | 160 | 160 | 160 | 0 | 0 | 0 | 52 |
| 10 | 160 | 160 | 160 | 0 | 0 | 0 | 52 |
| 15 | 160 | 160 | 160 | 0 | 0 | 0 | 52 |
| 20 | 160 | 160 | 160 | 0 | 0 | 0 | 52 |
| 25 | 160 | 160 | 160 | 0 | 0 | 0 | 52 |
| 30 | 389 | 261 | 116 | 88 | 40 | 0 | 1862 |
| 35 | 1176 | 0 | 0 | 532 | 644 | 0 | – |
| 40 | 961 | 0 | 0 | 298 | 663 | 0 | – |
| 45 | 968 | 0 | 0 | 294 | 674 | 0 | – |
| 50 | 960 | 0 | 0 | 305 | 654 | 0 | – |
| 55 | 953 | 0 | 0 | 290 | 663 | 0 | – |
| 60 | 733 | 0 | 0 | 317 | 416 | 0 | – |
| 65 | 198 | 0 | 0 | 198 | 0 | 0 | – |
| 70 | 161 | 1 | 0 | 160 | 0 | 0 | 1996 |
| 75 | 222 | 222 | 125 | 0 | 0 | 0 | 1819 |
| 80 | 160 | 160 | 160 | 0 | 0 | 0 | 52 |
| 85 | 160 | 160 | 160 | 0 | 0 | 0 | 52 |
| 90 | 160 | 160 | 160 | 0 | 0 | 0 | 52 |
| 95 | 160 | 160 | 160 | 0 | 0 | 0 | 52 |
| 100 | 160 | 160 | 160 | 0 | 0 | 0 | 52 |
| 105 | 160 | 160 | 160 | 0 | 0 | 0 | 52 |
| 110 | 160 | 160 | 160 | 0 | 0 | 0 | 52 |
| 115 | 160 | 160 | 160 | 0 | 0 | 0 | 52 |
| 120 | 143 | 143 | 143 | 0 | 0 | 0 | 52 |

</details>
