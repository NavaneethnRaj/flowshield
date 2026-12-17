# Benchmark environment

- Started (UTC): 2026-12-17T06:06:58Z
- Git commit: b2d6707
- Working tree dirty: yes
- Host: Linux 6.8.0-149-generic x86_64; CPU: 12th Gen Intel(R) Core(TM) i5-1235U × 12 logical; RAM: 23.2 GiB
- Docker: 29.10.1; Compose: 5.8.1
- Images:
- Target: `http://gateway:8080`
  - `flowshield-demo-backend:dev` → `sha256:fdfaaac242fc`
  - `flowshield-gateway:dev` → `sha256:ec125ad7a54a`
  - `grafana/k6:1.8.3` → `sha256:c24732bf4220`
  - `prom/prometheus:v3.17.0` → `sha256:6b80d1bfeb23`
- Scenarios: priority; runs per scenario: 1

## Configuration (non-secret values from .env)

```
DEMO_ENV=development
DEMO_WORKERS=16              # worker slots; each /api request holds one
DEMO_MAX_QUEUE=2000          # max requests waiting for a worker (beyond → 503)
DEMO_QUEUE_TIMEOUT_MS=30000  # max wait for a worker
DEMO_LIGHT_MS=2
DEMO_SLOW_MS=50              # /api/slow service time → capacity ≈ WORKERS/SLOW_MS = 320 req/s
DEMO_CPU_WORKERS=2
DEMO_CPU_ITERATIONS=20000
DEMO_DB_MODE=simulated       # simulated | postgres (needs: docker compose --profile db)
DEMO_DB_POOL_SIZE=8
DEMO_DB_QUERY_MS=30
DEMO_DB_ROWS=200000
DEMO_SHARED_RESOURCE_SLOTS=1
DEMO_CONTENTION_MS=10
DEMO_DOWNSTREAM_CAPACITY=8
DEMO_DOWNSTREAM_MS=100
DEMO_DOWNSTREAM_TIMEOUT_MS=1000
DEMO_BOOKING_EVENTS=100
DEMO_BOOKING_SEATS_PER_EVENT=100000
DEMO_MAX_BALLAST_MB=256
BACKEND_CPU_LIMIT=2
BACKEND_MEMORY_LIMIT=512m
K6_CPU_LIMIT=4
K6_MEMORY_LIMIT=4g
BENCH_CAPACITY_RPS=320       # nominal /api/slow capacity used to scale scenario rates
BENCH_SLO_MS=500             # latency objective for goodput
BENCH_REQUEST_TIMEOUT=2s     # client patience
BENCH_DURATION_SCALE=1       # <1 shortens every scenario (e.g. 0.25 for a smoke run)
BENCH_MAX_VUS=3000
BENCH_TARGET_URL=http://gateway:8080
GATEWAY_ADMISSION=
GATEWAY_CONCURRENCY_ALGORITHM=gradient
GATEWAY_CONCURRENCY_MODE=protect
GATEWAY_CONFIG_FILE=/etc/flowshield/bench/phase4-workloads.yaml
GATEWAY_INITIAL_CONCURRENCY=8
GATEWAY_LATENCY_TARGET=250ms
GATEWAY_MAX_CONCURRENCY=256
GATEWAY_MIN_CONCURRENCY=2
GATEWAY_QUEUE_MAX_LENGTH=
GATEWAY_QUEUE_MAX_WAIT=
GATEWAY_RATE_LIMIT_BURST=0
GATEWAY_RATE_LIMIT_RPS=0
```
