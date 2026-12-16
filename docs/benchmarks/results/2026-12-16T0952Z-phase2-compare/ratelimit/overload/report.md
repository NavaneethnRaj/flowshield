## overload

Sustained overload at 2× nominal capacity on /api/slow.

- Schedule: constant 640 req/s for 90s
- Target: `http://gateway:8080`
- SLO 500 ms · client timeout 2s · nominal capacity 320 req/s · duration scale 1 · run 90.1 s

| Measure | Count | Avg rate (/s) |
|---|---:|---:|
| Offered (iterations started + dropped) | 57601 | 639.6 |
| Generated requests | 57601 | 639.6 |
| Dropped iterations | 0 | 0.0 |
| Successful | 27023 | 300.1 |
| **Goodput** (successful ≤ SLO) | 27023 | **300.1** |
| Successful but > SLO | 0 | 0.0 |
| Failed | 30578 | 339.5 |
| ↳ timeouts | 0 | 0.0 |
| ↳ 5xx | 0 | 0.0 |
| ↳ unexpected 4xx | 30578 | 339.5 |
| ↳ network errors | 0 | 0.0 |
| Failures produced by FlowShield: rejections (429/503/413…) | 30578 | 339.5 |
| Failures produced by FlowShield: upstream errors (502/504) | 0 | 0.0 |

Goodput / offered: **46.9 %**

| Client latency (ms) | n | p50 | p95 | p99 | max |
|---|---:|---:|---:|---:|---:|
| All | 57601 | 0.5 | 53.1 | 74.9 | 142.0 |
| Successful | 27023 | 51.4 | 57.3 | 100.9 | 142.0 |
| Failed | 30578 | 0.2 | 0.6 | 0.9 | 12.6 |

| Container | CPU avg % | CPU max % | Mem max (MiB) | samples |
|---|---:|---:|---:|---:|
| demo-backend | 44.5 | 134.8 | 139 | 45 |
| gateway | 25.2 | 43.1 | 77 | 45 |
| grafana | 1.0 | 7.6 | 97 | 45 |
| k6-bench | 45.0 | 132.9 | 665 | 44 |
| prometheus | 1.1 | 11.9 | 49 | 45 |

CPU % is relative to one core (100 % = one full core).

<details><summary>Timeline (5 s buckets, by completion time)</summary>

| t (s) | completed/s | success/s | goodput/s | timeouts/s | 5xx/s | dropped/s | p95 success (ms) |
|---:|---:|---:|---:|---:|---:|---:|---:|
| 0 | 570 | 270 | 270 | 0 | 0 | 0 | 127 |
| 5 | 639 | 299 | 299 | 0 | 0 | 0 | 68 |
| 10 | 641 | 301 | 301 | 0 | 0 | 0 | 53 |
| 15 | 640 | 300 | 300 | 0 | 0 | 0 | 53 |
| 20 | 640 | 300 | 300 | 0 | 0 | 0 | 53 |
| 25 | 640 | 300 | 300 | 0 | 0 | 0 | 54 |
| 30 | 639 | 299 | 299 | 0 | 0 | 0 | 54 |
| 35 | 641 | 301 | 301 | 0 | 0 | 0 | 65 |
| 40 | 640 | 300 | 300 | 0 | 0 | 0 | 53 |
| 45 | 640 | 300 | 300 | 0 | 0 | 0 | 55 |
| 50 | 640 | 300 | 300 | 0 | 0 | 0 | 73 |
| 55 | 640 | 300 | 300 | 0 | 0 | 0 | 54 |
| 60 | 640 | 300 | 300 | 0 | 0 | 0 | 53 |
| 65 | 640 | 300 | 300 | 0 | 0 | 0 | 53 |
| 70 | 640 | 300 | 300 | 0 | 0 | 0 | 53 |
| 75 | 640 | 300 | 300 | 0 | 0 | 0 | 54 |
| 80 | 640 | 300 | 300 | 0 | 0 | 0 | 53 |
| 85 | 640 | 300 | 300 | 0 | 0 | 0 | 53 |
| 90 | 70 | 35 | 35 | 0 | 0 | 0 | 52 |

</details>
