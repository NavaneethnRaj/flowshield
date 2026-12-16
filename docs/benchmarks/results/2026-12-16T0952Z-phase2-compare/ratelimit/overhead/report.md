## overhead

Overhead: constant 500 req/s on /api/light (2 ms service time), well below capacity.

- Schedule: constant 500 req/s for 60s
- Target: `http://gateway:8080`
- SLO 500 ms · client timeout 2s · nominal capacity 320 req/s · duration scale 1 · run 60.2 s

| Measure | Count | Avg rate (/s) |
|---|---:|---:|
| Offered (iterations started + dropped) | 30001 | 498.1 |
| Generated requests | 30001 | 498.1 |
| Dropped iterations | 0 | 0.0 |
| Successful | 18025 | 299.3 |
| **Goodput** (successful ≤ SLO) | 17955 | **298.1** |
| Successful but > SLO | 70 | 1.2 |
| Failed | 11976 | 198.8 |
| ↳ timeouts | 0 | 0.0 |
| ↳ 5xx | 0 | 0.0 |
| ↳ unexpected 4xx | 11976 | 198.8 |
| ↳ network errors | 0 | 0.0 |
| Failures produced by FlowShield: rejections (429/503/413…) | 11976 | 198.8 |
| Failures produced by FlowShield: upstream errors (502/504) | 0 | 0.0 |

Goodput / offered: **59.8 %**

| Client latency (ms) | n | p50 | p95 | p99 | max |
|---|---:|---:|---:|---:|---:|
| All | 30001 | 2.9 | 5.1 | 264.4 | 900.3 |
| Successful | 18025 | 3.1 | 7.0 | 340.0 | 900.3 |
| Failed | 11976 | 0.2 | 0.7 | 6.3 | 109.8 |

| Container | CPU avg % | CPU max % | Mem max (MiB) | samples |
|---|---:|---:|---:|---:|
| demo-backend | 41.8 | 97.4 | 141 | 30 |
| gateway | 25.4 | 108.7 | 53 | 30 |
| grafana | 1.5 | 10.1 | 93 | 30 |
| k6-bench | 40.5 | 123.6 | 462 | 29 |
| prometheus | 1.3 | 6.1 | 45 | 30 |

CPU % is relative to one core (100 % = one full core).

<details><summary>Timeline (5 s buckets, by completion time)</summary>

| t (s) | completed/s | success/s | goodput/s | timeouts/s | 5xx/s | dropped/s | p95 success (ms) |
|---:|---:|---:|---:|---:|---:|---:|---:|
| 0 | 463 | 282 | 282 | 0 | 0 | 0 | 6 |
| 5 | 500 | 300 | 300 | 0 | 0 | 0 | 4 |
| 10 | 500 | 300 | 300 | 0 | 0 | 0 | 4 |
| 15 | 500 | 300 | 300 | 0 | 0 | 0 | 5 |
| 20 | 500 | 300 | 300 | 0 | 0 | 0 | 4 |
| 25 | 500 | 300 | 300 | 0 | 0 | 0 | 4 |
| 30 | 500 | 300 | 300 | 0 | 0 | 0 | 4 |
| 35 | 500 | 300 | 300 | 0 | 0 | 0 | 5 |
| 40 | 500 | 300 | 300 | 0 | 0 | 0 | 4 |
| 45 | 499 | 299 | 299 | 0 | 0 | 0 | 6 |
| 50 | 501 | 301 | 295 | 0 | 0 | 0 | 342 |
| 55 | 500 | 300 | 291 | 0 | 0 | 0 | 407 |
| 60 | 38 | 23 | 23 | 0 | 0 | 0 | 286 |

</details>
