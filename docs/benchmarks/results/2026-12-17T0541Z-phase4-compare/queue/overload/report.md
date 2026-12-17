## overload

Sustained overload at 2× nominal capacity on /api/slow.

- Schedule: constant 640 req/s for 90s
- Target: `http://gateway:8080`
- SLO 500 ms · client timeout 2s · nominal capacity 320 req/s · duration scale 1 · run 90.3 s

| Measure | Count | Avg rate (/s) |
|---|---:|---:|
| Offered (iterations started + dropped) | 57601 | 637.7 |
| Generated requests | 57601 | 637.7 |
| Dropped iterations | 0 | 0.0 |
| Successful | 28041 | 310.4 |
| **Goodput** (successful ≤ SLO) | 28041 | **310.4** |
| Successful but > SLO | 0 | 0.0 |
| Failed | 29560 | 327.3 |
| ↳ timeouts | 0 | 0.0 |
| ↳ 5xx | 29560 | 327.3 |
| ↳ unexpected 4xx | 0 | 0.0 |
| ↳ network errors | 0 | 0.0 |
| Failures produced by FlowShield: rejections (429/503/413…) | 29560 | 327.3 |
| Failures produced by FlowShield: upstream errors (502/504) | 0 | 0.0 |

Goodput / offered: **48.7 %**

| Client latency (ms) | n | p50 | p95 | p99 | max |
|---|---:|---:|---:|---:|---:|
| All | 57601 | 251.7 | 347.8 | 351.8 | 359.8 |
| Successful | 28041 | 341.2 | 349.7 | 353.1 | 359.8 |
| Failed | 29560 | 250.9 | 251.6 | 252.0 | 261.3 |

| Container | CPU avg % | CPU max % | Mem max (MiB) | samples |
|---|---:|---:|---:|---:|
| demo-backend | 49.4 | 141.1 | 60 | 44 |
| gateway | 36.9 | 62.5 | 78 | 44 |
| grafana | 1.4 | 10.4 | 306 | 44 |
| k6-bench | 60.7 | 175.4 | 673 | 43 |
| prometheus | 1.4 | 14.1 | 119 | 44 |

CPU % is relative to one core (100 % = one full core).

Controller (gradient/protect, Prometheus 5 s samples): limit min 27, mean 28.5, max 30; 15 changes between samples, 8 direction reversals.

<details><summary>Timeline (5 s buckets, by completion time)</summary>

| t (s) | completed/s | success/s | goodput/s | timeouts/s | 5xx/s | dropped/s | p95 success (ms) | limit |
|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| 0 | 477 | 246 | 246 | 0 | 231 | 0 | 352 | 30 |
| 5 | 640 | 308 | 308 | 0 | 332 | 0 | 349 | 29 |
| 10 | 642 | 311 | 311 | 0 | 330 | 0 | 349 | 29 |
| 15 | 638 | 309 | 309 | 0 | 330 | 0 | 350 | 29 |
| 20 | 641 | 313 | 313 | 0 | 328 | 0 | 348 | 27 |
| 25 | 639 | 308 | 308 | 0 | 331 | 0 | 350 | 28 |
| 30 | 640 | 312 | 312 | 0 | 328 | 0 | 352 | 29 |
| 35 | 642 | 311 | 311 | 0 | 331 | 0 | 350 | 28 |
| 40 | 639 | 309 | 309 | 0 | 329 | 0 | 346 | 27 |
| 45 | 641 | 312 | 312 | 0 | 328 | 0 | 348 | 29 |
| 50 | 641 | 312 | 312 | 0 | 329 | 0 | 347 | 28 |
| 55 | 639 | 310 | 310 | 0 | 329 | 0 | 349 | 27 |
| 60 | 639 | 311 | 311 | 0 | 328 | 0 | 350 | 28 |
| 65 | 640 | 311 | 311 | 0 | 329 | 0 | 351 | 30 |
| 70 | 641 | 312 | 312 | 0 | 329 | 0 | 349 | 29 |
| 75 | 639 | 308 | 308 | 0 | 332 | 0 | 350 | 28 |
| 80 | 640 | 311 | 311 | 0 | 329 | 0 | 351 | 28 |
| 85 | 641 | 312 | 312 | 0 | 329 | 0 | 349 | 29 |
| 90 | 163 | 82 | 82 | 0 | 81 | 0 | 349 | 28 |

</details>
