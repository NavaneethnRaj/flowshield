## burst

Repeated micro-bursts: 4 s at 0.5× then 1 s at 2.5× nominal capacity (average 0.9×).

- Schedule: 24 cycles of 160 req/s (4 s) / 800 req/s (1 s), 120 s total
- Target: `http://gateway:8080`
- SLO 500 ms · client timeout 2s · nominal capacity 320 req/s · duration scale 1 · run 120.1 s

| Measure | Count | Avg rate (/s) |
|---|---:|---:|
| Offered (iterations started + dropped) | 34483 | 287.1 |
| Generated requests | 34483 | 287.1 |
| Dropped iterations | 0 | 0.0 |
| Successful | 23514 | 195.8 |
| **Goodput** (successful ≤ SLO) | 23514 | **195.8** |
| Successful but > SLO | 0 | 0.0 |
| Failed | 10969 | 91.3 |
| ↳ timeouts | 0 | 0.0 |
| ↳ 5xx | 10969 | 91.3 |
| ↳ unexpected 4xx | 0 | 0.0 |
| ↳ network errors | 0 | 0.0 |
| Failures produced by FlowShield: rejections (429/503/413…) | 10969 | 91.3 |
| Failures produced by FlowShield: upstream errors (502/504) | 0 | 0.0 |

Goodput / offered: **68.2 %**

| Client latency (ms) | n | p50 | p95 | p99 | max |
|---|---:|---:|---:|---:|---:|
| All | 34483 | 51.8 | 104.7 | 110.4 | 146.4 |
| Successful | 23514 | 52.8 | 106.3 | 111.5 | 146.4 |
| Failed | 10969 | 0.3 | 0.6 | 0.9 | 2.9 |

| Container | CPU avg % | CPU max % | Mem max (MiB) | samples |
|---|---:|---:|---:|---:|
| demo-backend | 36.1 | 95.2 | 59 | 59 |
| gateway | 18.9 | 41.7 | 79 | 59 |
| grafana | 1.2 | 7.6 | 307 | 59 |
| k6-bench | 32.0 | 241.9 | 750 | 58 |
| prometheus | 1.1 | 5.8 | 119 | 59 |

CPU % is relative to one core (100 % = one full core).

Controller (gradient/protect, Prometheus 5 s samples): limit min 31, mean 32.5, max 33; 14 changes between samples, 10 direction reversals.

<details><summary>Timeline (5 s buckets, by completion time)</summary>

| t (s) | completed/s | success/s | goodput/s | timeouts/s | 5xx/s | dropped/s | p95 success (ms) | limit |
|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| 0 | 157 | 140 | 140 | 0 | 17 | 0 | 83 | 33 |
| 5 | 288 | 194 | 194 | 0 | 93 | 0 | 108 | 33 |
| 10 | 288 | 196 | 196 | 0 | 92 | 0 | 104 | 33 |
| 15 | 288 | 196 | 196 | 0 | 92 | 0 | 107 | 33 |
| 20 | 288 | 196 | 196 | 0 | 92 | 0 | 109 | 33 |
| 25 | 288 | 197 | 197 | 0 | 91 | 0 | 106 | 33 |
| 30 | 288 | 196 | 196 | 0 | 92 | 0 | 104 | 32 |
| 35 | 288 | 196 | 196 | 0 | 92 | 0 | 107 | 33 |
| 40 | 288 | 197 | 197 | 0 | 91 | 0 | 108 | 33 |
| 45 | 288 | 197 | 197 | 0 | 91 | 0 | 108 | 33 |
| 50 | 288 | 196 | 196 | 0 | 92 | 0 | 102 | 32 |
| 55 | 288 | 197 | 197 | 0 | 91 | 0 | 101 | 31 |
| 60 | 288 | 196 | 196 | 0 | 92 | 0 | 105 | 32 |
| 65 | 288 | 197 | 197 | 0 | 91 | 0 | 109 | 33 |
| 70 | 288 | 196 | 196 | 0 | 92 | 0 | 101 | 32 |
| 75 | 288 | 196 | 196 | 0 | 92 | 0 | 104 | 32 |
| 80 | 288 | 196 | 196 | 0 | 92 | 0 | 108 | 33 |
| 85 | 288 | 196 | 196 | 0 | 91 | 0 | 106 | 33 |
| 90 | 288 | 196 | 196 | 0 | 92 | 0 | 102 | 31 |
| 95 | 288 | 196 | 196 | 0 | 92 | 0 | 104 | 32 |
| 100 | 288 | 196 | 196 | 0 | 92 | 0 | 109 | 33 |
| 105 | 288 | 196 | 196 | 0 | 91 | 0 | 104 | 32 |
| 110 | 288 | 197 | 197 | 0 | 91 | 0 | 108 | 33 |
| 115 | 289 | 196 | 196 | 0 | 92 | 0 | 109 | 33 |
| 120 | 116 | 50 | 50 | 0 | 67 | 0 | 108 | 32 |

</details>
