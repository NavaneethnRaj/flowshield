## overload

Sustained overload at 2× nominal capacity on /api/slow.

- Schedule: constant 640 req/s for 90s
- SLO 500 ms · client timeout 2s · nominal capacity 320 req/s · duration scale 1 · run 92.0 s

| Measure | Count | Avg rate (/s) |
|---|---:|---:|
| Offered (iterations started + dropped) | 57601 | 626.1 |
| Generated requests | 57601 | 626.1 |
| Dropped iterations | 0 | 0.0 |
| Successful | 1142 | 12.4 |
| **Goodput** (successful ≤ SLO) | 265 | **2.9** |
| Successful but > SLO | 877 | 9.5 |
| Failed | 56459 | 613.6 |
| ↳ timeouts | 27559 | 299.5 |
| ↳ 5xx | 28900 | 314.1 |
| ↳ unexpected 4xx | 0 | 0.0 |
| ↳ network errors | 0 | 0.0 |

Goodput / offered: **0.5 %**

| Client latency (ms) | n | p50 | p95 | p99 | max |
|---|---:|---:|---:|---:|---:|
| All | 57601 | 492.9 | 2000.8 | 2002.0 | 2074.2 |
| Successful | 1142 | 1047.8 | 1905.0 | 1981.1 | 2000.0 |
| Failed | 56459 | 355.5 | 2000.9 | 2002.1 | 2074.2 |

| Container | CPU avg % | CPU max % | Mem max (MiB) | samples |
|---|---:|---:|---:|---:|
| demo-backend | 81.6 | 198.1 | 136 | 45 |
| grafana | 1.3 | 9.8 | 97 | 45 |
| k6-bench | 90.7 | 320.3 | 686 | 44 |
| prometheus | 1.6 | 10.0 | 46 | 45 |

CPU % is relative to one core (100 % = one full core).

<details><summary>Timeline (5 s buckets, by completion time)</summary>

| t (s) | completed/s | success/s | goodput/s | timeouts/s | 5xx/s | dropped/s | p95 success (ms) |
|---:|---:|---:|---:|---:|---:|---:|---:|
| 0 | 345 | 228 | 53 | 117 | 0 | 0 | 1905 |
| 5 | 775 | 0 | 0 | 523 | 252 | 0 | – |
| 10 | 634 | 0 | 0 | 304 | 330 | 0 | – |
| 15 | 645 | 0 | 0 | 304 | 341 | 0 | – |
| 20 | 635 | 0 | 0 | 311 | 324 | 0 | – |
| 25 | 642 | 0 | 0 | 318 | 324 | 0 | – |
| 30 | 639 | 0 | 0 | 316 | 323 | 0 | – |
| 35 | 640 | 0 | 0 | 316 | 324 | 0 | – |
| 40 | 673 | 0 | 0 | 305 | 368 | 0 | – |
| 45 | 633 | 0 | 0 | 269 | 365 | 0 | – |
| 50 | 628 | 0 | 0 | 257 | 372 | 0 | – |
| 55 | 638 | 0 | 0 | 237 | 402 | 0 | – |
| 60 | 639 | 0 | 0 | 285 | 354 | 0 | – |
| 65 | 632 | 0 | 0 | 271 | 361 | 0 | – |
| 70 | 637 | 0 | 0 | 314 | 323 | 0 | – |
| 75 | 639 | 0 | 0 | 317 | 322 | 0 | – |
| 80 | 656 | 0 | 0 | 301 | 355 | 0 | – |
| 85 | 622 | 0 | 0 | 301 | 321 | 0 | – |
| 90 | 167 | 0 | 0 | 147 | 20 | 0 | – |

</details>
