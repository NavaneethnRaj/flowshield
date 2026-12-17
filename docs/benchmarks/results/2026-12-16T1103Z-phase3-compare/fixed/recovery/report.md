## recovery

Failure and recovery: 30 s full unavailability, then 30 s resource exhaustion (75 % of workers lost), under steady 0.5× load.

- Schedule: constant 160 req/s for 180s; unavailable t=30–60s; workers×0.25 t=90–120s
- Target: `http://gateway:8080`
- SLO 500 ms · client timeout 2s · nominal capacity 320 req/s · duration scale 1 · run 180.1 s

| Measure | Count | Avg rate (/s) |
|---|---:|---:|
| Offered (iterations started + dropped) | 28803 | 160.0 |
| Generated requests | 28801 | 159.9 |
| Dropped iterations | 0 | 0.0 |
| Successful | 19237 | 106.8 |
| **Goodput** (successful ≤ SLO) | 19237 | **106.8** |
| Successful but > SLO | 0 | 0.0 |
| Failed | 9564 | 53.1 |
| ↳ timeouts | 0 | 0.0 |
| ↳ 5xx | 9564 | 53.1 |
| ↳ unexpected 4xx | 0 | 0.0 |
| ↳ network errors | 0 | 0.0 |
| Failures produced by FlowShield: rejections (429/503/413…) | 5228 | 29.0 |
| Failures produced by FlowShield: upstream errors (502/504) | 0 | 0.0 |

Goodput / offered: **66.8 %**

| Client latency (ms) | n | p50 | p95 | p99 | max |
|---|---:|---:|---:|---:|---:|
| All | 28801 | 52.6 | 200.9 | 231.5 | 360.9 |
| Successful | 19237 | 54.2 | 203.6 | 242.3 | 360.9 |
| Failed | 9564 | 3.8 | 137.9 | 193.5 | 270.4 |

| Container | CPU avg % | CPU max % | Mem max (MiB) | samples |
|---|---:|---:|---:|---:|
| demo-backend | 65.2 | 174.2 | 127 | 81 |
| gateway | 36.7 | 87.0 | 30 | 81 |
| grafana | 2.6 | 20.9 | 95 | 81 |
| k6-bench | 48.1 | 249.1 | 190 | 80 |
| prometheus | 2.8 | 27.0 | 54 | 81 |

CPU % is relative to one core (100 % = one full core).

Controller (fixed/protect, Prometheus 5 s samples): limit min 16, mean 16.0, max 16; 0 changes between samples, 0 direction reversals.

<details><summary>Timeline (5 s buckets, by completion time)</summary>

| t (s) | completed/s | success/s | goodput/s | timeouts/s | 5xx/s | dropped/s | p95 success (ms) | limit |
|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| 0 | 129 | 107 | 107 | 0 | 22 | 0 | 183 | 16 |
| 5 | 160 | 139 | 139 | 0 | 21 | 0 | 183 | 16 |
| 10 | 159 | 116 | 116 | 0 | 43 | 0 | 222 | 16 |
| 15 | 160 | 127 | 127 | 0 | 34 | 0 | 191 | 16 |
| 20 | 161 | 132 | 132 | 0 | 28 | 0 | 198 | 16 |
| 25 | 161 | 133 | 133 | 0 | 28 | 0 | 210 | 16 |
| 30 | 161 | 28 | 28 | 0 | 133 | 0 | 146 | 16 |
| 35 | 161 | 0 | 0 | 0 | 161 | 0 | – | 16 |
| 40 | 158 | 0 | 0 | 0 | 158 | 0 | – | 16 |
| 45 | 162 | 0 | 0 | 0 | 162 | 0 | – | 16 |
| 50 | 157 | 0 | 0 | 0 | 157 | 0 | – | 16 |
| 55 | 162 | 0 | 0 | 0 | 162 | 0 | – | 16 |
| 60 | 160 | 111 | 111 | 0 | 49 | 0 | 183 | 16 |
| 65 | 158 | 132 | 132 | 0 | 26 | 0 | 193 | 16 |
| 70 | 162 | 125 | 125 | 0 | 37 | 0 | 214 | 16 |
| 75 | 160 | 150 | 150 | 0 | 10 | 0 | 125 | 16 |
| 80 | 160 | 144 | 144 | 0 | 16 | 0 | 167 | 16 |
| 85 | 160 | 139 | 139 | 0 | 21 | 0 | 185 | 16 |
| 90 | 158 | 89 | 89 | 0 | 69 | 0 | 240 | 16 |
| 95 | 160 | 75 | 75 | 0 | 85 | 0 | 247 | 16 |
| 100 | 160 | 79 | 79 | 0 | 81 | 0 | 204 | 16 |
| 105 | 160 | 78 | 78 | 0 | 82 | 0 | 205 | 16 |
| 110 | 160 | 78 | 78 | 0 | 82 | 0 | 205 | 16 |
| 115 | 160 | 78 | 78 | 0 | 82 | 0 | 205 | 16 |
| 120 | 162 | 146 | 146 | 0 | 15 | 0 | 199 | 16 |
| 125 | 158 | 141 | 141 | 0 | 17 | 0 | 186 | 16 |
| 130 | 162 | 114 | 114 | 0 | 47 | 0 | 242 | 16 |
| 135 | 159 | 149 | 149 | 0 | 11 | 0 | 158 | 16 |
| 140 | 160 | 120 | 120 | 0 | 40 | 0 | 227 | 16 |
| 145 | 159 | 130 | 130 | 0 | 29 | 0 | 206 | 16 |
| 150 | 161 | 155 | 155 | 0 | 6 | 0 | 57 | 16 |
| 155 | 160 | 160 | 160 | 0 | 0 | 0 | 54 | 16 |
| 160 | 160 | 160 | 160 | 0 | 0 | 0 | 56 | 16 |
| 165 | 160 | 160 | 160 | 0 | 0 | 0 | 55 | 16 |
| 170 | 160 | 160 | 160 | 0 | 0 | 0 | 54 | 16 |
| 175 | 160 | 160 | 160 | 0 | 0 | 0 | 54 | 16 |
| 180 | 30 | 30 | 30 | 0 | 0 | 0 | 53 | 16 |

</details>
