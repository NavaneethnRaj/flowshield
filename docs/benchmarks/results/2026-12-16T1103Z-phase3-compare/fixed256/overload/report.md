## overload

Sustained overload at 2× nominal capacity on /api/slow.

- Schedule: constant 640 req/s for 90s
- Target: `http://gateway:8080`
- SLO 500 ms · client timeout 2s · nominal capacity 320 req/s · duration scale 1 · run 90.8 s

| Measure | Count | Avg rate (/s) |
|---|---:|---:|
| Offered (iterations started + dropped) | 57601 | 634.4 |
| Generated requests | 57601 | 634.4 |
| Dropped iterations | 0 | 0.0 |
| Successful | 28374 | 312.5 |
| **Goodput** (successful ≤ SLO) | 263 | **2.9** |
| Successful but > SLO | 28111 | 309.6 |
| Failed | 29227 | 321.9 |
| ↳ timeouts | 0 | 0.0 |
| ↳ 5xx | 29227 | 321.9 |
| ↳ unexpected 4xx | 0 | 0.0 |
| ↳ network errors | 0 | 0.0 |
| Failures produced by FlowShield: rejections (429/503/413…) | 29227 | 321.9 |
| Failures produced by FlowShield: upstream errors (502/504) | 0 | 0.0 |

Goodput / offered: **0.5 %**

| Client latency (ms) | n | p50 | p95 | p99 | max |
|---|---:|---:|---:|---:|---:|
| All | 57601 | 0.5 | 821.2 | 827.7 | 841.5 |
| Successful | 28374 | 811.6 | 824.4 | 830.1 | 841.5 |
| Failed | 29227 | 0.2 | 0.4 | 0.6 | 4.3 |

| Container | CPU avg % | CPU max % | Mem max (MiB) | samples |
|---|---:|---:|---:|---:|
| demo-backend | 34.8 | 96.1 | 126 | 45 |
| gateway | 19.3 | 40.4 | 78 | 45 |
| grafana | 0.9 | 6.1 | 97 | 45 |
| k6-bench | 32.2 | 100.4 | 673 | 44 |
| prometheus | 0.8 | 5.2 | 50 | 45 |

CPU % is relative to one core (100 % = one full core).

Controller (fixed/protect, Prometheus 5 s samples): limit min 256, mean 256.0, max 256; 0 changes between samples, 0 direction reversals.

<details><summary>Timeline (5 s buckets, by completion time)</summary>

| t (s) | completed/s | success/s | goodput/s | timeouts/s | 5xx/s | dropped/s | p95 success (ms) | limit |
|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| 0 | 480 | 255 | 53 | 0 | 226 | 0 | 819 | 256 |
| 5 | 640 | 313 | 0 | 0 | 327 | 0 | 822 | 256 |
| 10 | 640 | 314 | 0 | 0 | 326 | 0 | 820 | 256 |
| 15 | 640 | 313 | 0 | 0 | 327 | 0 | 821 | 256 |
| 20 | 641 | 315 | 0 | 0 | 327 | 0 | 822 | 256 |
| 25 | 641 | 311 | 0 | 0 | 330 | 0 | 827 | 256 |
| 30 | 638 | 312 | 0 | 0 | 326 | 0 | 822 | 256 |
| 35 | 640 | 313 | 0 | 0 | 326 | 0 | 820 | 256 |
| 40 | 640 | 312 | 0 | 0 | 328 | 0 | 823 | 256 |
| 45 | 640 | 314 | 0 | 0 | 326 | 0 | 823 | 256 |
| 50 | 640 | 312 | 0 | 0 | 328 | 0 | 829 | 256 |
| 55 | 640 | 312 | 0 | 0 | 328 | 0 | 827 | 256 |
| 60 | 642 | 315 | 0 | 0 | 327 | 0 | 823 | 256 |
| 65 | 638 | 309 | 0 | 0 | 329 | 0 | 827 | 256 |
| 70 | 640 | 314 | 0 | 0 | 326 | 0 | 824 | 256 |
| 75 | 641 | 311 | 0 | 0 | 329 | 0 | 833 | 256 |
| 80 | 639 | 313 | 0 | 0 | 327 | 0 | 818 | 256 |
| 85 | 641 | 314 | 0 | 0 | 327 | 0 | 822 | 256 |
| 90 | 160 | 104 | 0 | 0 | 56 | 0 | 822 | 256 |

</details>
