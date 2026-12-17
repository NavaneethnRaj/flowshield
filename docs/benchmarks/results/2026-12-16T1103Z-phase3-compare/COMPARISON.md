# Comparison: direct vs gateway configurations

Source: per-config reports in this directory (direct, ratelimit, fixed, fixed256, aimd, gradient, observe). Values are medians across runs when a scenario ran more than once (n shown).

Goodput = successful responses within the SLO. *Rejected* = responses produced by FlowShield (`X-FlowShield-Reject-Reason`). Latency is client-side (k6), in ms.

## overload

| Configuration | n | Offered/s | Goodput/s | Goodput/offered | Success p50 | Success p95 | Success p99 | Failed p50 | Failed p99 | Timeouts | 5xx | Rejected by FlowShield | Gateway CPU avg/max % | Gateway mem max MiB | Limit min/mean/max | Limit reversals |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| Direct to backend (unprotected) | 1 | 626 | 3 | 0.5 % | 1070.4 | 1916.4 | 1991.6 | 293.0 | 2001.5 | 27740 | 28727 | 0 | – | – | – | – |
| Gateway, static rate limit 300/s | 1 | 640 | 300 | 46.9 % | 51.3 | 54.3 | 103.6 | 0.2 | 0.8 | 0 | 0 | 30582 | 24/41 | 60 | 10000/10000/10000 | 0 |
| Gateway, fixed 16 (oracle-tuned) | 1 | 640 | 301 | 47.1 % | 51.2 | 55.2 | 61.8 | 0.2 | 2.4 | 0 | 30472 | 30472 | 25/86 | 64 | 16/16/16 | 0 |
| Gateway, fixed 256 (untuned default) | 1 | 634 | 3 | 0.5 % | 811.6 | 824.4 | 830.1 | 0.2 | 0.6 | 0 | 29227 | 29227 | 19/40 | 78 | 256/256/256 | 0 |
| Gateway, AIMD | 1 | 638 | 304 | 47.7 % | 210.6 | 251.1 | 309.3 | 0.3 | 6.6 | 0 | 30154 | 30154 | 32/101 | 67 | 8/63/79 | 8 |
| Gateway, gradient | 1 | 639 | 309 | 48.4 % | 97.3 | 125.7 | 131.8 | 0.2 | 0.5 | 0 | 29717 | 29717 | 17/30 | 61 | 8/30/35 | 8 |
| Gateway, gradient observe-only (limit = recommendation; enforced 256) | 1 | 634 | 3 | 0.5 % | 811.6 | 825.0 | 830.2 | 0.2 | 0.5 | 0 | 29251 | 29251 | 18/40 | 76 | 2/2/8 | 0 |

## degradation

| Configuration | n | Offered/s | Goodput/s | Goodput/offered | Success p50 | Success p95 | Success p99 | Failed p50 | Failed p99 | Timeouts | 5xx | Rejected by FlowShield | Gateway CPU avg/max % | Gateway mem max MiB | Limit min/mean/max | Limit reversals |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| Direct to backend (unprotected) | 1 | 224 | 105 | 46.8 % | 51.2 | 1203.5 | 1838.3 | 2000.1 | 2001.1 | 12426 | 3797 | 0 | – | – | – | – |
| Gateway, static rate limit 300/s | 1 | 224 | 105 | 46.9 % | 51.3 | 1201.4 | 1838.6 | 2000.1 | 2001.0 | 12403 | 3796 | 0 | 17/42 | 58 | 10000/10000/10000 | 0 |
| Gateway, fixed 16 (oracle-tuned) | 1 | 224 | 168 | 74.9 % | 55.0 | 136.4 | 203.5 | 0.4 | 23.1 | 0 | 8425 | 8425 | 29/100 | 58 | 16/16/16 | 0 |
| Gateway, fixed 256 (untuned default) | 1 | 224 | 133 | 59.5 % | 51.3 | 1741.2 | 1999.0 | 1999.9 | 2001.0 | 6148 | 5545 | 5545 | 13/26 | 72 | 256/256/256 | 0 |
| Gateway, AIMD | 1 | 224 | 184 | 82.2 % | 51.5 | 256.2 | 490.2 | 0.3 | 0.9 | 0 | 5802 | 5802 | 11/22 | 63 | 30/43/79 | 7 |
| Gateway, gradient | 1 | 224 | 185 | 82.7 % | 51.4 | 239.5 | 247.4 | 0.3 | 0.5 | 0 | 5823 | 5823 | 9/14 | 59 | 14/32/34 | 7 |
| Gateway, gradient observe-only (limit = recommendation; enforced 256) | 1 | 224 | 133 | 59.6 % | 51.2 | 729.8 | 1997.4 | 1999.9 | 2001.0 | 6718 | 5542 | 5542 | 13/25 | 65 | 2/15/27 | 2 |

