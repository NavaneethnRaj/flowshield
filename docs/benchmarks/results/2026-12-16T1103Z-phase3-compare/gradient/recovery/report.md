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
| Successful | 21092 | 117.1 |
| **Goodput** (successful ≤ SLO) | 21092 | **117.1** |
| Successful but > SLO | 0 | 0.0 |
| Failed | 7709 | 42.8 |
| ↳ timeouts | 0 | 0.0 |
| ↳ 5xx | 7709 | 42.8 |
| ↳ unexpected 4xx | 0 | 0.0 |
| ↳ network errors | 0 | 0.0 |
| Failures produced by FlowShield: rejections (429/503/413…) | 2909 | 16.2 |
| Failures produced by FlowShield: upstream errors (502/504) | 0 | 0.0 |

Goodput / offered: **73.2 %**

| Client latency (ms) | n | p50 | p95 | p99 | max |
|---|---:|---:|---:|---:|---:|
| All | 28801 | 50.9 | 233.0 | 250.5 | 291.8 |
| Successful | 21092 | 51.2 | 238.7 | 251.7 | 291.8 |
| Failed | 7709 | 0.9 | 1.4 | 1.6 | 4.8 |

| Container | CPU avg % | CPU max % | Mem max (MiB) | samples |
|---|---:|---:|---:|---:|
| demo-backend | 18.4 | 58.5 | 126 | 88 |
| gateway | 7.3 | 14.3 | 26 | 88 |
| grafana | 0.8 | 5.6 | 98 | 88 |
| k6-bench | 8.8 | 21.8 | 190 | 87 |
| prometheus | 0.8 | 6.4 | 62 | 88 |

CPU % is relative to one core (100 % = one full core).

Controller (gradient/protect, Prometheus 5 s samples): limit min 2, mean 19.9, max 34; 13 changes between samples, 5 direction reversals.

<details><summary>Timeline (5 s buckets, by completion time)</summary>

| t (s) | completed/s | success/s | goodput/s | timeouts/s | 5xx/s | dropped/s | p95 success (ms) | limit |
|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| 0 | 137 | 137 | 137 | 0 | 0 | 0 | 52 | 34 |
| 5 | 160 | 160 | 160 | 0 | 0 | 0 | 52 | 34 |
| 10 | 160 | 160 | 160 | 0 | 0 | 0 | 52 | 34 |
| 15 | 160 | 160 | 160 | 0 | 0 | 0 | 52 | 34 |
| 20 | 160 | 160 | 160 | 0 | 0 | 0 | 52 | 34 |
| 25 | 160 | 160 | 160 | 0 | 0 | 0 | 52 | 34 |
| 30 | 162 | 23 | 23 | 0 | 138 | 0 | 52 | 34 |
| 35 | 160 | 0 | 0 | 0 | 160 | 0 | – | 22 |
| 40 | 160 | 0 | 0 | 0 | 160 | 0 | – | 13 |
| 45 | 160 | 0 | 0 | 0 | 160 | 0 | – | 8 |
| 50 | 160 | 0 | 0 | 0 | 160 | 0 | – | 3 |
| 55 | 160 | 0 | 0 | 0 | 160 | 0 | – | 2 |
| 60 | 159 | 48 | 48 | 0 | 111 | 0 | 52 | 2 |
| 65 | 159 | 150 | 150 | 0 | 9 | 0 | 52 | 5 |
| 70 | 160 | 160 | 160 | 0 | 0 | 0 | 52 | 16 |
| 75 | 160 | 160 | 160 | 0 | 0 | 0 | 52 | 19 |
| 80 | 160 | 160 | 160 | 0 | 0 | 0 | 52 | 19 |
| 85 | 160 | 160 | 160 | 0 | 0 | 0 | 52 | 19 |
| 90 | 158 | 91 | 91 | 0 | 67 | 0 | 228 | 19 |
| 95 | 160 | 79 | 79 | 0 | 81 | 0 | 261 | 17 |
| 100 | 160 | 79 | 79 | 0 | 81 | 0 | 272 | 19 |
| 105 | 160 | 79 | 79 | 0 | 81 | 0 | 267 | 18 |
| 110 | 160 | 79 | 79 | 0 | 81 | 0 | 274 | 19 |
| 115 | 159 | 79 | 79 | 0 | 81 | 0 | 253 | 19 |
| 120 | 163 | 151 | 151 | 0 | 12 | 0 | 236 | 19 |
| 125 | 160 | 160 | 160 | 0 | 0 | 0 | 52 | 20 |
| 130 | 160 | 160 | 160 | 0 | 0 | 0 | 52 | 20 |
| 135 | 160 | 160 | 160 | 0 | 0 | 0 | 52 | 20 |
| 140 | 160 | 160 | 160 | 0 | 0 | 0 | 52 | 20 |
| 145 | 160 | 160 | 160 | 0 | 0 | 0 | 52 | 20 |
| 150 | 160 | 160 | 160 | 0 | 0 | 0 | 52 | 20 |
| 155 | 160 | 160 | 160 | 0 | 0 | 0 | 52 | 20 |
| 160 | 160 | 160 | 160 | 0 | 0 | 0 | 52 | 20 |
| 165 | 160 | 160 | 160 | 0 | 0 | 0 | 52 | 20 |
| 170 | 160 | 160 | 160 | 0 | 0 | 0 | 52 | 20 |
| 175 | 160 | 160 | 160 | 0 | 0 | 0 | 52 | 20 |
| 180 | 23 | 23 | 23 | 0 | 0 | 0 | 52 | 20 |

</details>
