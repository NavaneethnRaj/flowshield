## burst

Repeated micro-bursts: 4 s at 0.5× then 1 s at 2.5× nominal capacity (average 0.9×).

- Schedule: 24 cycles of 160 req/s (4 s) / 800 req/s (1 s), 120 s total
- Target: `http://gateway:8080`
- SLO 500 ms · client timeout 2s · nominal capacity 320 req/s · duration scale 1 · run 120.1 s

| Measure | Count | Avg rate (/s) |
|---|---:|---:|
| Offered (iterations started + dropped) | 34517 | 287.3 |
| Generated requests | 34517 | 287.3 |
| Dropped iterations | 0 | 0.0 |
| Successful | 23217 | 193.3 |
| **Goodput** (successful ≤ SLO) | 23217 | **193.3** |
| Successful but > SLO | 0 | 0.0 |
| Failed | 11300 | 94.1 |
| ↳ timeouts | 0 | 0.0 |
| ↳ 5xx | 11300 | 94.1 |
| ↳ unexpected 4xx | 0 | 0.0 |
| ↳ network errors | 0 | 0.0 |
| Failures produced by FlowShield: rejections (429/503/413…) | 11300 | 94.1 |
| Failures produced by FlowShield: upstream errors (502/504) | 0 | 0.0 |

Goodput / offered: **67.3 %**

| Client latency (ms) | n | p50 | p95 | p99 | max |
|---|---:|---:|---:|---:|---:|
| All | 34517 | 52.1 | 104.9 | 122.2 | 182.6 |
| Successful | 23217 | 54.6 | 108.2 | 127.0 | 182.6 |
| Failed | 11300 | 0.4 | 2.5 | 6.7 | 42.8 |

| Container | CPU avg % | CPU max % | Mem max (MiB) | samples |
|---|---:|---:|---:|---:|
| demo-backend | 52.1 | 178.3 | 59 | 57 |
| gateway | 28.0 | 77.9 | 80 | 57 |
| grafana | 1.8 | 21.1 | 301 | 57 |
| k6-bench | 38.6 | 202.2 | 746 | 56 |
| prometheus | 2.2 | 19.7 | 118 | 57 |

CPU % is relative to one core (100 % = one full core).

Controller (gradient/protect, Prometheus 5 s samples): limit min 29, mean 31.5, max 33; 17 changes between samples, 11 direction reversals.

<details><summary>Timeline (5 s buckets, by completion time)</summary>

| t (s) | completed/s | success/s | goodput/s | timeouts/s | 5xx/s | dropped/s | p95 success (ms) | limit |
|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| 0 | 227 | 169 | 169 | 0 | 58 | 0 | 107 | 32 |
| 5 | 288 | 197 | 197 | 0 | 91 | 0 | 105 | 33 |
| 10 | 289 | 197 | 197 | 0 | 92 | 0 | 102 | 32 |
| 15 | 288 | 197 | 197 | 0 | 91 | 0 | 101 | 31 |
| 20 | 288 | 196 | 196 | 0 | 92 | 0 | 103 | 32 |
| 25 | 288 | 196 | 196 | 0 | 92 | 0 | 102 | 32 |
| 30 | 288 | 197 | 197 | 0 | 91 | 0 | 101 | 31 |
| 35 | 288 | 196 | 196 | 0 | 91 | 0 | 104 | 32 |
| 40 | 288 | 191 | 191 | 0 | 97 | 0 | 129 | 32 |
| 45 | 288 | 196 | 196 | 0 | 93 | 0 | 104 | 31 |
| 50 | 288 | 196 | 196 | 0 | 92 | 0 | 102 | 31 |
| 55 | 287 | 196 | 196 | 0 | 92 | 0 | 105 | 32 |
| 60 | 288 | 196 | 196 | 0 | 92 | 0 | 107 | 33 |
| 65 | 288 | 196 | 196 | 0 | 93 | 0 | 104 | 32 |
| 70 | 288 | 188 | 188 | 0 | 100 | 0 | 126 | 32 |
| 75 | 288 | 194 | 194 | 0 | 94 | 0 | 109 | 32 |
| 80 | 288 | 195 | 195 | 0 | 93 | 0 | 103 | 32 |
| 85 | 288 | 194 | 194 | 0 | 95 | 0 | 110 | 30 |
| 90 | 287 | 192 | 192 | 0 | 95 | 0 | 113 | 32 |
| 95 | 288 | 183 | 183 | 0 | 106 | 0 | 139 | 31 |
| 100 | 288 | 187 | 187 | 0 | 101 | 0 | 114 | 29 |
| 105 | 288 | 190 | 190 | 0 | 98 | 0 | 113 | 30 |
| 110 | 287 | 191 | 191 | 0 | 97 | 0 | 117 | 32 |
| 115 | 289 | 193 | 193 | 0 | 96 | 0 | 117 | 30 |
| 120 | 52 | 24 | 24 | 0 | 28 | 0 | 108 | 30 |

</details>
