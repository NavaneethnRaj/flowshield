## recovery

Failure and recovery: 30 s full unavailability, then 30 s resource exhaustion (75 % of workers lost), under steady 0.5× load.

- Schedule: constant 160 req/s for 180s; unavailable t=30–60s; workers×0.25 t=90–120s
- Target: `http://gateway:8080`
- SLO 500 ms · client timeout 2s · nominal capacity 320 req/s · duration scale 1 · run 180.1 s

| Measure | Count | Avg rate (/s) |
|---|---:|---:|
| Offered (iterations started + dropped) | 28802 | 160.0 |
| Generated requests | 28800 | 160.0 |
| Dropped iterations | 0 | 0.0 |
| Successful | 18628 | 103.5 |
| **Goodput** (successful ≤ SLO) | 18018 | **100.1** |
| Successful but > SLO | 610 | 3.4 |
| Failed | 10172 | 56.5 |
| ↳ timeouts | 4268 | 23.7 |
| ↳ 5xx | 5904 | 32.8 |
| ↳ unexpected 4xx | 0 | 0.0 |
| ↳ network errors | 0 | 0.0 |
| Failures produced by FlowShield: rejections (429/503/413…) | 1105 | 6.1 |
| Failures produced by FlowShield: upstream errors (502/504) | 0 | 0.0 |

Goodput / offered: **62.6 %**

| Client latency (ms) | n | p50 | p95 | p99 | max |
|---|---:|---:|---:|---:|---:|
| All | 28800 | 51.6 | 2000.4 | 2000.8 | 2017.4 |
| Successful | 18628 | 51.8 | 170.4 | 1360.7 | 1998.4 |
| Failed | 10172 | 1.9 | 2000.7 | 2001.0 | 2017.4 |

| Container | CPU avg % | CPU max % | Mem max (MiB) | samples |
|---|---:|---:|---:|---:|
| demo-backend | 32.7 | 153.9 | 126 | 88 |
| gateway | 16.3 | 63.2 | 37 | 88 |
| grafana | 1.0 | 8.7 | 94 | 88 |
| k6-bench | 16.7 | 79.0 | 192 | 87 |
| prometheus | 1.1 | 10.4 | 53 | 88 |

CPU % is relative to one core (100 % = one full core).

Controller (fixed/protect, Prometheus 5 s samples): limit min 256, mean 256.0, max 256; 0 changes between samples, 0 direction reversals.

<details><summary>Timeline (5 s buckets, by completion time)</summary>

| t (s) | completed/s | success/s | goodput/s | timeouts/s | 5xx/s | dropped/s | p95 success (ms) | limit |
|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| 0 | 155 | 155 | 155 | 0 | 0 | 0 | 53 | 256 |
| 5 | 160 | 160 | 160 | 0 | 0 | 0 | 53 | 256 |
| 10 | 160 | 160 | 160 | 0 | 0 | 0 | 53 | 256 |
| 15 | 160 | 160 | 160 | 0 | 0 | 0 | 52 | 256 |
| 20 | 160 | 160 | 160 | 0 | 0 | 0 | 55 | 256 |
| 25 | 160 | 160 | 160 | 0 | 0 | 0 | 53 | 256 |
| 30 | 162 | 6 | 6 | 0 | 156 | 0 | 53 | 256 |
| 35 | 160 | 0 | 0 | 0 | 160 | 0 | – | 256 |
| 40 | 160 | 0 | 0 | 0 | 160 | 0 | – | 256 |
| 45 | 160 | 0 | 0 | 0 | 160 | 0 | – | 256 |
| 50 | 160 | 0 | 0 | 0 | 160 | 0 | – | 256 |
| 55 | 160 | 0 | 0 | 0 | 160 | 0 | – | 256 |
| 60 | 158 | 154 | 154 | 0 | 4 | 0 | 55 | 256 |
| 65 | 160 | 160 | 160 | 0 | 0 | 0 | 54 | 256 |
| 70 | 160 | 160 | 160 | 0 | 0 | 0 | 67 | 256 |
| 75 | 160 | 160 | 160 | 0 | 0 | 0 | 86 | 256 |
| 80 | 160 | 160 | 160 | 0 | 0 | 0 | 140 | 256 |
| 85 | 160 | 160 | 160 | 0 | 0 | 0 | 52 | 256 |
| 90 | 111 | 66 | 19 | 32 | 13 | 0 | 1895 | 256 |
| 95 | 160 | 0 | 0 | 122 | 38 | 0 | – | 256 |
| 100 | 160 | 0 | 0 | 133 | 27 | 0 | – | 256 |
| 105 | 160 | 0 | 0 | 122 | 38 | 0 | – | 256 |
| 110 | 160 | 0 | 0 | 133 | 27 | 0 | – | 256 |
| 115 | 160 | 0 | 0 | 123 | 37 | 0 | – | 256 |
| 120 | 160 | 0 | 0 | 132 | 28 | 0 | – | 256 |
| 125 | 209 | 139 | 64 | 57 | 13 | 0 | 1858 | 256 |
| 130 | 160 | 160 | 160 | 0 | 0 | 0 | 227 | 256 |
| 135 | 160 | 160 | 160 | 0 | 0 | 0 | 54 | 256 |
| 140 | 160 | 160 | 160 | 0 | 0 | 0 | 54 | 256 |
| 145 | 160 | 160 | 160 | 0 | 0 | 0 | 53 | 256 |
| 150 | 160 | 160 | 160 | 0 | 0 | 0 | 53 | 256 |
| 155 | 160 | 160 | 160 | 0 | 0 | 0 | 53 | 256 |
| 160 | 160 | 160 | 160 | 0 | 0 | 0 | 52 | 256 |
| 165 | 160 | 160 | 160 | 0 | 0 | 0 | 52 | 256 |
| 170 | 160 | 160 | 160 | 0 | 0 | 0 | 53 | 256 |
| 175 | 160 | 160 | 160 | 0 | 0 | 0 | 52 | 256 |
| 180 | 6 | 6 | 6 | 0 | 0 | 0 | 52 | 256 |

</details>
