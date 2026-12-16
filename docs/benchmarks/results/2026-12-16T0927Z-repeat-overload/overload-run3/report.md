## overload

Sustained overload at 2× nominal capacity on /api/slow.

- Schedule: constant 640 req/s for 90s
- SLO 500 ms · client timeout 2s · nominal capacity 320 req/s · duration scale 1 · run 92.0 s

| Measure | Count | Avg rate (/s) |
|---|---:|---:|
| Offered (iterations started + dropped) | 57601 | 626.1 |
| Generated requests | 57601 | 626.1 |
| Dropped iterations | 0 | 0.0 |
| Successful | 1116 | 12.1 |
| **Goodput** (successful ≤ SLO) | 272 | **3.0** |
| Successful but > SLO | 844 | 9.2 |
| Failed | 56485 | 614.0 |
| ↳ timeouts | 27570 | 299.7 |
| ↳ 5xx | 28915 | 314.3 |
| ↳ unexpected 4xx | 0 | 0.0 |
| ↳ network errors | 0 | 0.0 |

Goodput / offered: **0.5 %**

| Client latency (ms) | n | p50 | p95 | p99 | max |
|---|---:|---:|---:|---:|---:|
| All | 57601 | 402.7 | 2000.8 | 2001.6 | 2028.6 |
| Successful | 1116 | 1067.8 | 1912.4 | 1977.8 | 2000.1 |
| Failed | 56485 | 287.0 | 2000.9 | 2001.7 | 2028.6 |

| Container | CPU avg % | CPU max % | Mem max (MiB) | samples |
|---|---:|---:|---:|---:|
| demo-backend | 79.4 | 170.4 | 136 | 45 |
| grafana | 1.1 | 6.6 | 93 | 45 |
| k6-bench | 81.2 | 288.4 | 674 | 44 |
| prometheus | 1.2 | 12.3 | 46 | 45 |

CPU % is relative to one core (100 % = one full core).

<details><summary>Timeline (5 s buckets, by completion time)</summary>

| t (s) | completed/s | success/s | goodput/s | timeouts/s | 5xx/s | dropped/s | p95 success (ms) |
|---:|---:|---:|---:|---:|---:|---:|---:|
| 0 | 309 | 223 | 54 | 86 | 0 | 0 | 1912 |
| 5 | 779 | 0 | 0 | 538 | 242 | 0 | – |
| 10 | 630 | 0 | 0 | 309 | 321 | 0 | – |
| 15 | 640 | 0 | 0 | 317 | 323 | 0 | – |
| 20 | 641 | 0 | 0 | 317 | 324 | 0 | – |
| 25 | 640 | 0 | 0 | 317 | 323 | 0 | – |
| 30 | 638 | 0 | 0 | 316 | 322 | 0 | – |
| 35 | 630 | 0 | 0 | 319 | 311 | 0 | – |
| 40 | 659 | 0 | 0 | 276 | 383 | 0 | – |
| 45 | 647 | 0 | 0 | 290 | 357 | 0 | – |
| 50 | 630 | 0 | 0 | 279 | 352 | 0 | – |
| 55 | 639 | 0 | 0 | 276 | 364 | 0 | – |
| 60 | 642 | 0 | 0 | 287 | 355 | 0 | – |
| 65 | 623 | 0 | 0 | 290 | 333 | 0 | – |
| 70 | 644 | 0 | 0 | 284 | 360 | 0 | – |
| 75 | 646 | 0 | 0 | 286 | 360 | 0 | – |
| 80 | 639 | 0 | 0 | 290 | 349 | 0 | – |
| 85 | 670 | 0 | 0 | 303 | 367 | 0 | – |
| 90 | 172 | 0 | 0 | 135 | 37 | 0 | – |

</details>
