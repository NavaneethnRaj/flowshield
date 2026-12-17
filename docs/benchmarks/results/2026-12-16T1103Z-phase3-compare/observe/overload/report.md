## overload

Sustained overload at 2× nominal capacity on /api/slow.

- Schedule: constant 640 req/s for 90s
- Target: `http://gateway:8080`
- SLO 500 ms · client timeout 2s · nominal capacity 320 req/s · duration scale 1 · run 90.8 s

| Measure | Count | Avg rate (/s) |
|---|---:|---:|
| Offered (iterations started + dropped) | 57600 | 634.3 |
| Generated requests | 57600 | 634.3 |
| Dropped iterations | 0 | 0.0 |
| Successful | 28349 | 312.2 |
| **Goodput** (successful ≤ SLO) | 274 | **3.0** |
| Successful but > SLO | 28075 | 309.2 |
| Failed | 29251 | 322.1 |
| ↳ timeouts | 0 | 0.0 |
| ↳ 5xx | 29251 | 322.1 |
| ↳ unexpected 4xx | 0 | 0.0 |
| ↳ network errors | 0 | 0.0 |
| Failures produced by FlowShield: rejections (429/503/413…) | 29251 | 322.1 |
| Failures produced by FlowShield: upstream errors (502/504) | 0 | 0.0 |

Goodput / offered: **0.5 %**

| Client latency (ms) | n | p50 | p95 | p99 | max |
|---|---:|---:|---:|---:|---:|
| All | 57600 | 0.4 | 821.6 | 828.2 | 841.7 |
| Successful | 28349 | 811.6 | 825.0 | 830.2 | 841.7 |
| Failed | 29251 | 0.2 | 0.3 | 0.5 | 13.7 |

| Container | CPU avg % | CPU max % | Mem max (MiB) | samples |
|---|---:|---:|---:|---:|
| demo-backend | 31.9 | 78.1 | 126 | 45 |
| gateway | 17.5 | 39.6 | 76 | 45 |
| grafana | 0.7 | 4.7 | 94 | 45 |
| k6-bench | 30.7 | 95.1 | 688 | 44 |
| prometheus | 0.7 | 4.7 | 53 | 45 |

CPU % is relative to one core (100 % = one full core).

Controller (gradient/observe, Prometheus 5 s samples): limit min 2, mean 2.5, max 8; 2 changes between samples, 0 direction reversals.

<details><summary>Timeline (5 s buckets, by completion time)</summary>

| t (s) | completed/s | success/s | goodput/s | timeouts/s | 5xx/s | dropped/s | p95 success (ms) | limit |
|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| 0 | 575 | 302 | 55 | 0 | 273 | 0 | 827 | 5 |
| 5 | 640 | 311 | 0 | 0 | 329 | 0 | 830 | 2 |
| 10 | 640 | 312 | 0 | 0 | 328 | 0 | 821 | 2 |
| 15 | 641 | 315 | 0 | 0 | 326 | 0 | 822 | 2 |
| 20 | 641 | 312 | 0 | 0 | 328 | 0 | 826 | 2 |
| 25 | 639 | 309 | 0 | 0 | 330 | 0 | 829 | 2 |
| 30 | 640 | 311 | 0 | 0 | 329 | 0 | 827 | 2 |
| 35 | 642 | 314 | 0 | 0 | 328 | 0 | 821 | 2 |
| 40 | 638 | 312 | 0 | 0 | 326 | 0 | 823 | 2 |
| 45 | 640 | 312 | 0 | 0 | 328 | 0 | 821 | 2 |
| 50 | 642 | 314 | 0 | 0 | 328 | 0 | 824 | 2 |
| 55 | 640 | 312 | 0 | 0 | 328 | 0 | 828 | 2 |
| 60 | 639 | 310 | 0 | 0 | 328 | 0 | 824 | 2 |
| 65 | 640 | 313 | 0 | 0 | 327 | 0 | 819 | 2 |
| 70 | 640 | 315 | 0 | 0 | 325 | 0 | 820 | 2 |
| 75 | 640 | 312 | 0 | 0 | 328 | 0 | 822 | 2 |
| 80 | 641 | 315 | 0 | 0 | 326 | 0 | 818 | 2 |
| 85 | 639 | 310 | 0 | 0 | 329 | 0 | 830 | 2 |
| 90 | 65 | 59 | 0 | 0 | 7 | 0 | 813 | 2 |

</details>
