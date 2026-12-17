## recovery

Failure and recovery: 30 s full unavailability, then 30 s resource exhaustion (75 % of workers lost), under steady 0.5× load.

- Schedule: constant 160 req/s for 180s; unavailable t=30–60s; workers×0.25 t=90–120s
- Target: `http://demo-backend:8000`
- SLO 500 ms · client timeout 2s · nominal capacity 320 req/s · duration scale 1 · run 180.1 s

| Measure | Count | Avg rate (/s) |
|---|---:|---:|
| Offered (iterations started + dropped) | 28803 | 160.0 |
| Generated requests | 28801 | 160.0 |
| Dropped iterations | 0 | 0.0 |
| Successful | 18096 | 100.5 |
| **Goodput** (successful ≤ SLO) | 17374 | **96.5** |
| Successful but > SLO | 722 | 4.0 |
| Failed | 10705 | 59.5 |
| ↳ timeouts | 5469 | 30.4 |
| ↳ 5xx | 5236 | 29.1 |
| ↳ unexpected 4xx | 0 | 0.0 |
| ↳ network errors | 0 | 0.0 |
| Failures produced by FlowShield: rejections (429/503/413…) | 0 | 0.0 |
| Failures produced by FlowShield: upstream errors (502/504) | 0 | 0.0 |

Goodput / offered: **60.3 %**

| Client latency (ms) | n | p50 | p95 | p99 | max |
|---|---:|---:|---:|---:|---:|
| All | 28801 | 51.1 | 2000.5 | 2000.9 | 2016.4 |
| Successful | 18096 | 51.1 | 124.9 | 1618.9 | 1999.2 |
| Failed | 10705 | 1999.7 | 2000.8 | 2001.0 | 2016.4 |

| Container | CPU avg % | CPU max % | Mem max (MiB) | samples |
|---|---:|---:|---:|---:|
| demo-backend | 25.3 | 90.6 | 125 | 88 |
| gateway | 1.1 | 8.7 | 13 | 88 |
| grafana | 1.0 | 8.2 | 95 | 88 |
| k6-bench | 11.9 | 36.2 | 198 | 87 |
| prometheus | 0.8 | 5.2 | 49 | 88 |

CPU % is relative to one core (100 % = one full core).

<details><summary>Timeline (5 s buckets, by completion time)</summary>

| t (s) | completed/s | success/s | goodput/s | timeouts/s | 5xx/s | dropped/s | p95 success (ms) | limit |
|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| 0 | 145 | 145 | 145 | 0 | 0 | 0 | 52 |  |
| 5 | 160 | 160 | 160 | 0 | 0 | 0 | 53 |  |
| 10 | 160 | 160 | 160 | 0 | 0 | 0 | 52 |  |
| 15 | 160 | 160 | 160 | 0 | 0 | 0 | 52 |  |
| 20 | 160 | 160 | 160 | 0 | 0 | 0 | 53 |  |
| 25 | 160 | 160 | 160 | 0 | 0 | 0 | 52 |  |
| 30 | 162 | 15 | 15 | 0 | 146 | 0 | 52 |  |
| 35 | 160 | 0 | 0 | 0 | 160 | 0 | – |  |
| 40 | 160 | 0 | 0 | 0 | 160 | 0 | – |  |
| 45 | 160 | 0 | 0 | 0 | 160 | 0 | – |  |
| 50 | 160 | 0 | 0 | 0 | 160 | 0 | – |  |
| 55 | 160 | 0 | 0 | 0 | 160 | 0 | – |  |
| 60 | 158 | 145 | 145 | 0 | 14 | 0 | 52 |  |
| 65 | 160 | 160 | 160 | 0 | 0 | 0 | 52 |  |
| 70 | 160 | 160 | 160 | 0 | 0 | 0 | 52 |  |
| 75 | 160 | 160 | 160 | 0 | 0 | 0 | 52 |  |
| 80 | 160 | 160 | 160 | 0 | 0 | 0 | 52 |  |
| 85 | 160 | 160 | 160 | 0 | 0 | 0 | 52 |  |
| 90 | 98 | 76 | 29 | 22 | 0 | 0 | 1884 |  |
| 95 | 160 | 0 | 0 | 160 | 0 | 0 | – |  |
| 100 | 160 | 0 | 0 | 160 | 0 | 0 | – |  |
| 105 | 160 | 0 | 0 | 160 | 0 | 0 | – |  |
| 110 | 160 | 0 | 0 | 160 | 0 | 0 | – |  |
| 115 | 192 | 0 | 0 | 112 | 81 | 0 | – |  |
| 120 | 128 | 0 | 0 | 121 | 7 | 0 | – |  |
| 125 | 160 | 0 | 0 | 160 | 0 | 0 | – |  |
| 130 | 222 | 183 | 86 | 39 | 0 | 0 | 1857 |  |
| 135 | 160 | 160 | 160 | 0 | 0 | 0 | 52 |  |
| 140 | 160 | 160 | 160 | 0 | 0 | 0 | 52 |  |
| 145 | 160 | 160 | 160 | 0 | 0 | 0 | 52 |  |
| 150 | 160 | 160 | 160 | 0 | 0 | 0 | 52 |  |
| 155 | 160 | 160 | 160 | 0 | 0 | 0 | 52 |  |
| 160 | 160 | 160 | 160 | 0 | 0 | 0 | 52 |  |
| 165 | 160 | 160 | 160 | 0 | 0 | 0 | 52 |  |
| 170 | 160 | 160 | 160 | 0 | 0 | 0 | 52 |  |
| 175 | 160 | 160 | 160 | 0 | 0 | 0 | 52 |  |
| 180 | 15 | 15 | 15 | 0 | 0 | 0 | 52 |  |

</details>
