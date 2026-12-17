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
| Successful | 21908 | 146.0 |
| **Goodput** (successful ≤ SLO) | 20002 | **133.3** |
| Successful but > SLO | 1906 | 12.7 |
| Failed | 11693 | 77.9 |
| ↳ timeouts | 6148 | 41.0 |
| ↳ 5xx | 5545 | 37.0 |
| ↳ unexpected 4xx | 0 | 0.0 |
| ↳ network errors | 0 | 0.0 |
| Failures produced by FlowShield: rejections (429/503/413…) | 5545 | 37.0 |
| Failures produced by FlowShield: upstream errors (502/504) | 0 | 0.0 |

Goodput / offered: **59.5 %**

| Client latency (ms) | n | p50 | p95 | p99 | max |
|---|---:|---:|---:|---:|---:|
| All | 33601 | 51.3 | 2000.5 | 2000.9 | 2016.4 |
| Successful | 21908 | 51.3 | 1741.2 | 1999.0 | 2014.6 |
| Failed | 11693 | 1999.9 | 2000.8 | 2001.0 | 2016.4 |

| Container | CPU avg % | CPU max % | Mem max (MiB) | samples |
|---|---:|---:|---:|---:|
| demo-backend | 25.6 | 81.7 | 126 | 74 |
| gateway | 13.0 | 26.4 | 72 | 74 |
| grafana | 0.9 | 7.5 | 98 | 74 |
| k6-bench | 14.9 | 37.7 | 258 | 73 |
| prometheus | 0.9 | 8.8 | 50 | 74 |

CPU % is relative to one core (100 % = one full core).

Controller (fixed/protect, Prometheus 5 s samples): limit min 256, mean 256.0, max 256; 0 changes between samples, 0 direction reversals.

<details><summary>Timeline (5 s buckets, by completion time)</summary>

| t (s) | completed/s | success/s | goodput/s | timeouts/s | 5xx/s | dropped/s | p95 success (ms) | limit |
|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| 0 | 218 | 218 | 218 | 0 | 0 | 0 | 52 | 256 |
| 5 | 224 | 224 | 224 | 0 | 0 | 0 | 52 | 256 |
| 10 | 224 | 224 | 224 | 0 | 0 | 0 | 52 | 256 |
| 15 | 224 | 224 | 224 | 0 | 0 | 0 | 52 | 256 |
| 20 | 224 | 224 | 224 | 0 | 0 | 0 | 52 | 256 |
| 25 | 224 | 224 | 224 | 0 | 0 | 0 | 52 | 256 |
| 30 | 175 | 122 | 29 | 7 | 46 | 0 | 1958 | 256 |
| 35 | 224 | 56 | 0 | 71 | 96 | 0 | 2000 | 256 |
| 40 | 224 | 40 | 0 | 88 | 96 | 0 | 2001 | 256 |
| 45 | 224 | 33 | 0 | 95 | 96 | 0 | 2000 | 256 |
| 50 | 224 | 28 | 0 | 100 | 96 | 0 | 2000 | 256 |
| 55 | 224 | 20 | 0 | 108 | 96 | 0 | 2000 | 256 |
| 60 | 224 | 10 | 0 | 118 | 96 | 0 | 2000 | 256 |
| 65 | 224 | 2 | 0 | 126 | 96 | 0 | 2015 | 256 |
| 70 | 224 | 0 | 0 | 128 | 96 | 0 | – | 256 |
| 75 | 224 | 0 | 0 | 128 | 96 | 0 | – | 256 |
| 80 | 224 | 0 | 0 | 128 | 96 | 0 | – | 256 |
| 85 | 224 | 0 | 0 | 128 | 96 | 0 | – | 256 |
| 90 | 273 | 263 | 163 | 5 | 5 | 0 | 1693 | 256 |
| 95 | 224 | 224 | 224 | 0 | 0 | 0 | 52 | 256 |
| 100 | 224 | 224 | 224 | 0 | 0 | 0 | 52 | 256 |
| 105 | 224 | 224 | 224 | 0 | 0 | 0 | 52 | 256 |
| 110 | 224 | 224 | 224 | 0 | 0 | 0 | 52 | 256 |
| 115 | 224 | 224 | 224 | 0 | 0 | 0 | 52 | 256 |
| 120 | 224 | 224 | 224 | 0 | 0 | 0 | 52 | 256 |
| 125 | 224 | 224 | 224 | 0 | 0 | 0 | 52 | 256 |
| 130 | 224 | 224 | 224 | 0 | 0 | 0 | 52 | 256 |
| 135 | 224 | 224 | 224 | 0 | 0 | 0 | 53 | 256 |
| 140 | 224 | 224 | 224 | 0 | 0 | 0 | 53 | 256 |
| 145 | 224 | 224 | 224 | 0 | 0 | 0 | 53 | 256 |
| 150 | 6 | 6 | 6 | 0 | 0 | 0 | 53 | 256 |

</details>