## recovery

| Configuration | n | Offered/s | Goodput/s | Goodput/offered | Success p50 | Success p95 | Success p99 | Failed p50 | Failed p99 | Timeouts | 5xx | Rejected by FlowShield | Gateway CPU avg/max % | Gateway mem max MiB | Limit min/mean/max | Limit reversals |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| Direct to backend (unprotected) | 1 | 160 | 96 | 60.3 % | 51.1 | 124.9 | 1618.9 | 1999.7 | 2001.0 | 5469 | 5236 | 0 | – | – | – | – |
| Gateway, static rate limit 300/s | 1 | 160 | 97 | 60.3 % | 51.2 | 122.6 | 1628.4 | 1999.8 | 2001.0 | 5473 | 5228 | 0 | 10/29 | 40 | 10000/10000/10000 | 0 |
| Gateway, fixed 16 (oracle-tuned) | 1 | 160 | 107 | 66.8 % | 54.2 | 203.6 | 242.3 | 3.8 | 193.5 | 0 | 9564 | 5228 | 37/87 | 30 | 16/16/16 | 0 |
| Gateway, fixed 256 (untuned default) | 1 | 160 | 100 | 62.6 % | 51.8 | 170.4 | 1360.7 | 1.9 | 2001.0 | 4268 | 5904 | 1105 | 16/63 | 37 | 256/256/256 | 0 |
| Gateway, AIMD | 1 | 160 | 118 | 74.0 % | 51.6 | 241.5 | 253.7 | 0.9 | 2.4 | 0 | 7479 | 2681 | 11/50 | 27 | 2/22/33 | 3 |
| Gateway, gradient | 1 | 160 | 117 | 73.2 % | 51.2 | 238.7 | 251.7 | 0.9 | 1.6 | 0 | 7709 | 2909 | 7/14 | 26 | 2/20/34 | 5 |
| Gateway, gradient observe-only (limit = recommendation; enforced 256) | 1 | 160 | 100 | 62.8 % | 51.2 | 52.7 | 1462.1 | 1.2 | 2001.0 | 4229 | 5907 | 1107 | 9/21 | 38 | 2/16/27 | 3 |

## capacity-shift

| Configuration | n | Offered/s | Goodput/s | Goodput/offered | Success p50 | Success p95 | Success p99 | Failed p50 | Failed p99 | Timeouts | 5xx | Rejected by FlowShield | Gateway CPU avg/max % | Gateway mem max MiB | Limit min/mean/max | Limit reversals |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| Direct to backend (unprotected) | 1 | 476 | 0 | 0.0 % | 1006.3 | 1888.8 | 1973.2 | 3.2 | 2001.1 | 47012 | 58405 | 0 | – | – | – | – |
| Gateway, static rate limit 300/s | 1 | 476 | 0 | 0.0 % | 1055.5 | 1899.0 | 1975.0 | 692.8 | 2057.2 | 48198 | 15192 | 42010 | 90/210 | 85 | 10000/10000/10000 | 0 |
| Gateway, fixed 16 (oracle-tuned) | 1 | 480 | 184 | 38.2 % | 52.6 | 210.2 | 287.6 | 0.4 | 81.1 | 0 | 65201 | 65201 | 38/167 | 53 | 16/16/16 | 0 |
| Gateway, fixed 256 (untuned default) | 1 | 478 | 0 | 0.0 % | 809.8 | 831.5 | 1597.2 | 0.3 | 2001.0 | 14204 | 59406 | 54021 | 21/38 | 67 | 256/256/256 | 0 |
| Gateway, AIMD | 1 | 479 | 208 | 43.5 % | 232.6 | 252.8 | 377.4 | 0.2 | 0.6 | 0 | 59536 | 59536 | 14/26 | 53 | 17/47/80 | 22 |
| Gateway, gradient | 1 | 480 | 209 | 43.7 % | 115.5 | 245.0 | 251.7 | 0.2 | 0.4 | 0 | 59486 | 59486 | 13/24 | 51 | 18/28/40 | 14 |
| Gateway, gradient observe-only (limit = recommendation; enforced 256) | 1 | 478 | 0 | 0.0 % | 808.2 | 824.5 | 1647.0 | 0.2 | 2001.0 | 14208 | 59305 | 54156 | 18/29 | 65 | 2/5/18 | 0 |

## Added latency of the gateway (unrestricted proxy − direct)

| Scenario | n (direct/proxy) | Δ p50 (ms) | Δ p95 (ms) | Δ p99 (ms) | direct p50/p99 | proxy p50/p99 |
|---|---:|---:|---:|---:|---:|---:|

Only meaningful where the backend is below capacity (overhead, normal); under overload the difference reflects queueing, not gateway cost.
