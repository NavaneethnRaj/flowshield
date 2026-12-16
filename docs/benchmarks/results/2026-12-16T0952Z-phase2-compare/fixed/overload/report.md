## overload

Sustained overload at 2× nominal capacity on /api/slow.

- Schedule: constant 640 req/s for 90s
- Target: `http://gateway:8080`
- SLO 500 ms · client timeout 2s · nominal capacity 320 req/s · duration scale 1 · run 90.1 s

| Measure | Count | Avg rate (/s) |
|---|---:|---:|
| Offered (iterations started + dropped) | 57601 | 639.6 |
| Generated requests | 57601 | 639.6 |
| Dropped iterations | 0 | 0.0 |
| Successful | 23842 | 264.7 |
| **Goodput** (successful ≤ SLO) | 23842 | **264.7** |
| Successful but > SLO | 0 | 0.0 |
| Failed | 33759 | 374.8 |
| ↳ timeouts | 0 | 0.0 |
| ↳ 5xx | 33759 | 374.8 |
| ↳ unexpected 4xx | 0 | 0.0 |
| ↳ network errors | 0 | 0.0 |
| Failures produced by FlowShield: rejections (429/503/413…) | 33759 | 374.8 |
| Failures produced by FlowShield: upstream errors (502/504) | 0 | 0.0 |

Goodput / offered: **41.4 %**

| Client latency (ms) | n | p50 | p95 | p99 | max |
|---|---:|---:|---:|---:|---:|
| All | 57601 | 2.6 | 74.1 | 124.3 | 468.3 |
| Successful | 23842 | 52.2 | 95.7 | 167.3 | 468.3 |
| Failed | 33759 | 0.5 | 7.4 | 45.7 | 318.8 |

| Container | CPU avg % | CPU max % | Mem max (MiB) | samples |
|---|---:|---:|---:|---:|
| demo-backend | 56.5 | 138.6 | 140 | 43 |
| gateway | 40.9 | 123.0 | 85 | 43 |
| grafana | 1.8 | 18.0 | 97 | 43 |
| k6-bench | 82.9 | 313.2 | 666 | 42 |
| prometheus | 1.7 | 12.4 | 45 | 43 |

CPU % is relative to one core (100 % = one full core).

<details><summary>Timeline (5 s buckets, by completion time)</summary>

| t (s) | completed/s | success/s | goodput/s | timeouts/s | 5xx/s | dropped/s | p95 success (ms) |
|---:|---:|---:|---:|---:|---:|---:|---:|
| 0 | 580 | 179 | 179 | 0 | 401 | 0 | 230 |
| 5 | 640 | 175 | 175 | 0 | 465 | 0 | 138 |
| 10 | 640 | 182 | 182 | 0 | 458 | 0 | 125 |
| 15 | 640 | 200 | 200 | 0 | 440 | 0 | 106 |
| 20 | 640 | 284 | 284 | 0 | 357 | 0 | 63 |
| 25 | 640 | 287 | 287 | 0 | 353 | 0 | 64 |
| 30 | 640 | 291 | 291 | 0 | 349 | 0 | 60 |
| 35 | 640 | 234 | 234 | 0 | 405 | 0 | 186 |
| 40 | 640 | 296 | 296 | 0 | 344 | 0 | 58 |
| 45 | 640 | 248 | 248 | 0 | 392 | 0 | 156 |
| 50 | 640 | 271 | 271 | 0 | 369 | 0 | 88 |
| 55 | 640 | 269 | 269 | 0 | 371 | 0 | 115 |
| 60 | 641 | 305 | 305 | 0 | 336 | 0 | 53 |
| 65 | 640 | 303 | 303 | 0 | 337 | 0 | 54 |
| 70 | 640 | 304 | 304 | 0 | 336 | 0 | 54 |
| 75 | 640 | 304 | 304 | 0 | 336 | 0 | 55 |
| 80 | 640 | 304 | 304 | 0 | 336 | 0 | 53 |
| 85 | 640 | 302 | 302 | 0 | 338 | 0 | 54 |
| 90 | 60 | 31 | 31 | 0 | 29 | 0 | 52 |

</details>
