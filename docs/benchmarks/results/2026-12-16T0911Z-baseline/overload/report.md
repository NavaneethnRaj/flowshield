## overload

Sustained overload at 2× nominal capacity on /api/slow.

- Schedule: constant 640 req/s for 90s
- SLO 500 ms · client timeout 2s · nominal capacity 320 req/s · duration scale 1 · run 92.0 s

| Measure | Count | Avg rate (/s) |
|---|---:|---:|
| Offered (iterations started + dropped) | 57601 | 626.1 |
| Generated requests | 57601 | 626.1 |
| Dropped iterations | 0 | 0.0 |
| Successful | 1193 | 13.0 |
| **Goodput** (successful ≤ SLO) | 274 | **3.0** |
| Successful but > SLO | 919 | 10.0 |
| Failed | 56408 | 613.1 |
| ↳ timeouts | 27321 | 297.0 |
| ↳ 5xx | 29087 | 316.2 |
| ↳ unexpected 4xx | 0 | 0.0 |
| ↳ network errors | 0 | 0.0 |

Goodput / offered: **0.5 %**

| Client latency (ms) | n | p50 | p95 | p99 | max |
|---|---:|---:|---:|---:|---:|
| All | 57601 | 927.8 | 2000.9 | 2003.4 | 2298.3 |
| Successful | 1193 | 1028.4 | 1908.2 | 1985.4 | 1989.6 |
| Failed | 56408 | 793.6 | 2000.9 | 2003.7 | 2298.3 |

| Container | CPU avg % | CPU max % | Mem max (MiB) | samples |
|---|---:|---:|---:|---:|
| demo-backend | 74.7 | 189.3 | 135 | 45 |
| grafana | 1.2 | 9.3 | 93 | 45 |
| k6-bench | 80.3 | 334.7 | 674 | 44 |
| prometheus | 1.2 | 11.3 | 49 | 45 |

CPU % is relative to one core (100 % = one full core).

<details><summary>Timeline (5 s buckets, by completion time)</summary>

| t (s) | completed/s | success/s | goodput/s | timeouts/s | 5xx/s | dropped/s | p95 success (ms) |
|---:|---:|---:|---:|---:|---:|---:|---:|
| 0 | 373 | 239 | 55 | 134 | 0 | 0 | 1908 |
| 5 | 771 | 0 | 0 | 512 | 259 | 0 | – |
| 10 | 638 | 0 | 0 | 316 | 322 | 0 | – |
| 15 | 681 | 0 | 0 | 317 | 364 | 0 | – |
| 20 | 608 | 0 | 0 | 266 | 342 | 0 | – |
| 25 | 643 | 0 | 0 | 295 | 349 | 0 | – |
| 30 | 622 | 0 | 0 | 260 | 362 | 0 | – |
| 35 | 646 | 0 | 0 | 259 | 387 | 0 | – |
| 40 | 641 | 0 | 0 | 316 | 325 | 0 | – |
| 45 | 557 | 0 | 0 | 314 | 243 | 0 | – |
| 50 | 736 | 0 | 0 | 199 | 537 | 0 | – |
| 55 | 633 | 0 | 0 | 286 | 347 | 0 | – |
| 60 | 633 | 0 | 0 | 302 | 331 | 0 | – |
| 65 | 640 | 0 | 0 | 315 | 325 | 0 | – |
| 70 | 640 | 0 | 0 | 319 | 321 | 0 | – |
| 75 | 641 | 0 | 0 | 319 | 322 | 0 | – |
| 80 | 646 | 0 | 0 | 292 | 353 | 0 | – |
| 85 | 634 | 0 | 0 | 310 | 324 | 0 | – |
| 90 | 138 | 0 | 0 | 133 | 6 | 0 | – |

</details>
