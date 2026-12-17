## degradation

Backend slowdown (latency ×2.5, effective capacity ≈ 0.4×) under steady 0.7× load, then recovery.

- Schedule: constant 224 req/s for 150s; slowdown ×2.5 from t=30s for 60s
- Target: `http://gateway:8080`
- SLO 500 ms · client timeout 2s · nominal capacity 320 req/s · duration scale 1 · run 150.1 s

| Measure | Count | Avg rate (/s) |
|---|---:|---:|
| Offered (iterations started + dropped) | 33602 | 223.9 |
| Generated requests | 33601 | 223.9 |
| Dropped iterations | 0 | 0.0 |
| Successful | 27778 | 185.1 |
| **Goodput** (successful ≤ SLO) | 27778 | **185.1** |
| Successful but > SLO | 0 | 0.0 |
| Failed | 5823 | 38.8 |
| ↳ timeouts | 0 | 0.0 |
| ↳ 5xx | 5823 | 38.8 |
| ↳ unexpected 4xx | 0 | 0.0 |
| ↳ network errors | 0 | 0.0 |
| Failures produced by FlowShield: rejections (429/503/413…) | 5823 | 38.8 |
| Failures produced by FlowShield: upstream errors (502/504) | 0 | 0.0 |

Goodput / offered: **82.7 %**

| Client latency (ms) | n | p50 | p95 | p99 | max |
|---|---:|---:|---:|---:|---:|
| All | 33601 | 51.1 | 238.1 | 246.7 | 312.4 |
| Successful | 27778 | 51.4 | 239.5 | 247.4 | 312.4 |
| Failed | 5823 | 0.3 | 0.4 | 0.5 | 3.4 |

| Container | CPU avg % | CPU max % | Mem max (MiB) | samples |
|---|---:|---:|---:|---:|
| demo-backend | 21.3 | 68.9 | 125 | 74 |
| gateway | 9.0 | 13.9 | 59 | 74 |
| grafana | 0.9 | 6.5 | 95 | 74 |
| k6-bench | 12.1 | 31.9 | 256 | 73 |
| prometheus | 0.8 | 6.1 | 62 | 74 |

CPU % is relative to one core (100 % = one full core).

Controller (gradient/protect, Prometheus 5 s samples): limit min 14, mean 32.1, max 34; 10 changes between samples, 7 direction reversals.

<details><summary>Timeline (5 s buckets, by completion time)</summary>

| t (s) | completed/s | success/s | goodput/s | timeouts/s | 5xx/s | dropped/s | p95 success (ms) | limit |
|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| 0 | 199 | 199 | 199 | 0 | 0 | 0 | 52 | 33 |
| 5 | 224 | 224 | 224 | 0 | 0 | 0 | 52 | 33 |
| 10 | 224 | 224 | 224 | 0 | 0 | 0 | 52 | 33 |
| 15 | 224 | 224 | 224 | 0 | 0 | 0 | 52 | 33 |
| 20 | 224 | 224 | 224 | 0 | 0 | 0 | 52 | 33 |
| 25 | 224 | 224 | 224 | 0 | 0 | 0 | 52 | 33 |
| 30 | 223 | 136 | 136 | 0 | 87 | 0 | 246 | 33 |
| 35 | 221 | 122 | 122 | 0 | 100 | 0 | 219 | 14 |
| 40 | 223 | 128 | 128 | 0 | 95 | 0 | 240 | 28 |
| 45 | 224 | 128 | 128 | 0 | 96 | 0 | 244 | 31 |
| 50 | 225 | 127 | 127 | 0 | 98 | 0 | 248 | 31 |
| 55 | 223 | 126 | 126 | 0 | 97 | 0 | 247 | 30 |
| 60 | 224 | 128 | 128 | 0 | 96 | 0 | 249 | 33 |
| 65 | 225 | 128 | 128 | 0 | 97 | 0 | 245 | 30 |
| 70 | 223 | 125 | 125 | 0 | 98 | 0 | 249 | 32 |
| 75 | 224 | 128 | 128 | 0 | 96 | 0 | 247 | 33 |
| 80 | 224 | 128 | 128 | 0 | 96 | 0 | 246 | 31 |
| 85 | 224 | 127 | 127 | 0 | 97 | 0 | 248 | 31 |
| 90 | 228 | 217 | 217 | 0 | 11 | 0 | 230 | 31 |
| 95 | 224 | 224 | 224 | 0 | 0 | 0 | 52 | 34 |
| 100 | 224 | 224 | 224 | 0 | 0 | 0 | 52 | 34 |
| 105 | 224 | 224 | 224 | 0 | 0 | 0 | 52 | 34 |
| 110 | 224 | 224 | 224 | 0 | 0 | 0 | 52 | 34 |
| 115 | 224 | 224 | 224 | 0 | 0 | 0 | 52 | 34 |
| 120 | 224 | 224 | 224 | 0 | 0 | 0 | 52 | 34 |
| 125 | 224 | 224 | 224 | 0 | 0 | 0 | 52 | 34 |
| 130 | 224 | 224 | 224 | 0 | 0 | 0 | 52 | 34 |
| 135 | 224 | 224 | 224 | 0 | 0 | 0 | 52 | 34 |
| 140 | 224 | 224 | 224 | 0 | 0 | 0 | 52 | 34 |
| 145 | 224 | 224 | 224 | 0 | 0 | 0 | 52 | 34 |
| 150 | 25 | 25 | 25 | 0 | 0 | 0 | 53 | 34 |

</details>
