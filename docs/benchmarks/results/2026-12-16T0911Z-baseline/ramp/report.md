## ramp

Gradually increasing traffic from 0.25× to 2× nominal capacity on /api/slow.

- Schedule: ramp 80→640 req/s over 120s, hold 15s
- SLO 500 ms · client timeout 2s · nominal capacity 320 req/s · duration scale 1 · run 137.0 s

| Measure | Count | Avg rate (/s) |
|---|---:|---:|
| Offered (iterations started + dropped) | 52787 | 385.3 |
| Generated requests | 52787 | 385.3 |
| Dropped iterations | 0 | 0.0 |
| Successful | 15248 | 111.3 |
| **Goodput** (successful ≤ SLO) | 12485 | **91.1** |
| Successful but > SLO | 2763 | 20.2 |
| Failed | 37539 | 274.0 |
| ↳ timeouts | 22365 | 163.2 |
| ↳ 5xx | 15174 | 110.8 |
| ↳ unexpected 4xx | 0 | 0.0 |
| ↳ network errors | 0 | 0.0 |

Goodput / offered: **23.7 %**

| Client latency (ms) | n | p50 | p95 | p99 | max |
|---|---:|---:|---:|---:|---:|
| All | 52787 | 263.4 | 2000.8 | 2001.2 | 2073.5 |
| Successful | 15248 | 51.3 | 1533.7 | 1893.5 | 2000.8 |
| Failed | 37539 | 1998.8 | 2000.9 | 2001.4 | 2073.5 |

| Container | CPU avg % | CPU max % | Mem max (MiB) | samples |
|---|---:|---:|---:|---:|
| demo-backend | 50.8 | 166.5 | 126 | 64 |
| grafana | 1.2 | 9.4 | 99 | 64 |
| k6-bench | 49.7 | 211.1 | 662 | 63 |
| prometheus | 1.1 | 12.5 | 44 | 64 |

CPU % is relative to one core (100 % = one full core).

<details><summary>Timeline (5 s buckets, by completion time)</summary>

| t (s) | completed/s | success/s | goodput/s | timeouts/s | 5xx/s | dropped/s | p95 success (ms) |
|---:|---:|---:|---:|---:|---:|---:|---:|
| 0 | 81 | 81 | 81 | 0 | 0 | 0 | 52 |
| 5 | 113 | 113 | 113 | 0 | 0 | 0 | 52 |
| 10 | 136 | 136 | 136 | 0 | 0 | 0 | 52 |
| 15 | 159 | 159 | 159 | 0 | 0 | 0 | 52 |
| 20 | 183 | 183 | 183 | 0 | 0 | 0 | 52 |
| 25 | 206 | 206 | 206 | 0 | 0 | 0 | 52 |
| 30 | 229 | 229 | 229 | 0 | 0 | 0 | 52 |
| 35 | 253 | 253 | 253 | 0 | 0 | 0 | 52 |
| 40 | 276 | 276 | 276 | 0 | 0 | 0 | 52 |
| 45 | 299 | 299 | 299 | 0 | 0 | 0 | 52 |
| 50 | 314 | 314 | 314 | 0 | 0 | 0 | 151 |
| 55 | 312 | 312 | 247 | 0 | 0 | 0 | 601 |
| 60 | 305 | 305 | 0 | 0 | 0 | 0 | 1406 |
| 65 | 344 | 183 | 0 | 161 | 0 | 0 | 1971 |
| 70 | 407 | 0 | 0 | 407 | 0 | 0 | – |
| 75 | 485 | 0 | 0 | 424 | 61 | 0 | – |
| 80 | 476 | 0 | 0 | 290 | 187 | 0 | – |
| 85 | 469 | 0 | 0 | 299 | 169 | 0 | – |
| 90 | 511 | 0 | 0 | 318 | 192 | 0 | – |
| 95 | 539 | 0 | 0 | 316 | 223 | 0 | – |
| 100 | 549 | 0 | 0 | 276 | 273 | 0 | – |
| 105 | 579 | 0 | 0 | 318 | 262 | 0 | – |
| 110 | 603 | 0 | 0 | 315 | 287 | 0 | – |
| 115 | 658 | 0 | 0 | 308 | 350 | 0 | – |
| 120 | 610 | 0 | 0 | 286 | 324 | 0 | – |
| 125 | 645 | 0 | 0 | 289 | 356 | 0 | – |
| 130 | 635 | 0 | 0 | 312 | 323 | 0 | – |
| 135 | 181 | 0 | 0 | 154 | 27 | 0 | – |

</details>
