## priority

Two classes (50% interactive, 50% batch, X-Workload header) at 2× nominal capacity on /api/slow.

- Schedule: 640 req/s for 120s
- Target: `http://gateway:8080`
- SLO 500 ms · client timeout 2s · nominal capacity 320 req/s · duration scale 1 · run 120.4 s

| Measure | Count | Avg rate (/s) |
|---|---:|---:|
| Offered (iterations started + dropped) | 76800 | 638.1 |
| Generated requests | 76800 | 638.1 |
| Dropped iterations | 0 | 0.0 |
| Successful | 37043 | 307.8 |
| **Goodput** (successful ≤ SLO) | 37043 | **307.8** |
| Successful but > SLO | 0 | 0.0 |
| Failed | 39757 | 330.3 |
| ↳ timeouts | 0 | 0.0 |
| ↳ 5xx | 39757 | 330.3 |
| ↳ unexpected 4xx | 0 | 0.0 |
| ↳ network errors | 0 | 0.0 |
| Failures produced by FlowShield: rejections (429/503/413…) | 39757 | 330.3 |
| Failures produced by FlowShield: upstream errors (502/504) | 0 | 0.0 |

Goodput / offered: **48.2 %**

| Client latency (ms) | n | p50 | p95 | p99 | max |
|---|---:|---:|---:|---:|---:|
| All | 76800 | 251.4 | 345.9 | 357.0 | 403.8 |
| Successful | 37043 | 317.6 | 351.3 | 363.5 | 403.8 |
| Failed | 39757 | 250.8 | 251.5 | 251.8 | 265.8 |

| Endpoint | Requests | Success | Goodput | Timeouts | 5xx | p95 success (ms) |
|---|---:|---:|---:|---:|---:|---:|
| `/api/slow (batch)` | 38526 | 46 | 46 | 0 | 38480 | 371.2 |
| `/api/slow (interactive)` | 38274 | 36997 | 36997 | 0 | 1277 | 351.2 |

| Container | CPU avg % | CPU max % | Mem max (MiB) | samples |
|---|---:|---:|---:|---:|
| demo-backend | 37.6 | 99.9 | 60 | 59 |
| gateway | 30.4 | 43.1 | 64 | 59 |
| grafana | 1.2 | 6.7 | 304 | 59 |
| k6-bench | 52.8 | 147.4 | 663 | 58 |
| prometheus | 1.3 | 9.6 | 123 | 59 |

CPU % is relative to one core (100 % = one full core).

Controller (gradient/protect, Prometheus 5 s samples): limit min 8, mean 31.2, max 34; 14 changes between samples, 9 direction reversals.

<details><summary>Timeline (5 s buckets, by completion time)</summary>

| t (s) | completed/s | success/s | goodput/s | timeouts/s | 5xx/s | dropped/s | p95 success (ms) | limit |
|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| 0 | 516 | 194 | 194 | 0 | 321 | 0 | 307 | 12 |
| 5 | 641 | 311 | 311 | 0 | 329 | 0 | 337 | 28 |
| 10 | 636 | 311 | 311 | 0 | 325 | 0 | 347 | 32 |
| 15 | 639 | 310 | 310 | 0 | 329 | 0 | 343 | 33 |
| 20 | 641 | 311 | 311 | 0 | 330 | 0 | 346 | 34 |
| 25 | 641 | 311 | 311 | 0 | 330 | 0 | 346 | 33 |
| 30 | 639 | 308 | 308 | 0 | 331 | 0 | 348 | 34 |
| 35 | 641 | 310 | 310 | 0 | 331 | 0 | 357 | 33 |
| 40 | 638 | 311 | 311 | 0 | 328 | 0 | 347 | 33 |
| 45 | 640 | 310 | 310 | 0 | 330 | 0 | 355 | 33 |
| 50 | 640 | 310 | 310 | 0 | 330 | 0 | 349 | 33 |
| 55 | 639 | 310 | 310 | 0 | 328 | 0 | 350 | 33 |
| 60 | 642 | 311 | 311 | 0 | 331 | 0 | 361 | 33 |
| 65 | 640 | 310 | 310 | 0 | 330 | 0 | 348 | 33 |
| 70 | 646 | 313 | 313 | 0 | 333 | 0 | 317 | 34 |
| 75 | 636 | 311 | 311 | 0 | 324 | 0 | 301 | 34 |
| 80 | 637 | 310 | 310 | 0 | 327 | 0 | 352 | 33 |
| 85 | 641 | 312 | 312 | 0 | 329 | 0 | 355 | 33 |
| 90 | 641 | 310 | 310 | 0 | 332 | 0 | 354 | 33 |
| 95 | 641 | 312 | 312 | 0 | 330 | 0 | 349 | 33 |
| 100 | 636 | 311 | 311 | 0 | 325 | 0 | 351 | 33 |
| 105 | 642 | 314 | 314 | 0 | 328 | 0 | 357 | 34 |
| 110 | 640 | 311 | 311 | 0 | 329 | 0 | 355 | 33 |
| 115 | 643 | 311 | 311 | 0 | 332 | 0 | 355 | 34 |
| 120 | 124 | 65 | 65 | 0 | 59 | 0 | 356 | 33 |

</details>
