## overload

Sustained overload at 2× nominal capacity on /api/slow.

- Schedule: constant 640 req/s for 90s
- Target: `http://gateway:8080`
- SLO 500 ms · client timeout 2s · nominal capacity 320 req/s · duration scale 1 · run 92.0 s

| Measure | Count | Avg rate (/s) |
|---|---:|---:|
| Offered (iterations started + dropped) | 57601 | 626.0 |
| Generated requests | 57601 | 626.0 |
| Dropped iterations | 0 | 0.0 |
| Successful | 1125 | 12.2 |
| **Goodput** (successful ≤ SLO) | 272 | **3.0** |
| Successful but > SLO | 853 | 9.3 |
| Failed | 56476 | 613.8 |
| ↳ timeouts | 26356 | 286.5 |
| ↳ 5xx | 30120 | 327.4 |
| ↳ unexpected 4xx | 0 | 0.0 |
| ↳ network errors | 0 | 0.0 |
| Failures produced by FlowShield: rejections (429/503/413…) | 0 | 0.0 |
| Failures produced by FlowShield: upstream errors (502/504) | 0 | 0.0 |

Goodput / offered: **0.5 %**

| Client latency (ms) | n | p50 | p95 | p99 | max |
|---|---:|---:|---:|---:|---:|
| All | 57601 | 694.0 | 2000.8 | 2002.0 | 2020.5 |
| Successful | 1125 | 996.7 | 1905.1 | 1982.1 | 1988.2 |
| Failed | 56476 | 644.7 | 2000.9 | 2002.0 | 2020.5 |

| Container | CPU avg % | CPU max % | Mem max (MiB) | samples |
|---|---:|---:|---:|---:|
| demo-backend | 88.9 | 202.8 | 141 | 45 |
| gateway | 83.4 | 204.7 | 131 | 45 |
| grafana | 1.0 | 10.8 | 91 | 45 |
| k6-bench | 61.6 | 172.1 | 689 | 44 |
| prometheus | 1.5 | 12.2 | 45 | 45 |

CPU % is relative to one core (100 % = one full core).

<details><summary>Timeline (5 s buckets, by completion time)</summary>

| t (s) | completed/s | success/s | goodput/s | timeouts/s | 5xx/s | dropped/s | p95 success (ms) |
|---:|---:|---:|---:|---:|---:|---:|---:|
| 0 | 360 | 225 | 54 | 135 | 0 | 0 | 1905 |
| 5 | 782 | 0 | 0 | 517 | 265 | 0 | – |
| 10 | 628 | 0 | 0 | 290 | 339 | 0 | – |
| 15 | 642 | 0 | 0 | 283 | 358 | 0 | – |
| 20 | 647 | 0 | 0 | 309 | 338 | 0 | – |
| 25 | 639 | 0 | 0 | 289 | 350 | 0 | – |
| 30 | 643 | 0 | 0 | 294 | 349 | 0 | – |
| 35 | 637 | 0 | 0 | 300 | 336 | 0 | – |
| 40 | 636 | 0 | 0 | 286 | 350 | 0 | – |
| 45 | 585 | 0 | 0 | 322 | 263 | 0 | – |
| 50 | 690 | 0 | 0 | 193 | 497 | 0 | – |
| 55 | 637 | 0 | 0 | 249 | 388 | 0 | – |
| 60 | 622 | 0 | 0 | 262 | 360 | 0 | – |
| 65 | 661 | 0 | 0 | 260 | 401 | 0 | – |
| 70 | 649 | 0 | 0 | 292 | 357 | 0 | – |
| 75 | 628 | 0 | 0 | 291 | 338 | 0 | – |
| 80 | 669 | 0 | 0 | 292 | 377 | 0 | – |
| 85 | 618 | 0 | 0 | 273 | 345 | 0 | – |
| 90 | 146 | 0 | 0 | 133 | 13 | 0 | – |

</details>
