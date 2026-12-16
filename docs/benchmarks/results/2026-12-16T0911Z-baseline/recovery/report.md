## recovery

Failure and recovery: 30 s full unavailability, then 30 s resource exhaustion (75 % of workers lost), under steady 0.5× load.

- Schedule: constant 160 req/s for 180s; unavailable t=30–60s; workers×0.25 t=90–120s
- SLO 500 ms · client timeout 2s · nominal capacity 320 req/s · duration scale 1 · run 180.1 s

| Measure | Count | Avg rate (/s) |
|---|---:|---:|
| Offered (iterations started + dropped) | 28803 | 160.0 |
| Generated requests | 28801 | 160.0 |
| Dropped iterations | 0 | 0.0 |
| Successful | 18091 | 100.5 |
| **Goodput** (successful ≤ SLO) | 17367 | **96.5** |
| Successful but > SLO | 724 | 4.0 |
| Failed | 10710 | 59.5 |
| ↳ timeouts | 5434 | 30.2 |
| ↳ 5xx | 5276 | 29.3 |
| ↳ unexpected 4xx | 0 | 0.0 |
| ↳ network errors | 0 | 0.0 |

Goodput / offered: **60.3 %**

| Client latency (ms) | n | p50 | p95 | p99 | max |
|---|---:|---:|---:|---:|---:|
| All | 28801 | 51.2 | 2000.5 | 2001.0 | 2028.8 |
| Successful | 18091 | 51.2 | 127.1 | 1628.4 | 1996.1 |
| Failed | 10710 | 1998.1 | 2000.8 | 2001.6 | 2028.8 |

| Container | CPU avg % | CPU max % | Mem max (MiB) | samples |
|---|---:|---:|---:|---:|
| demo-backend | 29.7 | 110.8 | 133 | 88 |
| grafana | 0.8 | 9.6 | 93 | 88 |
| k6-bench | 15.3 | 109.0 | 196 | 87 |
| prometheus | 1.0 | 10.7 | 49 | 88 |

CPU % is relative to one core (100 % = one full core).

<details><summary>Timeline (5 s buckets, by completion time)</summary>

| t (s) | completed/s | success/s | goodput/s | timeouts/s | 5xx/s | dropped/s | p95 success (ms) |
|---:|---:|---:|---:|---:|---:|---:|---:|
| 0 | 127 | 127 | 127 | 0 | 0 | 0 | 53 |
| 5 | 160 | 160 | 160 | 0 | 0 | 0 | 52 |
| 10 | 160 | 160 | 160 | 0 | 0 | 0 | 52 |
| 15 | 160 | 160 | 160 | 0 | 0 | 0 | 52 |
| 20 | 160 | 160 | 160 | 0 | 0 | 0 | 53 |
| 25 | 160 | 160 | 160 | 0 | 0 | 0 | 53 |
| 30 | 162 | 33 | 33 | 0 | 129 | 0 | 53 |
| 35 | 160 | 0 | 0 | 0 | 160 | 0 | – |
| 40 | 160 | 0 | 0 | 0 | 160 | 0 | – |
| 45 | 160 | 0 | 0 | 0 | 160 | 0 | – |
| 50 | 160 | 0 | 0 | 0 | 160 | 0 | – |
| 55 | 160 | 0 | 0 | 0 | 160 | 0 | – |
| 60 | 158 | 127 | 127 | 0 | 31 | 0 | 53 |
| 65 | 160 | 160 | 160 | 0 | 0 | 0 | 53 |
| 70 | 160 | 160 | 160 | 0 | 0 | 0 | 53 |
| 75 | 160 | 160 | 160 | 0 | 0 | 0 | 53 |
| 80 | 160 | 160 | 160 | 0 | 0 | 0 | 53 |
| 85 | 160 | 160 | 160 | 0 | 0 | 0 | 53 |
| 90 | 98 | 94 | 46 | 4 | 0 | 0 | 1863 |
| 95 | 160 | 0 | 0 | 160 | 0 | 0 | – |
| 100 | 160 | 0 | 0 | 160 | 0 | 0 | – |
| 105 | 160 | 0 | 0 | 160 | 0 | 0 | – |
| 110 | 160 | 0 | 0 | 160 | 0 | 0 | – |
| 115 | 192 | 0 | 0 | 113 | 79 | 0 | – |
| 120 | 128 | 0 | 0 | 112 | 16 | 0 | – |
| 125 | 160 | 0 | 0 | 160 | 0 | 0 | – |
| 130 | 222 | 164 | 67 | 58 | 0 | 0 | 1872 |
| 135 | 160 | 160 | 160 | 0 | 0 | 0 | 53 |
| 140 | 160 | 160 | 160 | 0 | 0 | 0 | 53 |
| 145 | 160 | 160 | 160 | 0 | 0 | 0 | 53 |
| 150 | 160 | 160 | 160 | 0 | 0 | 0 | 53 |
| 155 | 160 | 160 | 160 | 0 | 0 | 0 | 52 |
| 160 | 160 | 160 | 160 | 0 | 0 | 0 | 52 |
| 165 | 160 | 160 | 160 | 0 | 0 | 0 | 53 |
| 170 | 160 | 160 | 160 | 0 | 0 | 0 | 53 |
| 175 | 160 | 160 | 160 | 0 | 0 | 0 | 53 |
| 180 | 33 | 33 | 33 | 0 | 0 | 0 | 52 |

</details>
