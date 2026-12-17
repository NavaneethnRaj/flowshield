## recovery

Failure and recovery: 30 s full unavailability, then 30 s resource exhaustion (75 % of workers lost), under steady 0.5× load.

- Schedule: constant 160 req/s for 180s; unavailable t=30–60s; workers×0.25 t=90–120s
- Target: `http://gateway:8080`
- SLO 500 ms · client timeout 2s · nominal capacity 320 req/s · duration scale 1 · run 180.0 s

| Measure | Count | Avg rate (/s) |
|---|---:|---:|
| Offered (iterations started + dropped) | 28802 | 160.0 |
| Generated requests | 28800 | 160.0 |
| Dropped iterations | 0 | 0.0 |
| Successful | 21321 | 118.4 |
| **Goodput** (successful ≤ SLO) | 21321 | **118.4** |
| Successful but > SLO | 0 | 0.0 |
| Failed | 7479 | 41.5 |
| ↳ timeouts | 0 | 0.0 |
| ↳ 5xx | 7479 | 41.5 |
| ↳ unexpected 4xx | 0 | 0.0 |
| ↳ network errors | 0 | 0.0 |
| Failures produced by FlowShield: rejections (429/503/413…) | 2681 | 14.9 |
| Failures produced by FlowShield: upstream errors (502/504) | 0 | 0.0 |

Goodput / offered: **74.0 %**

| Client latency (ms) | n | p50 | p95 | p99 | max |
|---|---:|---:|---:|---:|---:|
| All | 28800 | 51.2 | 237.0 | 251.6 | 298.3 |
| Successful | 21321 | 51.6 | 241.5 | 253.7 | 298.3 |
| Failed | 7479 | 0.9 | 1.5 | 2.4 | 8.7 |

| Container | CPU avg % | CPU max % | Mem max (MiB) | samples |
|---|---:|---:|---:|---:|
| demo-backend | 26.5 | 170.0 | 126 | 88 |
| gateway | 11.0 | 49.5 | 27 | 88 |
| grafana | 1.0 | 12.9 | 95 | 88 |
| k6-bench | 12.7 | 55.8 | 189 | 87 |
| prometheus | 1.0 | 8.5 | 51 | 88 |

CPU % is relative to one core (100 % = one full core).

Controller (aimd/protect, Prometheus 5 s samples): limit min 2, mean 21.7, max 33; 15 changes between samples, 3 direction reversals.

<details><summary>Timeline (5 s buckets, by completion time)</summary>

| t (s) | completed/s | success/s | goodput/s | timeouts/s | 5xx/s | dropped/s | p95 success (ms) | limit |
|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| 0 | 149 | 149 | 149 | 0 | 0 | 0 | 52 | 33 |
| 5 | 160 | 160 | 160 | 0 | 0 | 0 | 52 | 33 |
| 10 | 160 | 160 | 160 | 0 | 0 | 0 | 53 | 33 |
| 15 | 160 | 160 | 160 | 0 | 0 | 0 | 52 | 33 |
| 20 | 160 | 160 | 160 | 0 | 0 | 0 | 52 | 33 |
| 25 | 160 | 160 | 160 | 0 | 0 | 0 | 52 | 33 |
| 30 | 162 | 11 | 11 | 0 | 150 | 0 | 52 | 30 |
| 35 | 160 | 0 | 0 | 0 | 160 | 0 | – | 18 |
| 40 | 160 | 0 | 0 | 0 | 160 | 0 | – | 10 |
| 45 | 160 | 0 | 0 | 0 | 160 | 0 | – | 5 |
| 50 | 160 | 0 | 0 | 0 | 160 | 0 | – | 2 |
| 55 | 160 | 0 | 0 | 0 | 160 | 0 | – | 2 |
| 60 | 158 | 105 | 105 | 0 | 53 | 0 | 52 | 3 |
| 65 | 160 | 160 | 160 | 0 | 0 | 0 | 53 | 12 |
| 70 | 160 | 160 | 160 | 0 | 0 | 0 | 53 | 12 |
| 75 | 160 | 160 | 160 | 0 | 0 | 0 | 53 | 12 |
| 80 | 160 | 160 | 160 | 0 | 0 | 0 | 52 | 12 |
| 85 | 160 | 160 | 160 | 0 | 0 | 0 | 52 | 12 |
| 90 | 158 | 85 | 85 | 0 | 73 | 0 | 251 | 16 |
| 95 | 159 | 79 | 79 | 0 | 81 | 0 | 267 | 19 |
| 100 | 160 | 79 | 79 | 0 | 81 | 0 | 263 | 19 |
| 105 | 161 | 78 | 78 | 0 | 82 | 0 | 256 | 20 |
| 110 | 160 | 79 | 79 | 0 | 82 | 0 | 278 | 21 |
| 115 | 159 | 78 | 78 | 0 | 82 | 0 | 284 | 19 |
| 120 | 162 | 156 | 156 | 0 | 6 | 0 | 100 | 21 |
| 125 | 160 | 160 | 160 | 0 | 0 | 0 | 54 | 21 |
| 130 | 160 | 160 | 160 | 0 | 0 | 0 | 71 | 21 |
| 135 | 160 | 155 | 155 | 0 | 5 | 0 | 180 | 25 |
| 140 | 160 | 160 | 160 | 0 | 0 | 0 | 58 | 29 |
| 145 | 160 | 160 | 160 | 0 | 0 | 0 | 53 | 29 |
| 150 | 160 | 160 | 160 | 0 | 0 | 0 | 53 | 29 |
| 155 | 160 | 160 | 160 | 0 | 0 | 0 | 52 | 29 |
| 160 | 160 | 160 | 160 | 0 | 0 | 0 | 53 | 29 |
| 165 | 160 | 160 | 160 | 0 | 0 | 0 | 52 | 29 |
| 170 | 160 | 160 | 160 | 0 | 0 | 0 | 53 | 29 |
| 175 | 160 | 160 | 160 | 0 | 0 | 0 | 53 | 29 |
| 180 | 11 | 11 | 11 | 0 | 0 | 0 | 53 | 29 |

</details>
