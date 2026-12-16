## spike

Sudden spike from 0.5× to 3× nominal capacity, then back to 0.5×.

- Schedule: 160 req/s 30s → 960 req/s (2 s ramp) for 30s → 160 req/s for 60s
- Target: `http://gateway:8080`
- SLO 500 ms · client timeout 2s · nominal capacity 320 req/s · duration scale 1 · run 124.1 s

| Measure | Count | Avg rate (/s) |
|---|---:|---:|
| Offered (iterations started + dropped) | 45431 | 366.2 |
| Generated requests | 45431 | 366.2 |
| Dropped iterations | 0 | 0.0 |
| Successful | 23233 | 187.3 |
| **Goodput** (successful ≤ SLO) | 23233 | **187.3** |
| Successful but > SLO | 0 | 0.0 |
| Failed | 22198 | 178.9 |
| ↳ timeouts | 0 | 0.0 |
| ↳ 5xx | 22198 | 178.9 |
| ↳ unexpected 4xx | 0 | 0.0 |
| ↳ network errors | 0 | 0.0 |
| Failures produced by FlowShield: rejections (429/503/413…) | 22198 | 178.9 |
| Failures produced by FlowShield: upstream errors (502/504) | 0 | 0.0 |

Goodput / offered: **51.1 %**

| Client latency (ms) | n | p50 | p95 | p99 | max |
|---|---:|---:|---:|---:|---:|
| All | 45431 | 50.5 | 66.5 | 153.9 | 444.9 |
| Successful | 23233 | 52.1 | 87.5 | 197.6 | 444.9 |
| Failed | 22198 | 0.3 | 18.3 | 46.3 | 117.4 |

| Container | CPU avg % | CPU max % | Mem max (MiB) | samples |
|---|---:|---:|---:|---:|
| demo-backend | 49.2 | 160.3 | 139 | 58 |
| gateway | 25.4 | 87.8 | 90 | 58 |
| grafana | 1.8 | 27.2 | 97 | 58 |
| k6-bench | 44.9 | 370.7 | 960 | 57 |
| prometheus | 1.5 | 17.7 | 45 | 58 |

CPU % is relative to one core (100 % = one full core).

<details><summary>Timeline (5 s buckets, by completion time)</summary>

| t (s) | completed/s | success/s | goodput/s | timeouts/s | 5xx/s | dropped/s | p95 success (ms) |
|---:|---:|---:|---:|---:|---:|---:|---:|
| 0 | 129 | 129 | 129 | 0 | 0 | 0 | 53 |
| 5 | 160 | 160 | 160 | 0 | 0 | 0 | 53 |
| 10 | 160 | 160 | 160 | 0 | 0 | 0 | 53 |
| 15 | 160 | 160 | 160 | 0 | 0 | 0 | 53 |
| 20 | 160 | 160 | 160 | 0 | 0 | 0 | 53 |
| 25 | 160 | 160 | 160 | 0 | 0 | 0 | 53 |
| 30 | 654 | 270 | 270 | 0 | 384 | 0 | 54 |
| 35 | 961 | 305 | 305 | 0 | 655 | 0 | 54 |
| 40 | 959 | 302 | 302 | 0 | 658 | 0 | 56 |
| 45 | 960 | 235 | 235 | 0 | 725 | 0 | 163 |
| 50 | 960 | 278 | 278 | 0 | 682 | 0 | 82 |
| 55 | 960 | 236 | 236 | 0 | 724 | 0 | 166 |
| 60 | 786 | 271 | 271 | 0 | 515 | 0 | 71 |
| 65 | 160 | 155 | 155 | 0 | 5 | 0 | 60 |
| 70 | 160 | 155 | 155 | 0 | 5 | 0 | 132 |
| 75 | 160 | 155 | 155 | 0 | 5 | 0 | 82 |
| 80 | 160 | 151 | 151 | 0 | 9 | 0 | 170 |
| 85 | 160 | 151 | 151 | 0 | 9 | 0 | 132 |
| 90 | 159 | 147 | 147 | 0 | 11 | 0 | 87 |
| 95 | 161 | 149 | 149 | 0 | 12 | 0 | 137 |
| 100 | 160 | 151 | 151 | 0 | 9 | 0 | 127 |
| 105 | 160 | 149 | 149 | 0 | 11 | 0 | 118 |
| 110 | 160 | 152 | 152 | 0 | 8 | 0 | 119 |
| 115 | 160 | 154 | 154 | 0 | 6 | 0 | 134 |
| 120 | 157 | 152 | 152 | 0 | 5 | 0 | 108 |

</details>
