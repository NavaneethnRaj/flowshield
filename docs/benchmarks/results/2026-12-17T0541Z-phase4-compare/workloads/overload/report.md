## overload

Sustained overload at 2× nominal capacity on /api/slow.

- Schedule: constant 640 req/s for 90s
- Target: `http://gateway:8080`
- SLO 500 ms · client timeout 2s · nominal capacity 320 req/s · duration scale 1 · run 90.1 s

| Measure | Count | Avg rate (/s) |
|---|---:|---:|
| Offered (iterations started + dropped) | 57601 | 639.3 |
| Generated requests | 57601 | 639.3 |
| Dropped iterations | 0 | 0.0 |
| Successful | 27868 | 309.3 |
| **Goodput** (successful ≤ SLO) | 27868 | **309.3** |
| Successful but > SLO | 0 | 0.0 |
| Failed | 29733 | 330.0 |
| ↳ timeouts | 0 | 0.0 |
| ↳ 5xx | 29733 | 330.0 |
| ↳ unexpected 4xx | 0 | 0.0 |
| ↳ network errors | 0 | 0.0 |
| Failures produced by FlowShield: rejections (429/503/413…) | 29733 | 330.0 |
| Failures produced by FlowShield: upstream errors (502/504) | 0 | 0.0 |

Goodput / offered: **48.4 %**

| Client latency (ms) | n | p50 | p95 | p99 | max |
|---|---:|---:|---:|---:|---:|
| All | 57601 | 0.7 | 100.5 | 104.2 | 139.8 |
| Successful | 27868 | 94.9 | 102.1 | 106.3 | 139.8 |
| Failed | 29733 | 0.3 | 0.6 | 1.0 | 18.7 |

| Container | CPU avg % | CPU max % | Mem max (MiB) | samples |
|---|---:|---:|---:|---:|
| demo-backend | 42.6 | 106.9 | 60 | 44 |
| gateway | 28.4 | 40.5 | 69 | 44 |
| grafana | 1.3 | 7.1 | 304 | 44 |
| k6-bench | 46.9 | 147.6 | 674 | 43 |
| prometheus | 1.4 | 11.8 | 123 | 44 |

CPU % is relative to one core (100 % = one full core).

Controller (gradient/protect, Prometheus 5 s samples): limit min 30, mean 30.9, max 33; 14 changes between samples, 12 direction reversals.

<details><summary>Timeline (5 s buckets, by completion time)</summary>

| t (s) | completed/s | success/s | goodput/s | timeouts/s | 5xx/s | dropped/s | p95 success (ms) | limit |
|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| 0 | 614 | 294 | 294 | 0 | 321 | 0 | 109 | 33 |
| 5 | 640 | 313 | 313 | 0 | 327 | 0 | 100 | 30 |
| 10 | 640 | 308 | 308 | 0 | 332 | 0 | 103 | 31 |
| 15 | 640 | 312 | 312 | 0 | 328 | 0 | 101 | 31 |
| 20 | 641 | 308 | 308 | 0 | 333 | 0 | 104 | 31 |
| 25 | 638 | 309 | 309 | 0 | 329 | 0 | 101 | 31 |
| 30 | 640 | 309 | 309 | 0 | 332 | 0 | 102 | 30 |
| 35 | 640 | 311 | 311 | 0 | 329 | 0 | 101 | 31 |
| 40 | 640 | 310 | 310 | 0 | 330 | 0 | 101 | 30 |
| 45 | 641 | 307 | 307 | 0 | 334 | 0 | 103 | 30 |
| 50 | 639 | 310 | 310 | 0 | 329 | 0 | 102 | 31 |
| 55 | 641 | 310 | 310 | 0 | 332 | 0 | 102 | 30 |
| 60 | 638 | 306 | 306 | 0 | 332 | 0 | 103 | 31 |
| 65 | 640 | 311 | 311 | 0 | 329 | 0 | 101 | 30 |
| 70 | 640 | 308 | 308 | 0 | 332 | 0 | 104 | 32 |
| 75 | 641 | 311 | 311 | 0 | 330 | 0 | 101 | 31 |
| 80 | 639 | 310 | 310 | 0 | 329 | 0 | 102 | 30 |
| 85 | 641 | 311 | 311 | 0 | 330 | 0 | 102 | 31 |
| 90 | 25 | 15 | 15 | 0 | 10 | 0 | 100 | 31 |

</details>
