## overload

Sustained overload at 2× nominal capacity on /api/slow.

- Schedule: constant 640 req/s for 90s
- Target: `http://gateway:8080`
- SLO 500 ms · client timeout 2s · nominal capacity 320 req/s · duration scale 1 · run 90.1 s

| Measure | Count | Avg rate (/s) |
|---|---:|---:|
| Offered (iterations started + dropped) | 57600 | 639.6 |
| Generated requests | 57600 | 639.6 |
| Dropped iterations | 0 | 0.0 |
| Successful | 27018 | 300.0 |
| **Goodput** (successful ≤ SLO) | 27018 | **300.0** |
| Successful but > SLO | 0 | 0.0 |
| Failed | 30582 | 339.6 |
| ↳ timeouts | 0 | 0.0 |
| ↳ 5xx | 0 | 0.0 |
| ↳ unexpected 4xx | 30582 | 339.6 |
| ↳ network errors | 0 | 0.0 |
| Failures produced by FlowShield: rejections (429/503/413…) | 30582 | 339.6 |
| Failures produced by FlowShield: upstream errors (502/504) | 0 | 0.0 |

Goodput / offered: **46.9 %**

| Client latency (ms) | n | p50 | p95 | p99 | max |
|---|---:|---:|---:|---:|---:|
| All | 57600 | 0.5 | 52.7 | 68.5 | 158.7 |
| Successful | 27018 | 51.3 | 54.3 | 103.6 | 158.7 |
| Failed | 30582 | 0.2 | 0.5 | 0.8 | 7.9 |

| Container | CPU avg % | CPU max % | Mem max (MiB) | samples |
|---|---:|---:|---:|---:|
| demo-backend | 42.0 | 118.0 | 123 | 45 |
| gateway | 23.9 | 41.1 | 60 | 45 |
| grafana | 0.9 | 8.0 | 94 | 45 |
| k6-bench | 43.0 | 138.4 | 676 | 44 |
| prometheus | 1.3 | 10.9 | 49 | 45 |

CPU % is relative to one core (100 % = one full core).

Controller (fixed/protect, Prometheus 5 s samples): limit min 10000, mean 10000.0, max 10000; 0 changes between samples, 0 direction reversals.

<details><summary>Timeline (5 s buckets, by completion time)</summary>

| t (s) | completed/s | success/s | goodput/s | timeouts/s | 5xx/s | dropped/s | p95 success (ms) | limit |
|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| 0 | 591 | 279 | 279 | 0 | 0 | 0 | 128 | 10000 |
| 5 | 640 | 300 | 300 | 0 | 0 | 0 | 53 | 10000 |
| 10 | 640 | 300 | 300 | 0 | 0 | 0 | 53 | 10000 |
| 15 | 639 | 299 | 299 | 0 | 0 | 0 | 53 | 10000 |
| 20 | 641 | 301 | 301 | 0 | 0 | 0 | 53 | 10000 |
| 25 | 640 | 300 | 300 | 0 | 0 | 0 | 53 | 10000 |
| 30 | 640 | 300 | 300 | 0 | 0 | 0 | 60 | 10000 |
| 35 | 640 | 300 | 300 | 0 | 0 | 0 | 53 | 10000 |
| 40 | 640 | 300 | 300 | 0 | 0 | 0 | 53 | 10000 |
| 45 | 640 | 300 | 300 | 0 | 0 | 0 | 54 | 10000 |
| 50 | 640 | 300 | 300 | 0 | 0 | 0 | 53 | 10000 |
| 55 | 640 | 300 | 300 | 0 | 0 | 0 | 55 | 10000 |
| 60 | 640 | 300 | 300 | 0 | 0 | 0 | 53 | 10000 |
| 65 | 640 | 300 | 300 | 0 | 0 | 0 | 53 | 10000 |
| 70 | 640 | 300 | 300 | 0 | 0 | 0 | 53 | 10000 |
| 75 | 640 | 300 | 300 | 0 | 0 | 0 | 54 | 10000 |
| 80 | 640 | 300 | 300 | 0 | 0 | 0 | 52 | 10000 |
| 85 | 640 | 300 | 300 | 0 | 0 | 0 | 58 | 10000 |
| 90 | 49 | 25 | 25 | 0 | 0 | 0 | 52 | 10000 |

</details>
