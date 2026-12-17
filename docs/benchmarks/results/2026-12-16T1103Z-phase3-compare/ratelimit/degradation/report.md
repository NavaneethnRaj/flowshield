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
| Successful | 17402 | 116.0 |
| **Goodput** (successful ≤ SLO) | 15775 | **105.1** |
| Successful but > SLO | 1627 | 10.8 |
| Failed | 16199 | 108.0 |
| ↳ timeouts | 12403 | 82.7 |
| ↳ 5xx | 3796 | 25.3 |
| ↳ unexpected 4xx | 0 | 0.0 |
| ↳ network errors | 0 | 0.0 |
| Failures produced by FlowShield: rejections (429/503/413…) | 0 | 0.0 |
| Failures produced by FlowShield: upstream errors (502/504) | 0 | 0.0 |

Goodput / offered: **46.9 %**

| Client latency (ms) | n | p50 | p95 | p99 | max |
|---|---:|---:|---:|---:|---:|
| All | 33601 | 51.8 | 2000.7 | 2000.9 | 2019.7 |
| Successful | 17402 | 51.3 | 1201.4 | 1838.6 | 1999.7 |
| Failed | 16199 | 2000.1 | 2000.9 | 2001.0 | 2019.7 |

| Container | CPU avg % | CPU max % | Mem max (MiB) | samples |
|---|---:|---:|---:|---:|
| demo-backend | 30.9 | 107.0 | 124 | 74 |
| gateway | 17.0 | 42.0 | 58 | 74 |
| grafana | 0.8 | 11.0 | 92 | 74 |
| k6-bench | 16.5 | 43.5 | 267 | 73 |
| prometheus | 0.9 | 7.0 | 49 | 74 |

CPU % is relative to one core (100 % = one full core).

Controller (fixed/protect, Prometheus 5 s samples): limit min 10000, mean 10000.0, max 10000; 0 changes between samples, 0 direction reversals.

<details><summary>Timeline (5 s buckets, by completion time)</summary>

| t (s) | completed/s | success/s | goodput/s | timeouts/s | 5xx/s | dropped/s | p95 success (ms) | limit |
|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| 0 | 221 | 221 | 221 | 0 | 0 | 0 | 52 | 10000 |
| 5 | 224 | 224 | 224 | 0 | 0 | 0 | 52 | 10000 |
| 10 | 224 | 224 | 224 | 0 | 0 | 0 | 52 | 10000 |
| 15 | 224 | 224 | 224 | 0 | 0 | 0 | 53 | 10000 |
| 20 | 224 | 224 | 224 | 0 | 0 | 0 | 52 | 10000 |
| 25 | 224 | 224 | 224 | 0 | 0 | 0 | 52 | 10000 |
| 30 | 137 | 115 | 26 | 21 | 0 | 0 | 1902 | 10000 |
| 35 | 224 | 0 | 0 | 224 | 0 | 0 | – | 10000 |
| 40 | 224 | 0 | 0 | 224 | 0 | 0 | – | 10000 |
| 45 | 224 | 0 | 0 | 224 | 0 | 0 | – | 10000 |
| 50 | 262 | 0 | 0 | 180 | 82 | 0 | – | 10000 |
| 55 | 224 | 0 | 0 | 128 | 96 | 0 | – | 10000 |
| 60 | 224 | 0 | 0 | 128 | 96 | 0 | – | 10000 |
| 65 | 224 | 0 | 0 | 127 | 97 | 0 | – | 10000 |
| 70 | 224 | 0 | 0 | 127 | 96 | 0 | – | 10000 |
| 75 | 224 | 0 | 0 | 127 | 97 | 0 | – | 10000 |
| 80 | 224 | 0 | 0 | 127 | 97 | 0 | – | 10000 |
| 85 | 224 | 0 | 0 | 128 | 96 | 0 | – | 10000 |
| 90 | 186 | 0 | 0 | 183 | 2 | 0 | – | 10000 |
| 95 | 224 | 0 | 0 | 224 | 0 | 0 | – | 10000 |
| 100 | 224 | 0 | 0 | 224 | 0 | 0 | – | 10000 |
| 105 | 280 | 198 | 0 | 83 | 0 | 0 | 1937 | 10000 |
| 110 | 255 | 255 | 217 | 0 | 0 | 0 | 663 | 10000 |
| 115 | 224 | 224 | 224 | 0 | 0 | 0 | 52 | 10000 |
| 120 | 224 | 224 | 224 | 0 | 0 | 0 | 52 | 10000 |
| 125 | 224 | 224 | 224 | 0 | 0 | 0 | 52 | 10000 |
| 130 | 224 | 224 | 224 | 0 | 0 | 0 | 53 | 10000 |
| 135 | 224 | 224 | 224 | 0 | 0 | 0 | 52 | 10000 |
| 140 | 224 | 224 | 224 | 0 | 0 | 0 | 53 | 10000 |
| 145 | 224 | 224 | 224 | 0 | 0 | 0 | 52 | 10000 |
| 150 | 3 | 3 | 3 | 0 | 0 | 0 | 53 | 10000 |

</details>
