## overload

Sustained overload at 2× nominal capacity on /api/slow.

- Schedule: constant 640 req/s for 90s
- SLO 500 ms · client timeout 2s · nominal capacity 320 req/s · duration scale 1 · run 92.0 s

| Measure | Count | Avg rate (/s) |
|---|---:|---:|
| Offered (iterations started + dropped) | 57601 | 626.2 |
| Generated requests | 57601 | 626.2 |
| Dropped iterations | 0 | 0.0 |
| Successful | 1148 | 12.5 |
| **Goodput** (successful ≤ SLO) | 272 | **3.0** |
| Successful but > SLO | 876 | 9.5 |
| Failed | 56453 | 613.7 |
| ↳ timeouts | 26900 | 292.4 |
| ↳ 5xx | 29553 | 321.3 |
| ↳ unexpected 4xx | 0 | 0.0 |
| ↳ network errors | 0 | 0.0 |

Goodput / offered: **0.5 %**

| Client latency (ms) | n | p50 | p95 | p99 | max |
|---|---:|---:|---:|---:|---:|
| All | 57601 | 1016.2 | 2000.9 | 2002.1 | 2060.8 |
| Successful | 1148 | 975.2 | 1903.1 | 1978.3 | 1999.6 |
| Failed | 56453 | 1039.8 | 2000.9 | 2002.2 | 2060.8 |

| Container | CPU avg % | CPU max % | Mem max (MiB) | samples |
|---|---:|---:|---:|---:|
| demo-backend | 78.6 | 163.7 | 136 | 45 |
| grafana | 1.3 | 14.7 | 93 | 45 |
| k6-bench | 83.5 | 235.3 | 680 | 44 |
| prometheus | 1.2 | 13.1 | 46 | 45 |

CPU % is relative to one core (100 % = one full core).

<details><summary>Timeline (5 s buckets, by completion time)</summary>

| t (s) | completed/s | success/s | goodput/s | timeouts/s | 5xx/s | dropped/s | p95 success (ms) |
|---:|---:|---:|---:|---:|---:|---:|---:|
| 0 | 363 | 230 | 54 | 133 | 0 | 0 | 1903 |
| 5 | 771 | 0 | 0 | 521 | 250 | 0 | – |
| 10 | 639 | 0 | 0 | 316 | 324 | 0 | – |
| 15 | 639 | 0 | 0 | 314 | 324 | 0 | – |
| 20 | 640 | 0 | 0 | 317 | 322 | 0 | – |
| 25 | 642 | 0 | 0 | 318 | 324 | 0 | – |
| 30 | 639 | 0 | 0 | 317 | 322 | 0 | – |
| 35 | 656 | 0 | 0 | 317 | 340 | 0 | – |
| 40 | 616 | 0 | 0 | 290 | 326 | 0 | – |
| 45 | 630 | 0 | 0 | 265 | 365 | 0 | – |
| 50 | 658 | 0 | 0 | 281 | 377 | 0 | – |
| 55 | 652 | 0 | 0 | 294 | 358 | 0 | – |
| 60 | 641 | 0 | 0 | 296 | 345 | 0 | – |
| 65 | 626 | 0 | 0 | 287 | 339 | 0 | – |
| 70 | 640 | 0 | 0 | 318 | 322 | 0 | – |
| 75 | 651 | 0 | 0 | 302 | 350 | 0 | – |
| 80 | 660 | 0 | 0 | 168 | 492 | 0 | – |
| 85 | 651 | 0 | 0 | 232 | 419 | 0 | – |
| 90 | 106 | 0 | 0 | 94 | 12 | 0 | – |

</details>
