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
| Successful | 18665 | 103.7 |
| **Goodput** (successful ≤ SLO) | 18074 | **100.4** |
| Successful but > SLO | 591 | 3.3 |
| Failed | 10136 | 56.3 |
| ↳ timeouts | 4229 | 23.5 |
| ↳ 5xx | 5907 | 32.8 |
| ↳ unexpected 4xx | 0 | 0.0 |
| ↳ network errors | 0 | 0.0 |
| Failures produced by FlowShield: rejections (429/503/413…) | 1107 | 6.1 |
| Failures produced by FlowShield: upstream errors (502/504) | 0 | 0.0 |

Goodput / offered: **62.8 %**

| Client latency (ms) | n | p50 | p95 | p99 | max |
|---|---:|---:|---:|---:|---:|
| All | 28801 | 51.1 | 2000.5 | 2000.9 | 2013.3 |
| Successful | 18665 | 51.2 | 52.7 | 1462.1 | 1997.9 |
| Failed | 10136 | 1.2 | 2000.8 | 2001.0 | 2013.3 |

| Container | CPU avg % | CPU max % | Mem max (MiB) | samples |
|---|---:|---:|---:|---:|
| demo-backend | 19.4 | 60.5 | 126 | 88 |
| gateway | 9.1 | 20.7 | 38 | 88 |
| grafana | 0.9 | 6.6 | 92 | 88 |
| k6-bench | 9.9 | 30.3 | 191 | 87 |
| prometheus | 0.8 | 6.8 | 53 | 88 |

CPU % is relative to one core (100 % = one full core).

Controller (gradient/observe, Prometheus 5 s samples): limit min 2, mean 16.4, max 27; 10 changes between samples, 3 direction reversals.

<details><summary>Timeline (5 s buckets, by completion time)</summary>

| t (s) | completed/s | success/s | goodput/s | timeouts/s | 5xx/s | dropped/s | p95 success (ms) | limit |
|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| 0 | 156 | 156 | 156 | 0 | 0 | 0 | 52 | 27 |
| 5 | 160 | 160 | 160 | 0 | 0 | 0 | 52 | 27 |
| 10 | 160 | 160 | 160 | 0 | 0 | 0 | 52 | 27 |
| 15 | 160 | 160 | 160 | 0 | 0 | 0 | 52 | 27 |
| 20 | 160 | 160 | 160 | 0 | 0 | 0 | 52 | 27 |
| 25 | 160 | 160 | 160 | 0 | 0 | 0 | 52 | 27 |
| 30 | 162 | 5 | 5 | 0 | 157 | 0 | 52 | 18 |
| 35 | 160 | 0 | 0 | 0 | 160 | 0 | – | 10 |
| 40 | 160 | 0 | 0 | 0 | 160 | 0 | – | 6 |
| 45 | 160 | 0 | 0 | 0 | 160 | 0 | – | 2 |
| 50 | 160 | 0 | 0 | 0 | 160 | 0 | – | 2 |
| 55 | 160 | 0 | 0 | 0 | 160 | 0 | – | 2 |
| 60 | 158 | 155 | 155 | 0 | 3 | 0 | 52 | 6 |
| 65 | 160 | 160 | 160 | 0 | 0 | 0 | 52 | 19 |
| 70 | 160 | 160 | 160 | 0 | 0 | 0 | 52 | 19 |
| 75 | 160 | 160 | 160 | 0 | 0 | 0 | 52 | 19 |
| 80 | 160 | 160 | 160 | 0 | 0 | 0 | 52 | 19 |
| 85 | 160 | 160 | 160 | 0 | 0 | 0 | 52 | 19 |
| 90 | 111 | 66 | 18 | 32 | 13 | 0 | 1895 | 13 |
| 95 | 160 | 0 | 0 | 121 | 38 | 0 | – | 12 |
| 100 | 160 | 0 | 0 | 133 | 27 | 0 | – | 12 |
| 105 | 160 | 0 | 0 | 122 | 37 | 0 | – | 12 |
| 110 | 160 | 0 | 0 | 133 | 28 | 0 | – | 12 |
| 115 | 160 | 0 | 0 | 123 | 37 | 0 | – | 12 |
| 120 | 160 | 0 | 0 | 132 | 28 | 0 | – | 12 |
| 125 | 209 | 147 | 76 | 49 | 13 | 0 | 1888 | 9 |
| 130 | 160 | 160 | 160 | 0 | 0 | 0 | 52 | 18 |
| 135 | 160 | 160 | 160 | 0 | 0 | 0 | 52 | 18 |
| 140 | 160 | 160 | 160 | 0 | 0 | 0 | 52 | 18 |
| 145 | 160 | 160 | 160 | 0 | 0 | 0 | 52 | 18 |
| 150 | 160 | 160 | 160 | 0 | 0 | 0 | 52 | 18 |
| 155 | 160 | 160 | 160 | 0 | 0 | 0 | 52 | 18 |
| 160 | 160 | 160 | 160 | 0 | 0 | 0 | 52 | 18 |
| 165 | 160 | 160 | 160 | 0 | 0 | 0 | 52 | 18 |
| 170 | 160 | 160 | 160 | 0 | 0 | 0 | 52 | 18 |
| 175 | 160 | 160 | 160 | 0 | 0 | 0 | 52 | 18 |
| 180 | 5 | 5 | 5 | 0 | 0 | 0 | 52 | 18 |

</details>
