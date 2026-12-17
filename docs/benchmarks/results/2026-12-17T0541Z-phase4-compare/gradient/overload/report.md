## overload

Sustained overload at 2× nominal capacity on /api/slow.

- Schedule: constant 640 req/s for 90s
- Target: `http://gateway:8080`
- SLO 500 ms · client timeout 2s · nominal capacity 320 req/s · duration scale 1 · run 90.2 s

| Measure | Count | Avg rate (/s) |
|---|---:|---:|
| Offered (iterations started + dropped) | 57600 | 638.6 |
| Generated requests | 57600 | 638.6 |
| Dropped iterations | 0 | 0.0 |
| Successful | 26177 | 290.2 |
| **Goodput** (successful ≤ SLO) | 26177 | **290.2** |
| Successful but > SLO | 0 | 0.0 |
| Failed | 31423 | 348.4 |
| ↳ timeouts | 0 | 0.0 |
| ↳ 5xx | 31423 | 348.4 |
| ↳ unexpected 4xx | 0 | 0.0 |
| ↳ network errors | 0 | 0.0 |
| Failures produced by FlowShield: rejections (429/503/413…) | 31423 | 348.4 |
| Failures produced by FlowShield: upstream errors (502/504) | 0 | 0.0 |

Goodput / offered: **45.4 %**

| Client latency (ms) | n | p50 | p95 | p99 | max |
|---|---:|---:|---:|---:|---:|
| All | 57600 | 3.0 | 164.5 | 190.1 | 484.1 |
| Successful | 26177 | 98.5 | 183.8 | 195.6 | 484.1 |
| Failed | 31423 | 0.5 | 4.5 | 11.9 | 40.2 |

| Container | CPU avg % | CPU max % | Mem max (MiB) | samples |
|---|---:|---:|---:|---:|
| demo-backend | 67.8 | 168.3 | 59 | 42 |
| gateway | 46.5 | 108.8 | 75 | 42 |
| grafana | 2.4 | 25.5 | 301 | 42 |
| k6-bench | 71.8 | 200.6 | 685 | 41 |
| prometheus | 2.1 | 29.0 | 122 | 42 |

CPU % is relative to one core (100 % = one full core).

Controller (gradient/protect, Prometheus 5 s samples): limit min 25, mean 34.9, max 57; 15 changes between samples, 4 direction reversals.

<details><summary>Timeline (5 s buckets, by completion time)</summary>

| t (s) | completed/s | success/s | goodput/s | timeouts/s | 5xx/s | dropped/s | p95 success (ms) | limit |
|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| 0 | 606 | 293 | 293 | 0 | 313 | 0 | 103 | 32 |
| 5 | 640 | 311 | 311 | 0 | 329 | 0 | 103 | 33 |
| 10 | 640 | 312 | 312 | 0 | 328 | 0 | 103 | 32 |
| 15 | 641 | 301 | 301 | 0 | 339 | 0 | 122 | 30 |
| 20 | 640 | 309 | 309 | 0 | 331 | 0 | 104 | 30 |
| 25 | 640 | 311 | 311 | 0 | 330 | 0 | 102 | 30 |
| 30 | 639 | 307 | 307 | 0 | 332 | 0 | 105 | 33 |
| 35 | 640 | 314 | 314 | 0 | 326 | 0 | 103 | 32 |
| 40 | 640 | 313 | 313 | 0 | 327 | 0 | 102 | 32 |
| 45 | 641 | 270 | 270 | 0 | 371 | 0 | 155 | 31 |
| 50 | 639 | 284 | 284 | 0 | 355 | 0 | 114 | 28 |
| 55 | 641 | 263 | 263 | 0 | 378 | 0 | 130 | 27 |
| 60 | 640 | 267 | 267 | 0 | 372 | 0 | 126 | 25 |
| 65 | 640 | 248 | 248 | 0 | 392 | 0 | 156 | 29 |
| 70 | 636 | 244 | 244 | 0 | 392 | 0 | 183 | 34 |
| 75 | 639 | 241 | 241 | 0 | 398 | 0 | 261 | 40 |
| 80 | 642 | 311 | 311 | 0 | 331 | 0 | 191 | 56 |
| 85 | 638 | 311 | 311 | 0 | 327 | 0 | 194 | 56 |
| 90 | 38 | 24 | 24 | 0 | 13 | 0 | 194 | 57 |

</details>
