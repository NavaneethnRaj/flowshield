## recovery

Failure and recovery: 30 s full unavailability, then 30 s resource exhaustion (75 % of workers lost), under steady 0.5× load.

- Schedule: constant 160 req/s for 180s; unavailable t=30–60s; workers×0.25 t=90–120s
- Target: `http://gateway:8080`
- SLO 500 ms · client timeout 2s · nominal capacity 320 req/s · duration scale 1 · run 180.1 s

| Measure | Count | Avg rate (/s) |
|---|---:|---:|
| Offered (iterations started + dropped) | 28803 | 160.0 |
| Generated requests | 28801 | 160.0 |
| Dropped iterations | 0 | 0.0 |
| Successful | 18100 | 100.5 |
| **Goodput** (successful ≤ SLO) | 17378 | **96.5** |
| Successful but > SLO | 722 | 4.0 |
| Failed | 10701 | 59.4 |
| ↳ timeouts | 5473 | 30.4 |
| ↳ 5xx | 5228 | 29.0 |
| ↳ unexpected 4xx | 0 | 0.0 |
| ↳ network errors | 0 | 0.0 |
| Failures produced by FlowShield: rejections (429/503/413…) | 0 | 0.0 |
| Failures produced by FlowShield: upstream errors (502/504) | 0 | 0.0 |

Goodput / offered: **60.3 %**

| Client latency (ms) | n | p50 | p95 | p99 | max |
|---|---:|---:|---:|---:|---:|
| All | 28801 | 51.2 | 2000.6 | 2000.9 | 2016.6 |
| Successful | 18100 | 51.2 | 122.6 | 1628.4 | 1997.0 |
| Failed | 10701 | 1999.8 | 2000.8 | 2001.0 | 2016.6 |

| Container | CPU avg % | CPU max % | Mem max (MiB) | samples |
|---|---:|---:|---:|---:|
| demo-backend | 23.4 | 83.2 | 124 | 88 |
| gateway | 10.4 | 29.5 | 40 | 88 |
| grafana | 0.9 | 8.9 | 95 | 88 |
| k6-bench | 10.4 | 30.1 | 196 | 87 |
| prometheus | 0.9 | 7.8 | 49 | 88 |

CPU % is relative to one core (100 % = one full core).

Controller (fixed/protect, Prometheus 5 s samples): limit min 10000, mean 10000.0, max 10000; 0 changes between samples, 0 direction reversals.

<details><summary>Timeline (5 s buckets, by completion time)</summary>

| t (s) | completed/s | success/s | goodput/s | timeouts/s | 5xx/s | dropped/s | p95 success (ms) | limit |
|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| 0 | 154 | 154 | 154 | 0 | 0 | 0 | 52 | 10000 |
| 5 | 160 | 160 | 160 | 0 | 0 | 0 | 52 | 10000 |
| 10 | 160 | 160 | 160 | 0 | 0 | 0 | 52 | 10000 |
| 15 | 160 | 160 | 160 | 0 | 0 | 0 | 52 | 10000 |
| 20 | 160 | 160 | 160 | 0 | 0 | 0 | 52 | 10000 |
| 25 | 160 | 160 | 160 | 0 | 0 | 0 | 52 | 10000 |
| 30 | 162 | 6 | 6 | 0 | 156 | 0 | 52 | 10000 |
| 35 | 160 | 0 | 0 | 0 | 160 | 0 | – | 10000 |
| 40 | 160 | 0 | 0 | 0 | 160 | 0 | – | 10000 |
| 45 | 160 | 0 | 0 | 0 | 160 | 0 | – | 10000 |
| 50 | 160 | 0 | 0 | 0 | 160 | 0 | – | 10000 |
| 55 | 160 | 0 | 0 | 0 | 160 | 0 | – | 10000 |
| 60 | 158 | 154 | 154 | 0 | 4 | 0 | 52 | 10000 |
| 65 | 160 | 160 | 160 | 0 | 0 | 0 | 52 | 10000 |
| 70 | 160 | 160 | 160 | 0 | 0 | 0 | 52 | 10000 |
| 75 | 160 | 160 | 160 | 0 | 0 | 0 | 52 | 10000 |
| 80 | 160 | 160 | 160 | 0 | 0 | 0 | 52 | 10000 |
| 85 | 160 | 160 | 160 | 0 | 0 | 0 | 52 | 10000 |
| 90 | 98 | 66 | 19 | 32 | 0 | 0 | 1891 | 10000 |
| 95 | 160 | 0 | 0 | 160 | 0 | 0 | – | 10000 |
| 100 | 160 | 0 | 0 | 160 | 0 | 0 | – | 10000 |
| 105 | 160 | 0 | 0 | 160 | 0 | 0 | – | 10000 |
| 110 | 163 | 0 | 0 | 160 | 3 | 0 | – | 10000 |
| 115 | 189 | 0 | 0 | 109 | 80 | 0 | – | 10000 |
| 120 | 128 | 0 | 0 | 126 | 2 | 0 | – | 10000 |
| 125 | 160 | 0 | 0 | 160 | 0 | 0 | – | 10000 |
| 130 | 222 | 194 | 96 | 28 | 0 | 0 | 1857 | 10000 |
| 135 | 160 | 160 | 160 | 0 | 0 | 0 | 52 | 10000 |
| 140 | 160 | 160 | 160 | 0 | 0 | 0 | 52 | 10000 |
| 145 | 160 | 160 | 160 | 0 | 0 | 0 | 52 | 10000 |
| 150 | 160 | 160 | 160 | 0 | 0 | 0 | 52 | 10000 |
| 155 | 160 | 160 | 160 | 0 | 0 | 0 | 52 | 10000 |
| 160 | 160 | 160 | 160 | 0 | 0 | 0 | 53 | 10000 |
| 165 | 160 | 160 | 160 | 0 | 0 | 0 | 52 | 10000 |
| 170 | 160 | 160 | 160 | 0 | 0 | 0 | 52 | 10000 |
| 175 | 160 | 160 | 160 | 0 | 0 | 0 | 52 | 10000 |
| 180 | 6 | 6 | 6 | 0 | 0 | 0 | 52 | 10000 |

</details>
