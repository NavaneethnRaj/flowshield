## overload

Sustained overload at 2× nominal capacity on /api/slow.

- Schedule: constant 640 req/s for 90s
- Target: `http://gateway:8080`
- SLO 500 ms · client timeout 2s · nominal capacity 320 req/s · duration scale 1 · run 90.2 s

| Measure | Count | Avg rate (/s) |
|---|---:|---:|
| Offered (iterations started + dropped) | 57601 | 638.4 |
| Generated requests | 57601 | 638.4 |
| Dropped iterations | 0 | 0.0 |
| Successful | 27447 | 304.2 |
| **Goodput** (successful ≤ SLO) | 27447 | **304.2** |
| Successful but > SLO | 0 | 0.0 |
| Failed | 30154 | 334.2 |
| ↳ timeouts | 0 | 0.0 |
| ↳ 5xx | 30154 | 334.2 |
| ↳ unexpected 4xx | 0 | 0.0 |
| ↳ network errors | 0 | 0.0 |
| Failures produced by FlowShield: rejections (429/503/413…) | 30154 | 334.2 |
| Failures produced by FlowShield: upstream errors (502/504) | 0 | 0.0 |

Goodput / offered: **47.7 %**

| Client latency (ms) | n | p50 | p95 | p99 | max |
|---|---:|---:|---:|---:|---:|
| All | 57601 | 1.8 | 245.4 | 276.1 | 462.4 |
| Successful | 27447 | 210.6 | 251.1 | 309.3 | 462.4 |
| Failed | 30154 | 0.3 | 1.6 | 6.6 | 65.3 |

| Container | CPU avg % | CPU max % | Mem max (MiB) | samples |
|---|---:|---:|---:|---:|
| demo-backend | 47.7 | 153.7 | 129 | 44 |
| gateway | 31.6 | 100.8 | 67 | 44 |
| grafana | 0.9 | 5.1 | 91 | 44 |
| k6-bench | 52.7 | 194.8 | 667 | 43 |
| prometheus | 1.2 | 12.6 | 51 | 44 |

CPU % is relative to one core (100 % = one full core).

Controller (aimd/protect, Prometheus 5 s samples): limit min 8, mean 62.8, max 79; 19 changes between samples, 8 direction reversals.

<details><summary>Timeline (5 s buckets, by completion time)</summary>

| t (s) | completed/s | success/s | goodput/s | timeouts/s | 5xx/s | dropped/s | p95 success (ms) | limit |
|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| 0 | 595 | 254 | 254 | 0 | 341 | 0 | 83 | 19 |
| 5 | 637 | 313 | 313 | 0 | 324 | 0 | 144 | 39 |
| 10 | 635 | 310 | 310 | 0 | 325 | 0 | 202 | 59 |
| 15 | 640 | 305 | 305 | 0 | 335 | 0 | 251 | 78 |
| 20 | 639 | 291 | 291 | 0 | 347 | 0 | 304 | 64 |
| 25 | 641 | 295 | 295 | 0 | 347 | 0 | 322 | 63 |
| 30 | 640 | 311 | 311 | 0 | 329 | 0 | 250 | 71 |
| 35 | 638 | 314 | 314 | 0 | 324 | 0 | 249 | 79 |
| 40 | 641 | 310 | 310 | 0 | 331 | 0 | 250 | 75 |
| 45 | 640 | 310 | 310 | 0 | 330 | 0 | 249 | 71 |
| 50 | 642 | 300 | 300 | 0 | 341 | 0 | 283 | 68 |
| 55 | 642 | 270 | 270 | 0 | 372 | 0 | 319 | 49 |
| 60 | 637 | 313 | 313 | 0 | 325 | 0 | 237 | 67 |
| 65 | 640 | 311 | 311 | 0 | 329 | 0 | 253 | 74 |
| 70 | 638 | 313 | 313 | 0 | 325 | 0 | 249 | 71 |
| 75 | 642 | 311 | 311 | 0 | 330 | 0 | 259 | 77 |
| 80 | 641 | 312 | 312 | 0 | 329 | 0 | 252 | 74 |
| 85 | 637 | 311 | 311 | 0 | 327 | 0 | 245 | 70 |
| 90 | 55 | 35 | 35 | 0 | 21 | 0 | 247 | 79 |

</details>
