## burst

Repeated micro-bursts: 4 s at 0.5× then 1 s at 2.5× nominal capacity (average 0.9×).

- Schedule: 24 cycles of 160 req/s (4 s) / 800 req/s (1 s), 120 s total
- Target: `http://gateway:8080`
- SLO 500 ms · client timeout 2s · nominal capacity 320 req/s · duration scale 1 · run 120.3 s

| Measure | Count | Avg rate (/s) |
|---|---:|---:|
| Offered (iterations started + dropped) | 34501 | 286.7 |
| Generated requests | 34501 | 286.7 |
| Dropped iterations | 0 | 0.0 |
| Successful | 25291 | 210.2 |
| **Goodput** (successful ≤ SLO) | 25291 | **210.2** |
| Successful but > SLO | 0 | 0.0 |
| Failed | 9210 | 76.5 |
| ↳ timeouts | 0 | 0.0 |
| ↳ 5xx | 9210 | 76.5 |
| ↳ unexpected 4xx | 0 | 0.0 |
| ↳ network errors | 0 | 0.0 |
| Failures produced by FlowShield: rejections (429/503/413…) | 9210 | 76.5 |
| Failures produced by FlowShield: upstream errors (502/504) | 0 | 0.0 |

Goodput / offered: **73.3 %**

| Client latency (ms) | n | p50 | p95 | p99 | max |
|---|---:|---:|---:|---:|---:|
| All | 34501 | 250.2 | 351.1 | 367.7 | 414.4 |
| Successful | 25291 | 54.9 | 352.0 | 378.8 | 414.4 |
| Failed | 9210 | 250.8 | 251.7 | 252.9 | 258.0 |

| Container | CPU avg % | CPU max % | Mem max (MiB) | samples |
|---|---:|---:|---:|---:|
| demo-backend | 40.4 | 151.5 | 59 | 58 |
| gateway | 21.8 | 62.4 | 79 | 58 |
| grafana | 1.2 | 9.2 | 306 | 58 |
| k6-bench | 31.3 | 170.9 | 749 | 57 |
| prometheus | 1.4 | 11.4 | 118 | 58 |

CPU % is relative to one core (100 % = one full core).

Controller (gradient/protect, Prometheus 5 s samples): limit min 30, mean 32.5, max 53; 16 changes between samples, 12 direction reversals.

<details><summary>Timeline (5 s buckets, by completion time)</summary>

| t (s) | completed/s | success/s | goodput/s | timeouts/s | 5xx/s | dropped/s | p95 success (ms) | limit |
|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| 0 | 218 | 181 | 181 | 0 | 37 | 0 | 399 | 53 |
| 5 | 290 | 208 | 208 | 0 | 82 | 0 | 392 | 38 |
| 10 | 288 | 207 | 207 | 0 | 81 | 0 | 362 | 32 |
| 15 | 288 | 211 | 211 | 0 | 78 | 0 | 355 | 31 |
| 20 | 288 | 210 | 210 | 0 | 78 | 0 | 351 | 30 |
| 25 | 288 | 211 | 211 | 0 | 77 | 0 | 351 | 30 |
| 30 | 289 | 213 | 213 | 0 | 76 | 0 | 349 | 31 |
| 35 | 287 | 212 | 212 | 0 | 76 | 0 | 348 | 30 |
| 40 | 288 | 213 | 213 | 0 | 75 | 0 | 350 | 30 |
| 45 | 288 | 212 | 212 | 0 | 76 | 0 | 350 | 31 |
| 50 | 288 | 212 | 212 | 0 | 76 | 0 | 349 | 31 |
| 55 | 288 | 212 | 212 | 0 | 76 | 0 | 350 | 30 |
| 60 | 288 | 210 | 210 | 0 | 77 | 0 | 352 | 30 |
| 65 | 288 | 211 | 211 | 0 | 77 | 0 | 352 | 31 |
| 70 | 288 | 211 | 211 | 0 | 77 | 0 | 351 | 30 |
| 75 | 289 | 211 | 211 | 0 | 77 | 0 | 352 | 30 |
| 80 | 288 | 211 | 211 | 0 | 76 | 0 | 351 | 31 |
| 85 | 288 | 210 | 210 | 0 | 78 | 0 | 352 | 30 |
| 90 | 288 | 210 | 210 | 0 | 77 | 0 | 351 | 30 |
| 95 | 288 | 211 | 211 | 0 | 77 | 0 | 352 | 30 |
| 100 | 288 | 211 | 211 | 0 | 77 | 0 | 351 | 31 |
| 105 | 288 | 211 | 211 | 0 | 77 | 0 | 351 | 30 |
| 110 | 288 | 212 | 212 | 0 | 76 | 0 | 351 | 31 |
| 115 | 289 | 211 | 211 | 0 | 78 | 0 | 351 | 31 |
| 120 | 55 | 25 | 25 | 0 | 30 | 0 | 352 | 30 |

</details>
