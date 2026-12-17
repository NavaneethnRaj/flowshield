# Comparison: direct vs gateway configurations

Source: per-config reports in this directory (gradient, queue, workloads). Values are medians across runs when a scenario ran more than once (n shown).

Goodput = successful responses within the SLO. *Rejected* = responses produced by FlowShield (`X-FlowShield-Reject-Reason`). Latency is client-side (k6), in ms.

## burst

| Configuration | n | Offered/s | Goodput/s | Goodput/offered | Success p50 | Success p95 | Success p99 | Failed p50 | Failed p99 | Timeouts | 5xx | Rejected by FlowShield | Gateway CPU avg/max % | Gateway mem max MiB | Limit min/mean/max | Limit reversals |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| Gateway, gradient | 1 | 287 | 193 | 67.3 % | 54.6 | 108.2 | 127.0 | 0.4 | 6.7 | 0 | 11300 | 11300 | 28/78 | 80 | 29/31/33 | 11 |
| Gateway, gradient + bounded FIFO queue (256, 250 ms) | 1 | 287 | 210 | 73.3 % | 54.9 | 352.0 | 378.8 | 250.8 | 252.9 | 0 | 9210 | 9210 | 22/62 | 79 | 30/32/53 | 12 |
| Gateway, gradient + workloads (interactive high / batch low, queued) | 1 | 287 | 196 | 68.2 % | 52.8 | 106.3 | 111.5 | 0.3 | 0.9 | 0 | 10969 | 10969 | 19/42 | 79 | 31/33/33 | 10 |

## overload

| Configuration | n | Offered/s | Goodput/s | Goodput/offered | Success p50 | Success p95 | Success p99 | Failed p50 | Failed p99 | Timeouts | 5xx | Rejected by FlowShield | Gateway CPU avg/max % | Gateway mem max MiB | Limit min/mean/max | Limit reversals |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| Gateway, gradient | 1 | 639 | 290 | 45.4 % | 98.5 | 183.8 | 195.6 | 0.5 | 11.9 | 0 | 31423 | 31423 | 46/109 | 75 | 25/35/57 | 4 |
| Gateway, gradient + bounded FIFO queue (256, 250 ms) | 1 | 638 | 310 | 48.7 % | 341.2 | 349.7 | 353.1 | 250.9 | 252.0 | 0 | 29560 | 29560 | 37/63 | 78 | 27/28/30 | 8 |
| Gateway, gradient + workloads (interactive high / batch low, queued) | 1 | 639 | 309 | 48.4 % | 94.9 | 102.1 | 106.3 | 0.3 | 1.0 | 0 | 29733 | 29733 | 28/41 | 69 | 30/31/33 | 12 |

## priority

| Configuration | n | Offered/s | Goodput/s | Goodput/offered | Success p50 | Success p95 | Success p99 | Failed p50 | Failed p99 | Timeouts | 5xx | Rejected by FlowShield | Gateway CPU avg/max % | Gateway mem max MiB | Limit min/mean/max | Limit reversals |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| Gateway, gradient | 1 | 639 | 309 | 48.4 % | 96.7 | 103.6 | 121.9 | 0.2 | 0.9 | 0 | 39630 | 39630 | 22/42 | 62 | 8/30/33 | 13 |
| Gateway, gradient + bounded FIFO queue (256, 250 ms) | 1 | 638 | 289 | 45.4 % | 408.8 | 439.7 | 466.2 | 251.0 | 326.9 | 0 | 41889 | 41889 | 38/81 | 69 | 8/44/56 | 6 |
| Gateway, gradient + workloads (interactive high / batch low, queued) | 1 | 638 | 310 | 48.6 % | 339.4 | 361.5 | 376.2 | 250.7 | 251.5 | 0 | 39459 | 39459 | 20/32 | 64 | 8/31/34 | 8 |

## priority-no-guard

| Configuration | n | Offered/s | Goodput/s | Goodput/offered | Success p50 | Success p95 | Success p99 | Failed p50 | Failed p99 | Timeouts | 5xx | Rejected by FlowShield | Gateway CPU avg/max % | Gateway mem max MiB | Limit min/mean/max | Limit reversals |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| Gateway, gradient + workloads (interactive high / batch low, queued) | 1 | 638 | 308 | 48.2 % | 317.6 | 351.3 | 363.5 | 250.8 | 251.8 | 0 | 39757 | 39757 | 30/43 | 64 | 8/31/34 | 9 |

## Added latency of the gateway (unrestricted proxy − direct)

| Scenario | n (direct/proxy) | Δ p50 (ms) | Δ p95 (ms) | Δ p99 (ms) | direct p50/p99 | proxy p50/p99 |
|---|---:|---:|---:|---:|---:|---:|

Only meaningful where the backend is below capacity (overhead, normal); under overload the difference reflects queueing, not gateway cost.
