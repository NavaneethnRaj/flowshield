## degradation

Backend slowdown (latency ×2.5, effective capacity ≈ 0.4×) under steady 0.7× load, then recovery.

- Schedule: constant 224 req/s for 150s; slowdown ×2.5 from t=30s for 60s
- Target: `http://demo-backend:8000`
- SLO 500 ms · client timeout 2s · nominal capacity 320 req/s · duration scale 1 · run 150.1 s

| Measure | Count | Avg rate (/s) |
|---|---:|---:|
| Offered (iterations started + dropped) | 33602 | 223.9 |
| Generated requests | 33601 | 223.9 |
| Dropped iterations | 0 | 0.0 |
| Successful | 17378 | 115.8 |
| **Goodput** (successful ≤ SLO) | 15738 | **104.9** |
| Successful but > SLO | 1640 | 10.9 |
| Failed | 16223 | 108.1 |
| ↳ timeouts | 12426 | 82.8 |
| ↳ 5xx | 3797 | 25.3 |
| ↳ unexpected 4xx | 0 | 0.0 |
| ↳ network errors | 0 | 0.0 |
| Failures produced by FlowShield: rejections (429/503/413…) | 0 | 0.0 |
| Failures produced by FlowShield: upstream errors (502/504) | 0 | 0.0 |

Goodput / offered: **46.8 %**

| Client latency (ms) | n | p50 | p95 | p99 | max |
|---|---:|---:|---:|---:|---:|
| All | 33601 | 51.7 | 2000.7 | 2001.0 | 2019.7 |
| Successful | 17378 | 51.2 | 1203.5 | 1838.3 | 1999.7 |
| Failed | 16223 | 2000.1 | 2000.9 | 2001.1 | 2019.7 |

| Container | CPU avg % | CPU max % | Mem max (MiB) | samples |
|---|---:|---:|---:|---:|
| demo-backend | 33.9 | 132.2 | 124 | 74 |
| gateway | 1.3 | 10.0 | 13 | 74 |
| grafana | 1.1 | 13.5 | 96 | 74 |
| k6-bench | 19.6 | 73.3 | 270 | 73 |
| prometheus | 0.9 | 9.5 | 49 | 74 |

CPU % is relative to one core (100 % = one full core).

<details><summary>Timeline (5 s buckets, by completion time)</summary>

| t (s) | completed/s | success/s | goodput/s | timeouts/s | 5xx/s | dropped/s | p95 success (ms) | limit |
|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| 0 | 211 | 211 | 211 | 0 | 0 | 0 | 52 |  |
| 5 | 224 | 224 | 224 | 0 | 0 | 0 | 52 |  |
| 10 | 224 | 224 | 224 | 0 | 0 | 0 | 52 |  |
| 15 | 224 | 224 | 224 | 0 | 0 | 0 | 52 |  |
| 20 | 224 | 224 | 224 | 0 | 0 | 0 | 52 |  |
| 25 | 224 | 224 | 224 | 0 | 0 | 0 | 52 |  |
| 30 | 137 | 125 | 36 | 11 | 0 | 0 | 1904 |  |
| 35 | 224 | 0 | 0 | 224 | 0 | 0 | – |  |
| 40 | 224 | 0 | 0 | 224 | 0 | 0 | – |  |
| 45 | 224 | 0 | 0 | 224 | 0 | 0 | – |  |
| 50 | 263 | 0 | 0 | 184 | 79 | 0 | – |  |
| 55 | 224 | 0 | 0 | 128 | 96 | 0 | – |  |
| 60 | 224 | 0 | 0 | 128 | 96 | 0 | – |  |
| 65 | 224 | 0 | 0 | 128 | 97 | 0 | – |  |
| 70 | 224 | 0 | 0 | 127 | 97 | 0 | – |  |
| 75 | 224 | 0 | 0 | 128 | 96 | 0 | – |  |
| 80 | 224 | 0 | 0 | 127 | 97 | 0 | – |  |
| 85 | 224 | 0 | 0 | 127 | 96 | 0 | – |  |
| 90 | 185 | 0 | 0 | 179 | 6 | 0 | – |  |
| 95 | 224 | 0 | 0 | 224 | 0 | 0 | – |  |
| 100 | 224 | 0 | 0 | 224 | 0 | 0 | – |  |
| 105 | 275 | 177 | 0 | 97 | 0 | 0 | 1944 |  |
| 110 | 261 | 261 | 200 | 0 | 0 | 0 | 803 |  |
| 115 | 224 | 224 | 224 | 0 | 0 | 0 | 52 |  |
| 120 | 224 | 224 | 224 | 0 | 0 | 0 | 53 |  |
| 125 | 224 | 224 | 224 | 0 | 0 | 0 | 52 |  |
| 130 | 224 | 224 | 224 | 0 | 0 | 0 | 52 |  |
| 135 | 224 | 224 | 224 | 0 | 0 | 0 | 52 |  |
| 140 | 224 | 224 | 224 | 0 | 0 | 0 | 52 |  |
| 145 | 224 | 224 | 224 | 0 | 0 | 0 | 52 |  |
| 150 | 13 | 13 | 13 | 0 | 0 | 0 | 52 |  |

</details>
