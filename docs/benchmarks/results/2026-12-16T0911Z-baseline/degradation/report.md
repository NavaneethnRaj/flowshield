## degradation

Backend slowdown (latency ×2.5, effective capacity ≈ 0.4×) under steady 0.7× load, then recovery.

- Schedule: constant 224 req/s for 150s; slowdown ×2.5 from t=30s for 60s
- SLO 500 ms · client timeout 2s · nominal capacity 320 req/s · duration scale 1 · run 150.1 s

| Measure | Count | Avg rate (/s) |
|---|---:|---:|
| Offered (iterations started + dropped) | 33602 | 223.9 |
| Generated requests | 33601 | 223.9 |
| Dropped iterations | 0 | 0.0 |
| Successful | 17389 | 115.9 |
| **Goodput** (successful ≤ SLO) | 15757 | **105.0** |
| Successful but > SLO | 1632 | 10.9 |
| Failed | 16212 | 108.0 |
| ↳ timeouts | 12398 | 82.6 |
| ↳ 5xx | 3814 | 25.4 |
| ↳ unexpected 4xx | 0 | 0.0 |
| ↳ network errors | 0 | 0.0 |

Goodput / offered: **46.9 %**

| Client latency (ms) | n | p50 | p95 | p99 | max |
|---|---:|---:|---:|---:|---:|
| All | 33601 | 51.7 | 2000.8 | 2001.0 | 2020.5 |
| Successful | 17389 | 51.2 | 1203.3 | 1837.9 | 1998.9 |
| Failed | 16212 | 2000.1 | 2000.9 | 2001.1 | 2020.5 |

| Container | CPU avg % | CPU max % | Mem max (MiB) | samples |
|---|---:|---:|---:|---:|
| demo-backend | 30.6 | 90.9 | 133 | 74 |
| grafana | 1.0 | 6.2 | 93 | 74 |
| k6-bench | 17.3 | 54.4 | 268 | 73 |
| prometheus | 0.9 | 11.4 | 45 | 74 |

CPU % is relative to one core (100 % = one full core).

<details><summary>Timeline (5 s buckets, by completion time)</summary>

| t (s) | completed/s | success/s | goodput/s | timeouts/s | 5xx/s | dropped/s | p95 success (ms) |
|---:|---:|---:|---:|---:|---:|---:|---:|
| 0 | 183 | 183 | 183 | 0 | 0 | 0 | 53 |
| 5 | 224 | 224 | 224 | 0 | 0 | 0 | 52 |
| 10 | 224 | 224 | 224 | 0 | 0 | 0 | 52 |
| 15 | 224 | 224 | 224 | 0 | 0 | 0 | 52 |
| 20 | 224 | 224 | 224 | 0 | 0 | 0 | 52 |
| 25 | 224 | 224 | 224 | 0 | 0 | 0 | 52 |
| 30 | 143 | 143 | 63 | 0 | 0 | 0 | 1716 |
| 35 | 218 | 9 | 0 | 208 | 0 | 0 | 1992 |
| 40 | 224 | 0 | 0 | 224 | 0 | 0 | – |
| 45 | 224 | 0 | 0 | 224 | 0 | 0 | – |
| 50 | 263 | 0 | 0 | 193 | 70 | 0 | – |
| 55 | 224 | 0 | 0 | 128 | 96 | 0 | – |
| 60 | 225 | 0 | 0 | 127 | 97 | 0 | – |
| 65 | 223 | 0 | 0 | 127 | 96 | 0 | – |
| 70 | 224 | 0 | 0 | 128 | 96 | 0 | – |
| 75 | 224 | 0 | 0 | 128 | 96 | 0 | – |
| 80 | 224 | 0 | 0 | 128 | 96 | 0 | – |
| 85 | 224 | 0 | 0 | 128 | 96 | 0 | – |
| 90 | 185 | 0 | 0 | 166 | 19 | 0 | – |
| 95 | 224 | 0 | 0 | 224 | 0 | 0 | – |
| 100 | 224 | 0 | 0 | 224 | 0 | 0 | – |
| 105 | 265 | 142 | 0 | 122 | 0 | 0 | 1955 |
| 110 | 271 | 271 | 176 | 0 | 0 | 0 | 1018 |
| 115 | 224 | 224 | 224 | 0 | 0 | 0 | 52 |
| 120 | 224 | 224 | 224 | 0 | 0 | 0 | 52 |
| 125 | 224 | 224 | 224 | 0 | 0 | 0 | 52 |
| 130 | 224 | 224 | 224 | 0 | 0 | 0 | 52 |
| 135 | 224 | 224 | 224 | 0 | 0 | 0 | 52 |
| 140 | 224 | 224 | 224 | 0 | 0 | 0 | 52 |
| 145 | 224 | 224 | 224 | 0 | 0 | 0 | 52 |
| 150 | 41 | 41 | 41 | 0 | 0 | 0 | 52 |

</details>
