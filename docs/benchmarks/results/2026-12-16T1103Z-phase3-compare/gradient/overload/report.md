## overload

Sustained overload at 2× nominal capacity on /api/slow.

- Schedule: constant 640 req/s for 90s
- Target: `http://gateway:8080`
- SLO 500 ms · client timeout 2s · nominal capacity 320 req/s · duration scale 1 · run 90.1 s

| Measure | Count | Avg rate (/s) |
|---|---:|---:|
| Offered (iterations started + dropped) | 57601 | 639.2 |
| Generated requests | 57601 | 639.2 |
| Dropped iterations | 0 | 0.0 |
| Successful | 27884 | 309.4 |
| **Goodput** (successful ≤ SLO) | 27884 | **309.4** |
| Successful but > SLO | 0 | 0.0 |
| Failed | 29717 | 329.8 |
| ↳ timeouts | 0 | 0.0 |
| ↳ 5xx | 29717 | 329.8 |
| ↳ unexpected 4xx | 0 | 0.0 |
| ↳ network errors | 0 | 0.0 |
| Failures produced by FlowShield: rejections (429/503/413…) | 29717 | 329.8 |
| Failures produced by FlowShield: upstream errors (502/504) | 0 | 0.0 |

Goodput / offered: **48.4 %**

| Client latency (ms) | n | p50 | p95 | p99 | max |
|---|---:|---:|---:|---:|---:|
| All | 57601 | 0.4 | 110.9 | 130.2 | 138.6 |
| Successful | 27884 | 97.3 | 125.7 | 131.8 | 138.6 |
| Failed | 29717 | 0.2 | 0.3 | 0.5 | 13.2 |

| Container | CPU avg % | CPU max % | Mem max (MiB) | samples |
|---|---:|---:|---:|---:|
| demo-backend | 31.3 | 87.4 | 126 | 45 |
| gateway | 17.5 | 30.4 | 61 | 45 |
| grafana | 0.7 | 4.9 | 91 | 45 |
| k6-bench | 28.8 | 90.0 | 681 | 44 |
| prometheus | 0.9 | 9.8 | 59 | 45 |

CPU % is relative to one core (100 % = one full core).

Controller (gradient/protect, Prometheus 5 s samples): limit min 8, mean 30.2, max 35; 13 changes between samples, 8 direction reversals.

<details><summary>Timeline (5 s buckets, by completion time)</summary>

| t (s) | completed/s | success/s | goodput/s | timeouts/s | 5xx/s | dropped/s | p95 success (ms) | limit |
|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| 0 | 569 | 221 | 221 | 0 | 348 | 0 | 63 | 8 |
| 5 | 639 | 315 | 315 | 0 | 323 | 0 | 99 | 18 |
| 10 | 639 | 312 | 312 | 0 | 327 | 0 | 123 | 31 |
| 15 | 641 | 314 | 314 | 0 | 327 | 0 | 115 | 34 |
| 20 | 640 | 312 | 312 | 0 | 328 | 0 | 128 | 33 |
| 25 | 639 | 313 | 313 | 0 | 326 | 0 | 118 | 34 |
| 30 | 640 | 312 | 312 | 0 | 328 | 0 | 122 | 33 |
| 35 | 640 | 313 | 313 | 0 | 327 | 0 | 125 | 34 |
| 40 | 640 | 315 | 315 | 0 | 326 | 0 | 113 | 34 |
| 45 | 640 | 314 | 314 | 0 | 326 | 0 | 127 | 32 |
| 50 | 642 | 314 | 314 | 0 | 328 | 0 | 130 | 33 |
| 55 | 638 | 309 | 309 | 0 | 329 | 0 | 128 | 35 |
| 60 | 640 | 311 | 311 | 0 | 329 | 0 | 128 | 34 |
| 65 | 640 | 314 | 314 | 0 | 326 | 0 | 131 | 34 |
| 70 | 640 | 312 | 312 | 0 | 328 | 0 | 122 | 34 |
| 75 | 640 | 311 | 311 | 0 | 329 | 0 | 129 | 33 |
| 80 | 642 | 314 | 314 | 0 | 328 | 0 | 130 | 34 |
| 85 | 638 | 311 | 311 | 0 | 327 | 0 | 130 | 34 |
| 90 | 74 | 39 | 39 | 0 | 34 | 0 | 119 | 34 |

</details>
