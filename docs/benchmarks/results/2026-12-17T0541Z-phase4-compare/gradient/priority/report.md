## priority

Two classes (50% interactive, 50% batch, X-Workload header) at 2× nominal capacity on /api/slow.

- Schedule: 640 req/s for 120s
- Target: `http://gateway:8080`
- SLO 500 ms · client timeout 2s · nominal capacity 320 req/s · duration scale 1 · run 120.1 s

| Measure | Count | Avg rate (/s) |
|---|---:|---:|
| Offered (iterations started + dropped) | 76800 | 639.4 |
| Generated requests | 76800 | 639.4 |
| Dropped iterations | 0 | 0.0 |
| Successful | 37170 | 309.5 |
| **Goodput** (successful ≤ SLO) | 37170 | **309.5** |
| Successful but > SLO | 0 | 0.0 |
| Failed | 39630 | 330.0 |
| ↳ timeouts | 0 | 0.0 |
| ↳ 5xx | 39630 | 330.0 |
| ↳ unexpected 4xx | 0 | 0.0 |
| ↳ network errors | 0 | 0.0 |
| Failures produced by FlowShield: rejections (429/503/413…) | 39630 | 330.0 |
| Failures produced by FlowShield: upstream errors (502/504) | 0 | 0.0 |

Goodput / offered: **48.4 %**

| Client latency (ms) | n | p50 | p95 | p99 | max |
|---|---:|---:|---:|---:|---:|
| All | 76800 | 0.7 | 101.9 | 111.0 | 135.2 |
| Successful | 37170 | 96.7 | 103.6 | 121.9 | 135.2 |
| Failed | 39630 | 0.2 | 0.6 | 0.9 | 14.6 |

| Endpoint | Requests | Success | Goodput | Timeouts | 5xx | p95 success (ms) |
|---|---:|---:|---:|---:|---:|---:|
| `/api/slow (batch)` | 38451 | 18624 | 18624 | 0 | 19827 | 103.6 |
| `/api/slow (interactive)` | 38349 | 18546 | 18546 | 0 | 19803 | 103.6 |

| Container | CPU avg % | CPU max % | Mem max (MiB) | samples |
|---|---:|---:|---:|---:|
| demo-backend | 37.0 | 111.8 | 60 | 59 |
| gateway | 22.0 | 42.4 | 62 | 59 |
| grafana | 0.9 | 9.6 | 304 | 59 |
| k6-bench | 36.5 | 102.0 | 667 | 58 |
| prometheus | 0.9 | 7.5 | 120 | 59 |

CPU % is relative to one core (100 % = one full core).

Controller (gradient/protect, Prometheus 5 s samples): limit min 8, mean 29.9, max 33; 17 changes between samples, 13 direction reversals.

<details><summary>Timeline (5 s buckets, by completion time)</summary>

| t (s) | completed/s | success/s | goodput/s | timeouts/s | 5xx/s | dropped/s | p95 success (ms) | limit |
|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| 0 | 523 | 198 | 198 | 0 | 325 | 0 | 61 | 8 |
| 5 | 637 | 309 | 309 | 0 | 328 | 0 | 100 | 21 |
| 10 | 641 | 312 | 312 | 0 | 329 | 0 | 102 | 32 |
| 15 | 640 | 309 | 309 | 0 | 331 | 0 | 104 | 31 |
| 20 | 640 | 311 | 311 | 0 | 329 | 0 | 103 | 32 |
| 25 | 640 | 310 | 310 | 0 | 330 | 0 | 104 | 31 |
| 30 | 641 | 310 | 310 | 0 | 330 | 0 | 103 | 32 |
| 35 | 640 | 313 | 313 | 0 | 327 | 0 | 103 | 32 |
| 40 | 640 | 309 | 309 | 0 | 330 | 0 | 104 | 32 |
| 45 | 640 | 311 | 311 | 0 | 329 | 0 | 117 | 33 |
| 50 | 640 | 314 | 314 | 0 | 326 | 0 | 102 | 32 |
| 55 | 640 | 312 | 312 | 0 | 328 | 0 | 104 | 31 |
| 60 | 640 | 311 | 311 | 0 | 329 | 0 | 107 | 33 |
| 65 | 640 | 312 | 312 | 0 | 328 | 0 | 113 | 33 |
| 70 | 640 | 314 | 314 | 0 | 326 | 0 | 102 | 32 |
| 75 | 640 | 312 | 312 | 0 | 327 | 0 | 102 | 32 |
| 80 | 640 | 314 | 314 | 0 | 326 | 0 | 123 | 33 |
| 85 | 640 | 313 | 313 | 0 | 327 | 0 | 106 | 33 |
| 90 | 641 | 314 | 314 | 0 | 327 | 0 | 103 | 32 |
| 95 | 639 | 312 | 312 | 0 | 327 | 0 | 103 | 33 |
| 100 | 639 | 311 | 311 | 0 | 328 | 0 | 106 | 33 |
| 105 | 643 | 314 | 314 | 0 | 329 | 0 | 106 | 32 |
| 110 | 638 | 312 | 312 | 0 | 326 | 0 | 108 | 32 |
| 115 | 641 | 314 | 314 | 0 | 327 | 0 | 104 | 33 |
| 120 | 119 | 62 | 62 | 0 | 57 | 0 | 102 | 32 |

</details>
