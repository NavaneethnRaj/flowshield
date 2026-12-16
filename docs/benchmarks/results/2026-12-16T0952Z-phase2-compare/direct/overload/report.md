## overload

Sustained overload at 2× nominal capacity on /api/slow.

- Schedule: constant 640 req/s for 90s
- Target: `http://demo-backend:8000`
- SLO 500 ms · client timeout 2s · nominal capacity 320 req/s · duration scale 1 · run 92.0 s

| Measure | Count | Avg rate (/s) |
|---|---:|---:|
| Offered (iterations started + dropped) | 57601 | 626.1 |
| Generated requests | 57601 | 626.1 |
| Dropped iterations | 0 | 0.0 |
| Successful | 1130 | 12.3 |
| **Goodput** (successful ≤ SLO) | 256 | **2.8** |
| Successful but > SLO | 874 | 9.5 |
| Failed | 56471 | 613.8 |
| ↳ timeouts | 27301 | 296.7 |
| ↳ 5xx | 29170 | 317.1 |
| ↳ unexpected 4xx | 0 | 0.0 |
| ↳ network errors | 0 | 0.0 |
| Failures produced by FlowShield: rejections (429/503/413…) | 0 | 0.0 |
| Failures produced by FlowShield: upstream errors (502/504) | 0 | 0.0 |

Goodput / offered: **0.4 %**

| Client latency (ms) | n | p50 | p95 | p99 | max |
|---|---:|---:|---:|---:|---:|
| All | 57601 | 840.7 | 2000.9 | 2003.4 | 2063.5 |
| Successful | 1130 | 1018.2 | 1900.0 | 1978.1 | 2000.1 |
| Failed | 56471 | 765.0 | 2000.9 | 2003.5 | 2063.5 |

| Container | CPU avg % | CPU max % | Mem max (MiB) | samples |
|---|---:|---:|---:|---:|
| demo-backend | 82.3 | 184.2 | 139 | 45 |
| gateway | 1.6 | 11.6 | 12 | 45 |
| grafana | 1.1 | 8.2 | 91 | 45 |
| k6-bench | 89.5 | 350.8 | 686 | 44 |
| prometheus | 1.0 | 13.9 | 45 | 45 |

CPU % is relative to one core (100 % = one full core).

<details><summary>Timeline (5 s buckets, by completion time)</summary>

| t (s) | completed/s | success/s | goodput/s | timeouts/s | 5xx/s | dropped/s | p95 success (ms) |
|---:|---:|---:|---:|---:|---:|---:|---:|
| 0 | 273 | 226 | 51 | 47 | 0 | 0 | 1900 |
| 5 | 774 | 0 | 0 | 558 | 217 | 0 | – |
| 10 | 634 | 0 | 0 | 311 | 324 | 0 | – |
| 15 | 640 | 0 | 0 | 318 | 322 | 0 | – |
| 20 | 639 | 0 | 0 | 281 | 359 | 0 | – |
| 25 | 642 | 0 | 0 | 318 | 323 | 0 | – |
| 30 | 639 | 0 | 0 | 316 | 323 | 0 | – |
| 35 | 640 | 0 | 0 | 318 | 322 | 0 | – |
| 40 | 600 | 0 | 0 | 314 | 287 | 0 | – |
| 45 | 684 | 0 | 0 | 214 | 469 | 0 | – |
| 50 | 664 | 0 | 0 | 279 | 386 | 0 | – |
| 55 | 616 | 0 | 0 | 265 | 351 | 0 | – |
| 60 | 654 | 0 | 0 | 289 | 365 | 0 | – |
| 65 | 634 | 0 | 0 | 288 | 345 | 0 | – |
| 70 | 620 | 0 | 0 | 304 | 316 | 0 | – |
| 75 | 670 | 0 | 0 | 281 | 389 | 0 | – |
| 80 | 623 | 0 | 0 | 265 | 358 | 0 | – |
| 85 | 634 | 0 | 0 | 311 | 323 | 0 | – |
| 90 | 239 | 0 | 0 | 182 | 57 | 0 | – |

</details>
