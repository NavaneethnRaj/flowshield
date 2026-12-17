## degradation

Backend slowdown (latency ×2.5, effective capacity ≈ 0.4×) under steady 0.7× load, then recovery.

- Schedule: constant 224 req/s for 150s; slowdown ×2.5 from t=30s for 60s
- Target: `http://gateway:8080`
- SLO 500 ms · client timeout 2s · nominal capacity 320 req/s · duration scale 1 · run 150.1 s

| Measure | Count | Avg rate (/s) |
|---|---:|---:|
| Offered (iterations started + dropped) | 33601 | 223.8 |
| Generated requests | 33600 | 223.8 |
| Dropped iterations | 0 | 0.0 |
| Successful | 25175 | 167.7 |
| **Goodput** (successful ≤ SLO) | 25175 | **167.7** |
| Successful but > SLO | 0 | 0.0 |
| Failed | 8425 | 56.1 |
| ↳ timeouts | 0 | 0.0 |
| ↳ 5xx | 8425 | 56.1 |
| ↳ unexpected 4xx | 0 | 0.0 |
| ↳ network errors | 0 | 0.0 |
| Failures produced by FlowShield: rejections (429/503/413…) | 8425 | 56.1 |
| Failures produced by FlowShield: upstream errors (502/504) | 0 | 0.0 |

Goodput / offered: **74.9 %**

| Client latency (ms) | n | p50 | p95 | p99 | max |
|---|---:|---:|---:|---:|---:|
| All | 33600 | 52.9 | 129.3 | 194.3 | 326.1 |
| Successful | 25175 | 55.0 | 136.4 | 203.5 | 326.1 |
| Failed | 8425 | 0.4 | 8.8 | 23.1 | 67.6 |

| Container | CPU avg % | CPU max % | Mem max (MiB) | samples |
|---|---:|---:|---:|---:|
| demo-backend | 53.8 | 182.7 | 126 | 71 |
| gateway | 28.6 | 100.1 | 58 | 71 |
| grafana | 1.9 | 15.3 | 95 | 71 |
| k6-bench | 39.6 | 170.3 | 258 | 70 |
| prometheus | 2.1 | 39.7 | 54 | 71 |

CPU % is relative to one core (100 % = one full core).

Controller (fixed/protect, Prometheus 5 s samples): limit min 16, mean 16.0, max 16; 0 changes between samples, 0 direction reversals.

<details><summary>Timeline (5 s buckets, by completion time)</summary>

| t (s) | completed/s | success/s | goodput/s | timeouts/s | 5xx/s | dropped/s | p95 success (ms) | limit |
|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| 0 | 204 | 203 | 203 | 0 | 1 | 0 | 59 | 16 |
| 5 | 224 | 224 | 224 | 0 | 0 | 0 | 56 | 16 |
| 10 | 224 | 224 | 224 | 0 | 0 | 0 | 53 | 16 |
| 15 | 224 | 223 | 223 | 0 | 1 | 0 | 55 | 16 |
| 20 | 224 | 224 | 224 | 0 | 0 | 0 | 54 | 16 |
| 25 | 224 | 224 | 224 | 0 | 0 | 0 | 55 | 16 |
| 30 | 223 | 132 | 132 | 0 | 92 | 0 | 129 | 16 |
| 35 | 224 | 123 | 123 | 0 | 101 | 0 | 128 | 16 |
| 40 | 224 | 124 | 124 | 0 | 100 | 0 | 129 | 16 |
| 45 | 224 | 123 | 123 | 0 | 101 | 0 | 128 | 16 |
| 50 | 224 | 124 | 124 | 0 | 100 | 0 | 128 | 16 |
| 55 | 224 | 123 | 123 | 0 | 100 | 0 | 128 | 16 |
| 60 | 224 | 123 | 123 | 0 | 101 | 0 | 128 | 16 |
| 65 | 224 | 124 | 124 | 0 | 100 | 0 | 129 | 16 |
| 70 | 224 | 123 | 123 | 0 | 101 | 0 | 129 | 16 |
| 75 | 224 | 119 | 119 | 0 | 105 | 0 | 144 | 16 |
| 80 | 224 | 112 | 112 | 0 | 113 | 0 | 207 | 16 |
| 85 | 224 | 124 | 124 | 0 | 100 | 0 | 128 | 16 |
| 90 | 225 | 216 | 216 | 0 | 9 | 0 | 126 | 16 |
| 95 | 224 | 224 | 224 | 0 | 0 | 0 | 54 | 16 |
| 100 | 224 | 219 | 219 | 0 | 5 | 0 | 57 | 16 |
| 105 | 224 | 211 | 211 | 0 | 13 | 0 | 94 | 16 |
| 110 | 223 | 154 | 154 | 0 | 69 | 0 | 202 | 16 |
| 115 | 225 | 151 | 151 | 0 | 74 | 0 | 216 | 16 |
| 120 | 224 | 185 | 185 | 0 | 39 | 0 | 169 | 16 |
| 125 | 224 | 168 | 168 | 0 | 56 | 0 | 177 | 16 |
| 130 | 224 | 186 | 186 | 0 | 37 | 0 | 163 | 16 |
| 135 | 224 | 178 | 178 | 0 | 46 | 0 | 174 | 16 |
| 140 | 224 | 158 | 158 | 0 | 66 | 0 | 190 | 16 |
| 145 | 224 | 170 | 170 | 0 | 54 | 0 | 217 | 16 |
| 150 | 20 | 19 | 19 | 0 | 1 | 0 | 116 | 16 |

</details>
