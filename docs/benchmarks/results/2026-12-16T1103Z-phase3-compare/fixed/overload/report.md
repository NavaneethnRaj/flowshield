## overload

Sustained overload at 2× nominal capacity on /api/slow.

- Schedule: constant 640 req/s for 90s
- Target: `http://gateway:8080`
- SLO 500 ms · client timeout 2s · nominal capacity 320 req/s · duration scale 1 · run 90.0 s

| Measure | Count | Avg rate (/s) |
|---|---:|---:|
| Offered (iterations started + dropped) | 57601 | 639.7 |
| Generated requests | 57601 | 639.7 |
| Dropped iterations | 0 | 0.0 |
| Successful | 27129 | 301.3 |
| **Goodput** (successful ≤ SLO) | 27129 | **301.3** |
| Successful but > SLO | 0 | 0.0 |
| Failed | 30472 | 338.4 |
| ↳ timeouts | 0 | 0.0 |
| ↳ 5xx | 30472 | 338.4 |
| ↳ unexpected 4xx | 0 | 0.0 |
| ↳ network errors | 0 | 0.0 |
| Failures produced by FlowShield: rejections (429/503/413…) | 30472 | 338.4 |
| Failures produced by FlowShield: upstream errors (502/504) | 0 | 0.0 |

Goodput / offered: **47.1 %**

| Client latency (ms) | n | p50 | p95 | p99 | max |
|---|---:|---:|---:|---:|---:|
| All | 57601 | 0.6 | 53.1 | 58.7 | 190.0 |
| Successful | 27129 | 51.2 | 55.2 | 61.8 | 190.0 |
| Failed | 30472 | 0.2 | 0.7 | 2.4 | 35.1 |

| Container | CPU avg % | CPU max % | Mem max (MiB) | samples |
|---|---:|---:|---:|---:|
| demo-backend | 43.3 | 170.9 | 125 | 45 |
| gateway | 24.9 | 85.9 | 64 | 45 |
| grafana | 1.0 | 9.7 | 92 | 45 |
| k6-bench | 43.7 | 167.7 | 675 | 43 |
| prometheus | 1.0 | 6.3 | 49 | 45 |

CPU % is relative to one core (100 % = one full core).

Controller (fixed/protect, Prometheus 5 s samples): limit min 16, mean 16.0, max 16; 0 changes between samples, 0 direction reversals.

<details><summary>Timeline (5 s buckets, by completion time)</summary>

| t (s) | completed/s | success/s | goodput/s | timeouts/s | 5xx/s | dropped/s | p95 success (ms) | limit |
|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| 0 | 612 | 284 | 284 | 0 | 328 | 0 | 57 | 16 |
| 5 | 640 | 307 | 307 | 0 | 333 | 0 | 52 | 16 |
| 10 | 640 | 304 | 304 | 0 | 336 | 0 | 54 | 16 |
| 15 | 640 | 303 | 303 | 0 | 336 | 0 | 54 | 16 |
| 20 | 640 | 307 | 307 | 0 | 333 | 0 | 52 | 16 |
| 25 | 640 | 306 | 306 | 0 | 334 | 0 | 53 | 16 |
| 30 | 640 | 306 | 306 | 0 | 333 | 0 | 53 | 16 |
| 35 | 640 | 307 | 307 | 0 | 333 | 0 | 52 | 16 |
| 40 | 640 | 305 | 305 | 0 | 335 | 0 | 53 | 16 |
| 45 | 640 | 304 | 304 | 0 | 336 | 0 | 53 | 16 |
| 50 | 640 | 285 | 285 | 0 | 355 | 0 | 61 | 16 |
| 55 | 640 | 295 | 295 | 0 | 345 | 0 | 60 | 16 |
| 60 | 640 | 289 | 289 | 0 | 351 | 0 | 62 | 16 |
| 65 | 640 | 305 | 305 | 0 | 336 | 0 | 53 | 16 |
| 70 | 640 | 301 | 301 | 0 | 338 | 0 | 57 | 16 |
| 75 | 640 | 299 | 299 | 0 | 341 | 0 | 57 | 16 |
| 80 | 640 | 302 | 302 | 0 | 338 | 0 | 55 | 16 |
| 85 | 640 | 302 | 302 | 0 | 338 | 0 | 57 | 16 |
| 90 | 28 | 14 | 14 | 0 | 14 | 0 | 54 | 16 |

</details>
