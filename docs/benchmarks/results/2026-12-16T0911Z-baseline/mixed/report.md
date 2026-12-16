## mixed

Mixed workload (40% light, 20% slow, 10% cpu, 10% db, 8% external, 5% contention, 5% booking writes, 2% booking reads).

- Schedule: 96 req/s for 20s, ramp to 640 req/s over 120s, hold 20s
- SLO 500 ms · client timeout 2s · nominal capacity 320 req/s · duration scale 1 · run 160.2 s

| Measure | Count | Avg rate (/s) |
|---|---:|---:|
| Offered (iterations started + dropped) | 58854 | 367.4 |
| Generated requests | 58854 | 367.4 |
| Dropped iterations | 0 | 0.0 |
| Successful | 58854 | 367.4 |
| **Goodput** (successful ≤ SLO) | 58854 | **367.4** |
| Successful but > SLO | 0 | 0.0 |
| Failed | 0 | 0.0 |
| ↳ timeouts | 0 | 0.0 |
| ↳ 5xx | 0 | 0.0 |
| ↳ unexpected 4xx | 0 | 0.0 |
| ↳ network errors | 0 | 0.0 |

Goodput / offered: **100.0 %**

| Client latency (ms) | n | p50 | p95 | p99 | max |
|---|---:|---:|---:|---:|---:|
| All | 58854 | 30.5 | 117.3 | 180.8 | 302.8 |
| Successful | 58854 | 30.5 | 117.3 | 180.8 | 302.8 |
| Failed | 0 | – | – | – | – |

| Endpoint | Requests | Success | Goodput | Timeouts | 5xx | p95 success (ms) |
|---|---:|---:|---:|---:|---:|---:|
| `/api/bookings` | 2986 | 2986 | 2986 | 0 | 0 | 95.9 |
| `/api/bookings/events/{id}` | 1182 | 1182 | 1182 | 0 | 0 | 80.6 |
| `/api/contention` | 3002 | 3002 | 3002 | 0 | 0 | 90.2 |
| `/api/cpu` | 5829 | 5829 | 5829 | 0 | 0 | 94.0 |
| `/api/db` | 5836 | 5836 | 5836 | 0 | 0 | 109.4 |
| `/api/external` | 4671 | 4671 | 4671 | 0 | 0 | 177.9 |
| `/api/light` | 23560 | 23560 | 23560 | 0 | 0 | 84.8 |
| `/api/slow` | 11788 | 11788 | 11788 | 0 | 0 | 131.2 |

| Container | CPU avg % | CPU max % | Mem max (MiB) | samples |
|---|---:|---:|---:|---:|
| demo-backend | 62.6 | 187.2 | 135 | 79 |
| grafana | 1.0 | 9.8 | 93 | 79 |
| k6-bench | 27.5 | 116.2 | 704 | 78 |
| prometheus | 0.8 | 5.5 | 49 | 79 |

CPU % is relative to one core (100 % = one full core).

<details><summary>Timeline (5 s buckets, by completion time)</summary>

| t (s) | completed/s | success/s | goodput/s | timeouts/s | 5xx/s | dropped/s | p95 success (ms) |
|---:|---:|---:|---:|---:|---:|---:|---:|
| 0 | 91 | 91 | 91 | 0 | 0 | 0 | 101 |
| 5 | 96 | 96 | 96 | 0 | 0 | 0 | 101 |
| 10 | 96 | 96 | 96 | 0 | 0 | 0 | 101 |
| 15 | 96 | 96 | 96 | 0 | 0 | 0 | 101 |
| 20 | 106 | 106 | 106 | 0 | 0 | 0 | 101 |
| 25 | 129 | 129 | 129 | 0 | 0 | 0 | 101 |
| 30 | 152 | 152 | 152 | 0 | 0 | 0 | 101 |
| 35 | 174 | 174 | 174 | 0 | 0 | 0 | 101 |
| 40 | 197 | 197 | 197 | 0 | 0 | 0 | 101 |
| 45 | 220 | 220 | 220 | 0 | 0 | 0 | 101 |
| 50 | 242 | 242 | 242 | 0 | 0 | 0 | 101 |
| 55 | 265 | 265 | 265 | 0 | 0 | 0 | 101 |
| 60 | 288 | 288 | 288 | 0 | 0 | 0 | 101 |
| 65 | 310 | 310 | 310 | 0 | 0 | 0 | 101 |
| 70 | 332 | 332 | 332 | 0 | 0 | 0 | 101 |
| 75 | 357 | 357 | 357 | 0 | 0 | 0 | 101 |
| 80 | 378 | 378 | 378 | 0 | 0 | 0 | 101 |
| 85 | 400 | 400 | 400 | 0 | 0 | 0 | 101 |
| 90 | 424 | 424 | 424 | 0 | 0 | 0 | 101 |
| 95 | 445 | 445 | 445 | 0 | 0 | 0 | 101 |
| 100 | 470 | 470 | 470 | 0 | 0 | 0 | 101 |
| 105 | 492 | 492 | 492 | 0 | 0 | 0 | 101 |
| 110 | 514 | 514 | 514 | 0 | 0 | 0 | 101 |
| 115 | 537 | 537 | 537 | 0 | 0 | 0 | 101 |
| 120 | 555 | 555 | 555 | 0 | 0 | 0 | 101 |
| 125 | 586 | 586 | 586 | 0 | 0 | 0 | 105 |
| 130 | 601 | 601 | 601 | 0 | 0 | 0 | 106 |
| 135 | 623 | 623 | 623 | 0 | 0 | 0 | 117 |
| 140 | 628 | 628 | 628 | 0 | 0 | 0 | 176 |
| 145 | 654 | 654 | 654 | 0 | 0 | 0 | 212 |
| 150 | 643 | 643 | 643 | 0 | 0 | 0 | 132 |
| 155 | 634 | 634 | 634 | 0 | 0 | 0 | 122 |
| 160 | 37 | 37 | 37 | 0 | 0 | 0 | 185 |

</details>
