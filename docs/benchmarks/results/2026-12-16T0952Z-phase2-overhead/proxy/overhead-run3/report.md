## overhead

Overhead: constant 500 req/s on /api/light (2 ms service time), well below capacity.

- Schedule: constant 500 req/s for 60s
- Target: `http://gateway:8080`
- SLO 500 ms · client timeout 2s · nominal capacity 320 req/s · duration scale 1 · run 60.0 s

| Measure | Count | Avg rate (/s) |
|---|---:|---:|
| Offered (iterations started + dropped) | 30001 | 499.9 |
| Generated requests | 30001 | 499.9 |
| Dropped iterations | 0 | 0.0 |
| Successful | 30001 | 499.9 |
| **Goodput** (successful ≤ SLO) | 30001 | **499.9** |
| Successful but > SLO | 0 | 0.0 |
| Failed | 0 | 0.0 |
| ↳ timeouts | 0 | 0.0 |
| ↳ 5xx | 0 | 0.0 |
| ↳ unexpected 4xx | 0 | 0.0 |
| ↳ network errors | 0 | 0.0 |
| Failures produced by FlowShield: rejections (429/503/413…) | 0 | 0.0 |
| Failures produced by FlowShield: upstream errors (502/504) | 0 | 0.0 |

Goodput / offered: **100.0 %**

| Client latency (ms) | n | p50 | p95 | p99 | max |
|---|---:|---:|---:|---:|---:|
| All | 30001 | 3.1 | 5.5 | 10.2 | 32.4 |
| Successful | 30001 | 3.1 | 5.5 | 10.2 | 32.4 |
| Failed | 0 | – | – | – | – |

| Container | CPU avg % | CPU max % | Mem max (MiB) | samples |
|---|---:|---:|---:|---:|
| demo-backend | 59.3 | 128.7 | 140 | 30 |
| gateway | 26.7 | 42.4 | 48 | 30 |
| grafana | 0.9 | 6.0 | 91 | 30 |
| k6-bench | 36.3 | 102.8 | 454 | 29 |
| prometheus | 1.2 | 10.1 | 47 | 30 |

CPU % is relative to one core (100 % = one full core).

<details><summary>Timeline (5 s buckets, by completion time)</summary>

| t (s) | completed/s | success/s | goodput/s | timeouts/s | 5xx/s | dropped/s | p95 success (ms) |
|---:|---:|---:|---:|---:|---:|---:|---:|
| 0 | 495 | 495 | 495 | 0 | 0 | 0 | 6 |
| 5 | 500 | 500 | 500 | 0 | 0 | 0 | 5 |
| 10 | 500 | 500 | 500 | 0 | 0 | 0 | 6 |
| 15 | 500 | 500 | 500 | 0 | 0 | 0 | 12 |
| 20 | 500 | 500 | 500 | 0 | 0 | 0 | 4 |
| 25 | 500 | 500 | 500 | 0 | 0 | 0 | 5 |
| 30 | 500 | 500 | 500 | 0 | 0 | 0 | 4 |
| 35 | 500 | 500 | 500 | 0 | 0 | 0 | 6 |
| 40 | 500 | 500 | 500 | 0 | 0 | 0 | 5 |
| 45 | 500 | 500 | 500 | 0 | 0 | 0 | 5 |
| 50 | 500 | 500 | 500 | 0 | 0 | 0 | 5 |
| 55 | 500 | 500 | 500 | 0 | 0 | 0 | 5 |
| 60 | 6 | 6 | 6 | 0 | 0 | 0 | 4 |

</details>
