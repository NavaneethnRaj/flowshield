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
| Successful | 27799 | 185.3 |
| **Goodput** (successful ≤ SLO) | 27613 | **184.0** |
| Successful but > SLO | 186 | 1.2 |
| Failed | 5802 | 38.7 |
| ↳ timeouts | 0 | 0.0 |
| ↳ 5xx | 5802 | 38.7 |
| ↳ unexpected 4xx | 0 | 0.0 |
| ↳ network errors | 0 | 0.0 |
| Failures produced by FlowShield: rejections (429/503/413…) | 5802 | 38.7 |
| Failures produced by FlowShield: upstream errors (502/504) | 0 | 0.0 |

Goodput / offered: **82.2 %**

| Client latency (ms) | n | p50 | p95 | p99 | max |
|---|---:|---:|---:|---:|---:|
| All | 33601 | 51.3 | 250.3 | 463.3 | 616.5 |
| Successful | 27799 | 51.5 | 256.2 | 490.2 | 616.5 |
| Failed | 5802 | 0.3 | 0.6 | 0.9 | 3.8 |

| Container | CPU avg % | CPU max % | Mem max (MiB) | samples |
|---|---:|---:|---:|---:|
| demo-backend | 25.8 | 79.8 | 126 | 74 |
| gateway | 10.7 | 21.6 | 63 | 74 |
| grafana | 0.8 | 4.8 | 95 | 74 |
| k6-bench | 14.6 | 54.5 | 257 | 73 |
| prometheus | 1.0 | 12.1 | 55 | 74 |

CPU % is relative to one core (100 % = one full core).

Controller (aimd/protect, Prometheus 5 s samples): limit min 30, mean 43.4, max 79; 12 changes between samples, 7 direction reversals.

<details><summary>Timeline (5 s buckets, by completion time)</summary>

| t (s) | completed/s | success/s | goodput/s | timeouts/s | 5xx/s | dropped/s | p95 success (ms) | limit |
|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| 0 | 214 | 214 | 214 | 0 | 0 | 0 | 52 | 79 |
| 5 | 224 | 224 | 224 | 0 | 0 | 0 | 52 | 79 |
| 10 | 224 | 224 | 224 | 0 | 0 | 0 | 52 | 79 |
| 15 | 224 | 224 | 224 | 0 | 0 | 0 | 52 | 79 |
| 20 | 224 | 224 | 224 | 0 | 0 | 0 | 53 | 79 |
| 25 | 224 | 224 | 224 | 0 | 0 | 0 | 52 | 79 |
| 30 | 218 | 131 | 93 | 0 | 87 | 0 | 585 | 58 |
| 35 | 227 | 127 | 127 | 0 | 100 | 0 | 377 | 34 |
| 40 | 223 | 127 | 127 | 0 | 96 | 0 | 255 | 31 |
| 45 | 224 | 127 | 127 | 0 | 97 | 0 | 257 | 31 |
| 50 | 225 | 127 | 127 | 0 | 98 | 0 | 266 | 33 |
| 55 | 224 | 127 | 127 | 0 | 97 | 0 | 270 | 31 |
| 60 | 225 | 128 | 128 | 0 | 97 | 0 | 265 | 30 |
| 65 | 223 | 126 | 126 | 0 | 97 | 0 | 271 | 33 |
| 70 | 224 | 127 | 127 | 0 | 97 | 0 | 252 | 31 |
| 75 | 224 | 128 | 128 | 0 | 96 | 0 | 259 | 30 |
| 80 | 224 | 127 | 127 | 0 | 97 | 0 | 264 | 34 |
| 85 | 225 | 127 | 127 | 0 | 97 | 0 | 261 | 32 |
| 90 | 228 | 223 | 223 | 0 | 5 | 0 | 95 | 33 |
| 95 | 224 | 224 | 224 | 0 | 0 | 0 | 52 | 33 |
| 100 | 224 | 224 | 224 | 0 | 0 | 0 | 52 | 33 |
| 105 | 224 | 224 | 224 | 0 | 0 | 0 | 52 | 33 |
| 110 | 224 | 224 | 224 | 0 | 0 | 0 | 52 | 33 |
| 115 | 224 | 224 | 224 | 0 | 0 | 0 | 53 | 33 |
| 120 | 224 | 224 | 224 | 0 | 0 | 0 | 52 | 33 |
| 125 | 224 | 224 | 224 | 0 | 0 | 0 | 52 | 33 |
| 130 | 224 | 224 | 224 | 0 | 0 | 0 | 52 | 33 |
| 135 | 224 | 224 | 224 | 0 | 0 | 0 | 52 | 33 |
| 140 | 224 | 224 | 224 | 0 | 0 | 0 | 53 | 33 |
| 145 | 224 | 224 | 224 | 0 | 0 | 0 | 53 | 33 |
| 150 | 10 | 10 | 10 | 0 | 0 | 0 | 52 | 33 |

</details>
