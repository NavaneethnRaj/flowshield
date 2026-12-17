## overload

Sustained overload at 2× nominal capacity on /api/slow.

- Schedule: constant 640 req/s for 90s
- Target: `http://demo-backend:8000`
- SLO 500 ms · client timeout 2s · nominal capacity 320 req/s · duration scale 1 · run 92.0 s

| Measure | Count | Avg rate (/s) |
|---|---:|---:|
| Offered (iterations started + dropped) | 57601 | 626.0 |
| Generated requests | 57601 | 626.0 |
| Dropped iterations | 0 | 0.0 |
| Successful | 1134 | 12.3 |
| **Goodput** (successful ≤ SLO) | 262 | **2.8** |
| Successful but > SLO | 872 | 9.5 |
| Failed | 56467 | 613.7 |
| ↳ timeouts | 27740 | 301.5 |
| ↳ 5xx | 28727 | 312.2 |
| ↳ unexpected 4xx | 0 | 0.0 |
| ↳ network errors | 0 | 0.0 |
| Failures produced by FlowShield: rejections (429/503/413…) | 0 | 0.0 |
| Failures produced by FlowShield: upstream errors (502/504) | 0 | 0.0 |

Goodput / offered: **0.5 %**

| Client latency (ms) | n | p50 | p95 | p99 | max |
|---|---:|---:|---:|---:|---:|
| All | 57601 | 400.1 | 2000.8 | 2001.4 | 2039.5 |
| Successful | 1134 | 1070.4 | 1916.4 | 1991.6 | 1999.1 |
| Failed | 56467 | 293.0 | 2000.8 | 2001.5 | 2039.5 |

| Container | CPU avg % | CPU max % | Mem max (MiB) | samples |
|---|---:|---:|---:|---:|
| demo-backend | 82.4 | 171.0 | 128 | 45 |
| gateway | 1.8 | 11.9 | 10 | 45 |
| grafana | 0.9 | 7.6 | 95 | 45 |
| k6-bench | 83.9 | 219.9 | 681 | 44 |
| prometheus | 1.6 | 9.3 | 49 | 45 |

CPU % is relative to one core (100 % = one full core).

<details><summary>Timeline (5 s buckets, by completion time)</summary>

| t (s) | completed/s | success/s | goodput/s | timeouts/s | 5xx/s | dropped/s | p95 success (ms) | limit |
|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| 0 | 363 | 227 | 52 | 137 | 0 | 0 | 1916 |  |
| 5 | 771 | 0 | 0 | 512 | 259 | 0 | – |  |
| 10 | 638 | 0 | 0 | 316 | 323 | 0 | – |  |
| 15 | 652 | 0 | 0 | 303 | 349 | 0 | – |  |
| 20 | 630 | 0 | 0 | 299 | 331 | 0 | – |  |
| 25 | 640 | 0 | 0 | 317 | 323 | 0 | – |  |
| 30 | 637 | 0 | 0 | 315 | 322 | 0 | – |  |
| 35 | 643 | 0 | 0 | 319 | 324 | 0 | – |  |
| 40 | 651 | 0 | 0 | 283 | 368 | 0 | – |  |
| 45 | 647 | 0 | 0 | 298 | 349 | 0 | – |  |
| 50 | 637 | 0 | 0 | 279 | 358 | 0 | – |  |
| 55 | 627 | 0 | 0 | 264 | 363 | 0 | – |  |
| 60 | 655 | 0 | 0 | 298 | 357 | 0 | – |  |
| 65 | 621 | 0 | 0 | 282 | 340 | 0 | – |  |
| 70 | 640 | 0 | 0 | 285 | 355 | 0 | – |  |
| 75 | 662 | 0 | 0 | 316 | 346 | 0 | – |  |
| 80 | 622 | 0 | 0 | 278 | 345 | 0 | – |  |
| 85 | 634 | 0 | 0 | 311 | 323 | 0 | – |  |
| 90 | 148 | 0 | 0 | 138 | 11 | 0 | – |  |

</details>
