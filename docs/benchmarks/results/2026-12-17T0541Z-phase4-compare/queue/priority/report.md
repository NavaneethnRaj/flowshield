## priority

Two classes (50% interactive, 50% batch, X-Workload header) at 2× nominal capacity on /api/slow.

- Schedule: 640 req/s for 120s
- Target: `http://gateway:8080`
- SLO 500 ms · client timeout 2s · nominal capacity 320 req/s · duration scale 1 · run 120.4 s

| Measure | Count | Avg rate (/s) |
|---|---:|---:|
| Offered (iterations started + dropped) | 76801 | 637.7 |
| Generated requests | 76801 | 637.7 |
| Dropped iterations | 0 | 0.0 |
| Successful | 34912 | 289.9 |
| **Goodput** (successful ≤ SLO) | 34835 | **289.2** |
| Successful but > SLO | 77 | 0.6 |
| Failed | 41889 | 347.8 |
| ↳ timeouts | 0 | 0.0 |
| ↳ 5xx | 41889 | 347.8 |
| ↳ unexpected 4xx | 0 | 0.0 |
| ↳ network errors | 0 | 0.0 |
| Failures produced by FlowShield: rejections (429/503/413…) | 41889 | 347.8 |
| Failures produced by FlowShield: upstream errors (502/504) | 0 | 0.0 |

Goodput / offered: **45.4 %**

| Client latency (ms) | n | p50 | p95 | p99 | max |
|---|---:|---:|---:|---:|---:|
| All | 76801 | 258.4 | 434.4 | 448.1 | 818.3 |
| Successful | 34912 | 408.8 | 439.7 | 466.2 | 818.3 |
| Failed | 41889 | 251.0 | 267.3 | 326.9 | 632.3 |

| Endpoint | Requests | Success | Goodput | Timeouts | 5xx | p95 success (ms) |
|---|---:|---:|---:|---:|---:|---:|
| `/api/slow (batch)` | 38413 | 17482 | 17450 | 0 | 20931 | 439.7 |
| `/api/slow (interactive)` | 38388 | 17430 | 17385 | 0 | 20958 | 439.6 |

| Container | CPU avg % | CPU max % | Mem max (MiB) | samples |
|---|---:|---:|---:|---:|
| demo-backend | 55.3 | 181.1 | 60 | 57 |
| gateway | 38.3 | 81.2 | 69 | 57 |
| grafana | 1.8 | 20.0 | 302 | 57 |
| k6-bench | 67.2 | 392.0 | 659 | 56 |
| prometheus | 1.7 | 21.2 | 122 | 57 |

CPU % is relative to one core (100 % = one full core).

Controller (gradient/protect, Prometheus 5 s samples): limit min 8, mean 44.3, max 56; 18 changes between samples, 6 direction reversals.

<details><summary>Timeline (5 s buckets, by completion time)</summary>

| t (s) | completed/s | success/s | goodput/s | timeouts/s | 5xx/s | dropped/s | p95 success (ms) | limit |
|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| 0 | 599 | 128 | 126 | 0 | 471 | 0 | 457 | 8 |
| 5 | 637 | 221 | 221 | 0 | 416 | 0 | 426 | 10 |
| 10 | 642 | 198 | 191 | 0 | 444 | 0 | 488 | 22 |
| 15 | 638 | 251 | 248 | 0 | 388 | 0 | 474 | 27 |
| 20 | 639 | 285 | 283 | 0 | 355 | 0 | 453 | 37 |
| 25 | 639 | 296 | 296 | 0 | 343 | 0 | 443 | 46 |
| 30 | 640 | 280 | 279 | 0 | 360 | 0 | 461 | 48 |
| 35 | 640 | 309 | 309 | 0 | 330 | 0 | 431 | 43 |
| 40 | 639 | 313 | 313 | 0 | 327 | 0 | 437 | 51 |
| 45 | 640 | 314 | 314 | 0 | 326 | 0 | 432 | 52 |
| 50 | 642 | 315 | 315 | 0 | 327 | 0 | 430 | 52 |
| 55 | 638 | 311 | 311 | 0 | 328 | 0 | 441 | 52 |
| 60 | 640 | 314 | 314 | 0 | 326 | 0 | 443 | 54 |
| 65 | 640 | 313 | 313 | 0 | 327 | 0 | 434 | 55 |
| 70 | 641 | 315 | 315 | 0 | 326 | 0 | 429 | 52 |
| 75 | 638 | 311 | 311 | 0 | 327 | 0 | 439 | 52 |
| 80 | 640 | 314 | 314 | 0 | 326 | 0 | 443 | 53 |
| 85 | 640 | 311 | 311 | 0 | 329 | 0 | 439 | 56 |
| 90 | 641 | 310 | 310 | 0 | 330 | 0 | 437 | 53 |
| 95 | 640 | 312 | 312 | 0 | 329 | 0 | 434 | 52 |
| 100 | 640 | 303 | 303 | 0 | 337 | 0 | 437 | 52 |
| 105 | 639 | 309 | 309 | 0 | 331 | 0 | 428 | 52 |
| 110 | 639 | 311 | 311 | 0 | 329 | 0 | 433 | 51 |
| 115 | 640 | 312 | 312 | 0 | 329 | 0 | 439 | 51 |
| 120 | 47 | 29 | 29 | 0 | 18 | 0 | 428 | 53 |

</details>
