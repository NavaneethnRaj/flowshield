#!/usr/bin/env bash
# Comparison: the same k6 scenarios against
#   direct     k6 → demo-backend
#   proxy      k6 → gateway (non-binding limits: unrestricted reverse proxy)
#   fixed      k6 → gateway with a fixed concurrency limit (FIXED_LIMIT, default 16 = backend workers)
#   ratelimit  k6 → gateway with a static token bucket (RATE_LIMIT_RPS/BURST, default 300/30)
#   fixed256   k6 → gateway with the untuned binary default fixed limit (256)
#   aimd       k6 → gateway with AIMD (initial 8, min 2, max 256, latency target 250 ms)
#   gradient   k6 → gateway with the gradient controller (same bounds)
#   queue      gradient + a bounded FIFO queue for every request (Phase 4; 256 waiters, 250 ms max wait)
#   workloads  gradient + configs/bench/phase4-workloads.yaml (interactive/batch priorities, queues)
#
#   scripts/compare.sh                         # all configs × default scenarios
#   CONFIGS="direct proxy" SCENARIOS=overhead RUNS=3 scripts/compare.sh
set -euo pipefail
cd "$(dirname "$0")/.."
export SCENARIOS=${SCENARIOS:-"overhead normal spike overload"}
CONFIGS=${CONFIGS:-"direct proxy fixed ratelimit"}
export RUNS=${RUNS:-1}
ROOT=${ROOT:-docs/benchmarks/results/$(date -u +%Y-%m-%dT%H%MZ)-phase2-compare}
PY_IMAGE=${PY_IMAGE:-python:3.14.11-slim-trixie}
mkdir -p "$ROOT"

apply() {
  export GATEWAY_RATE_LIMIT_RPS=0 GATEWAY_RATE_LIMIT_BURST=0 GATEWAY_MAX_CONCURRENCY=10000 \
         GATEWAY_CONCURRENCY_ALGORITHM=fixed GATEWAY_CONCURRENCY_MODE=protect GATEWAY_INITIAL_CONCURRENCY=8 \
         GATEWAY_MIN_CONCURRENCY=2 GATEWAY_LATENCY_TARGET=${LATENCY_TARGET:-250ms} \
         GATEWAY_CONFIG_FILE= GATEWAY_ADMISSION= GATEWAY_QUEUE_MAX_LENGTH= GATEWAY_QUEUE_MAX_WAIT=
  case $1 in
    direct)    export BENCH_TARGET_URL=http://demo-backend:8000 ;;
    proxy)     export BENCH_TARGET_URL=http://gateway:8080 ;;
    fixed)     export BENCH_TARGET_URL=http://gateway:8080 GATEWAY_MAX_CONCURRENCY=${FIXED_LIMIT:-16} ;;
    fixed256)  export BENCH_TARGET_URL=http://gateway:8080 GATEWAY_MAX_CONCURRENCY=256 ;;
    aimd)      export BENCH_TARGET_URL=http://gateway:8080 GATEWAY_MAX_CONCURRENCY=256 GATEWAY_CONCURRENCY_ALGORITHM=aimd ;;
    gradient)  export BENCH_TARGET_URL=http://gateway:8080 GATEWAY_MAX_CONCURRENCY=256 GATEWAY_CONCURRENCY_ALGORITHM=gradient ;;
    observe)   export BENCH_TARGET_URL=http://gateway:8080 GATEWAY_MAX_CONCURRENCY=256 GATEWAY_CONCURRENCY_ALGORITHM=gradient \
                      GATEWAY_CONCURRENCY_MODE=observe ;;
    queue)     export BENCH_TARGET_URL=http://gateway:8080 GATEWAY_MAX_CONCURRENCY=256 GATEWAY_CONCURRENCY_ALGORITHM=gradient \
                      GATEWAY_ADMISSION=queue GATEWAY_QUEUE_MAX_LENGTH=256 GATEWAY_QUEUE_MAX_WAIT=250ms ;;
    workloads) export BENCH_TARGET_URL=http://gateway:8080 GATEWAY_MAX_CONCURRENCY=256 GATEWAY_CONCURRENCY_ALGORITHM=gradient \
                      GATEWAY_CONFIG_FILE=/etc/flowshield/bench/phase4-workloads.yaml ;;
    ratelimit) export BENCH_TARGET_URL=http://gateway:8080 GATEWAY_RATE_LIMIT_RPS=${RATE_LIMIT_RPS:-300} \
                      GATEWAY_RATE_LIMIT_BURST=${RATE_LIMIT_BURST:-30} ;;
    *) echo "unknown config $1" >&2; exit 2 ;;
  esac
}

for c in $CONFIGS; do
  apply "$c"
  echo "#### config: $c (target $BENCH_TARGET_URL, algorithm=$GATEWAY_CONCURRENCY_ALGORITHM max_concurrency=$GATEWAY_MAX_CONCURRENCY rate=$GATEWAY_RATE_LIMIT_RPS/$GATEWAY_RATE_LIMIT_BURST)"
  docker compose up -d --build --wait gateway >/dev/null
  OUT="$ROOT/$c" LABEL="$c" scripts/benchmark.sh
done

docker run --rm -u "$(id -u):$(id -g)" -v "$PWD/load-tests/analysis:/a:ro" -v "$PWD/$ROOT:/r" "$PY_IMAGE" \
  python -I /a/compare.py /r
# restore the development gateway configuration from .env
unset GATEWAY_RATE_LIMIT_RPS GATEWAY_RATE_LIMIT_BURST GATEWAY_MAX_CONCURRENCY BENCH_TARGET_URL \
      GATEWAY_CONCURRENCY_ALGORITHM GATEWAY_CONCURRENCY_MODE GATEWAY_INITIAL_CONCURRENCY GATEWAY_MIN_CONCURRENCY GATEWAY_LATENCY_TARGET \
      GATEWAY_CONFIG_FILE GATEWAY_ADMISSION GATEWAY_QUEUE_MAX_LENGTH GATEWAY_QUEUE_MAX_WAIT
docker compose up -d --wait gateway >/dev/null
echo "==> comparison: $ROOT/COMPARISON.md"
