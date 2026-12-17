## priority

Two classes (50% interactive, 50% batch, X-Workload header) at 2× nominal capacity on /api/slow.

- Schedule: 640 req/s for 120s
- Target: `http://gateway:8080`
- SLO 500 ms · client timeout 2s · nominal capacity 320 req/s · duration scale 1 · run 120.3 s

| Measure | Count | Avg rate (/s) |
|---|---:|---:|
| Offered (iterations started + dropped) | 76800 | 638.2 |
| Generated requests | 76800 | 638.2 |
| Dropped iterations | 0 | 0.0 |
| Successful | 37341 | 310.3 |
| **Goodput** (successful ≤ SLO) | 37341 | **310.3** |
| Successful but > SLO | 0 | 0.0 |
| Failed | 39459 | 327.9 |
| ↳ timeouts | 0 | 0.0 |
| ↳ 5xx | 39459 | 327.9 |
| ↳ unexpected 4xx | 0 | 0.0 |
| ↳ network errors | 0 | 0.0 |
| Failures produced by FlowShield: rejections (429/503/413…) | 39459 | 327.9 |
| Failures produced by FlowShield: upstream errors (502/504) | 0 | 0.0 |

Goodput / offered: **48.6 %**

| Client latency (ms) | n | p50 | p95 | p99 | max |
|---|---:|---:|---:|---:|---:|
| All | 76800 | 251.3 | 354.0 | 369.5 | 411.1 |
| Successful | 37341 | 339.4 | 361.5 | 376.2 | 411.1 |
| Failed | 39459 | 250.7 | 251.3 | 251.5 | 260.6 |

| Endpoint | Requests | Success | Goodput | Timeouts | 5xx | p95 success (ms) |
|---|---:|---:|---:|---:|---:|---:|
| `/api/slow (batch)` | 38283 | 3473 | 3473 | 0 | 34810 | 378.2 |
| `/api/slow (interactive)` | 38517 | 33868 | 33868 | 0 | 4649 | 360.0 |

| Container | CPU avg % | CPU max % | Mem max (MiB) | samples |
|---|---:|---:|---:|---:|
| demo-backend | 27.0 | 84.6 | 51 | 59 |
| gateway | 20.4 | 31.8 | 64 | 59 |
| grafana | 0.9 | 6.5 | 304 | 59 |
| k6-bench | 31.5 | 84.8 | 656 | 58 |
| prometheus | 0.9 | 7.6 | 121 | 59 |

CPU % is relative to one core (100 % = one full core).

Controller (gradient/protect, Prometheus 5 s samples): limit min 8, mean 31.4, max 34; 13 changes between samples, 8 direction reversals.

<details><summary>Timeline (5 s buckets, by completion time)</summary>

| t (s) | completed/s | success/s | goodput/s | timeouts/s | 5xx/s | dropped/s | p95 success (ms) | limit |
|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| 0 | 591 | 237 | 237 | 0 | 354 | 0 | 311 | 14 |
| 5 | 637 | 312 | 312 | 0 | 325 | 0 | 349 | 29 |
| 10 | 641 | 314 | 314 | 0 | 327 | 0 | 351 | 32 |
| 15 | 639 | 313 | 313 | 0 | 325 | 0 | 356 | 33 |
| 20 | 640 | 314 | 314 | 0 | 326 | 0 | 365 | 33 |
| 25 | 641 | 314 | 314 | 0 | 327 | 0 | 361 | 34 |
| 30 | 640 | 314 | 314 | 0 | 327 | 0 | 362 | 34 |
| 35 | 640 | 314 | 314 | 0 | 326 | 0 | 359 | 33 |
| 40 | 640 | 312 | 312 | 0 | 328 | 0 | 363 | 33 |
| 45 | 639 | 312 | 312 | 0 | 328 | 0 | 361 | 33 |
| 50 | 639 | 311 | 311 | 0 | 328 | 0 | 360 | 33 |
| 55 | 640 | 315 | 315 | 0 | 326 | 0 | 364 | 33 |
| 60 | 640 | 314 | 314 | 0 | 326 | 0 | 367 | 34 |
| 65 | 641 | 314 | 314 | 0 | 327 | 0 | 365 | 34 |
| 70 | 640 | 312 | 312 | 0 | 328 | 0 | 361 | 33 |
| 75 | 639 | 311 | 311 | 0 | 328 | 0 | 362 | 33 |
| 80 | 642 | 314 | 314 | 0 | 327 | 0 | 357 | 33 |
| 85 | 640 | 314 | 314 | 0 | 326 | 0 | 361 | 33 |
| 90 | 639 | 312 | 312 | 0 | 328 | 0 | 361 | 33 |
| 95 | 640 | 313 | 313 | 0 | 327 | 0 | 360 | 34 |
| 100 | 640 | 314 | 314 | 0 | 325 | 0 | 364 | 33 |
| 105 | 640 | 314 | 314 | 0 | 326 | 0 | 368 | 34 |
| 110 | 639 | 312 | 312 | 0 | 327 | 0 | 367 | 34 |
| 115 | 641 | 314 | 314 | 0 | 326 | 0 | 359 | 33 |
| 120 | 51 | 29 | 29 | 0 | 23 | 0 | 370 | 34 |

</details>
