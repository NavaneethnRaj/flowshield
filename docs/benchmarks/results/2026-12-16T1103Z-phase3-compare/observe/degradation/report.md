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
| Successful | 21341 | 142.2 |
| **Goodput** (successful ≤ SLO) | 20016 | **133.4** |
| Successful but > SLO | 1325 | 8.8 |
| Failed | 12260 | 81.7 |
| ↳ timeouts | 6718 | 44.8 |
| ↳ 5xx | 5542 | 36.9 |
| ↳ unexpected 4xx | 0 | 0.0 |
| ↳ network errors | 0 | 0.0 |
| Failures produced by FlowShield: rejections (429/503/413…) | 5542 | 36.9 |
| Failures produced by FlowShield: upstream errors (502/504) | 0 | 0.0 |

Goodput / offered: **59.6 %**

| Client latency (ms) | n | p50 | p95 | p99 | max |
|---|---:|---:|---:|---:|---:|
| All | 33601 | 51.2 | 2000.6 | 2000.9 | 2017.8 |
| Successful | 21341 | 51.2 | 729.8 | 1997.4 | 2006.6 |
| Failed | 12260 | 1999.9 | 2000.9 | 2001.0 | 2017.8 |

| Container | CPU avg % | CPU max % | Mem max (MiB) | samples |
|---|---:|---:|---:|---:|
| demo-backend | 24.9 | 72.1 | 126 | 74 |
| gateway | 12.7 | 25.3 | 65 | 74 |
| grafana | 0.7 | 4.7 | 94 | 74 |
| k6-bench | 14.0 | 44.8 | 257 | 73 |
| prometheus | 0.8 | 7.0 | 53 | 74 |

CPU % is relative to one core (100 % = one full core).

Controller (gradient/observe, Prometheus 5 s samples): limit min 2, mean 15.2, max 27; 11 changes between samples, 2 direction reversals.

<details><summary>Timeline (5 s buckets, by completion time)</summary>

| t (s) | completed/s | success/s | goodput/s | timeouts/s | 5xx/s | dropped/s | p95 success (ms) | limit |
|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| 0 | 183 | 183 | 183 | 0 | 0 | 0 | 52 | 2 |
| 5 | 224 | 224 | 224 | 0 | 0 | 0 | 52 | 2 |
| 10 | 224 | 224 | 224 | 0 | 0 | 0 | 52 | 9 |
| 15 | 224 | 224 | 224 | 0 | 0 | 0 | 52 | 24 |
| 20 | 224 | 224 | 224 | 0 | 0 | 0 | 52 | 26 |
| 25 | 224 | 224 | 224 | 0 | 0 | 0 | 52 | 26 |
| 30 | 175 | 143 | 63 | 0 | 32 | 0 | 1693 | 26 |
| 35 | 224 | 49 | 0 | 79 | 96 | 0 | 2000 | 26 |
| 40 | 224 | 24 | 0 | 104 | 96 | 0 | 2000 | 16 |
| 45 | 224 | 11 | 0 | 117 | 96 | 0 | 2000 | 10 |
| 50 | 224 | 2 | 0 | 126 | 96 | 0 | 2000 | 6 |
| 55 | 224 | 0 | 0 | 128 | 96 | 0 | 1999 | 3 |
| 60 | 224 | 0 | 0 | 127 | 96 | 0 | 1999 | 3 |
| 65 | 224 | 0 | 0 | 128 | 96 | 0 | 1997 | 3 |
| 70 | 224 | 0 | 0 | 127 | 96 | 0 | 2000 | 3 |
| 75 | 224 | 0 | 0 | 128 | 96 | 0 | – | 3 |
| 80 | 224 | 0 | 0 | 128 | 96 | 0 | – | 3 |
| 85 | 224 | 0 | 0 | 127 | 97 | 0 | – | 3 |
| 90 | 273 | 230 | 132 | 24 | 18 | 0 | 1756 | 3 |
| 95 | 224 | 224 | 224 | 0 | 0 | 0 | 52 | 3 |
| 100 | 224 | 224 | 224 | 0 | 0 | 0 | 52 | 4 |
| 105 | 224 | 224 | 224 | 0 | 0 | 0 | 52 | 15 |
| 110 | 224 | 224 | 224 | 0 | 0 | 0 | 52 | 25 |
| 115 | 224 | 224 | 224 | 0 | 0 | 0 | 52 | 25 |
| 120 | 224 | 224 | 224 | 0 | 0 | 0 | 52 | 27 |
| 125 | 224 | 224 | 224 | 0 | 0 | 0 | 52 | 27 |
| 130 | 224 | 224 | 224 | 0 | 0 | 0 | 52 | 27 |
| 135 | 224 | 224 | 224 | 0 | 0 | 0 | 52 | 27 |
| 140 | 224 | 224 | 224 | 0 | 0 | 0 | 52 | 27 |
| 145 | 224 | 224 | 224 | 0 | 0 | 0 | 52 | 27 |
| 150 | 41 | 41 | 41 | 0 | 0 | 0 | 52 | 27 |

</details>
