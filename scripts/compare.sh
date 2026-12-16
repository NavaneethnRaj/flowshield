#!/usr/bin/env bash
# Phase 2 comparison: the same k6 scenarios against
#   direct     k6 → demo-backend
#   proxy      k6 → gateway (non-binding limits: unrestricted reverse proxy)
#   fixed      k6 → gateway with a fixed concurrency limit (FIXED_LIMIT, default 16 = backend workers)
#   ratelimit  k6 → gateway with a static token bucket (RATE_LIMIT_RPS/BURST, default 300/30)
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
  export GATEWAY_RATE_LIMIT_RPS=0 GATEWAY_RATE_LIMIT_BURST=0 GATEWAY_MAX_CONCURRENCY=10000
  case $1 in
    direct)    export BENCH_TARGET_URL=http://demo-backend:8000 ;;
    proxy)     export BENCH_TARGET_URL=http://gateway:8080 ;;
    fixed)     export BENCH_TARGET_URL=http://gateway:8080 GATEWAY_MAX_CONCURRENCY=${FIXED_LIMIT:-16} ;;
    ratelimit) export BENCH_TARGET_URL=http://gateway:8080 GATEWAY_RATE_LIMIT_RPS=${RATE_LIMIT_RPS:-300} \
                      GATEWAY_RATE_LIMIT_BURST=${RATE_LIMIT_BURST:-30} ;;
    *) echo "unknown config $1" >&2; exit 2 ;;
  esac
}

for c in $CONFIGS; do
  apply "$c"
  echo "#### config: $c (target $BENCH_TARGET_URL, gateway max_concurrency=$GATEWAY_MAX_CONCURRENCY rate=$GATEWAY_RATE_LIMIT_RPS/$GATEWAY_RATE_LIMIT_BURST)"
  docker compose up -d --build --wait gateway >/dev/null
  OUT="$ROOT/$c" LABEL="$c" scripts/benchmark.sh
done

docker run --rm -u "$(id -u):$(id -g)" -v "$PWD/load-tests/analysis:/a:ro" -v "$PWD/$ROOT:/r" "$PY_IMAGE" \
  python -I /a/compare.py /r
# restore the development gateway configuration from .env
unset GATEWAY_RATE_LIMIT_RPS GATEWAY_RATE_LIMIT_BURST GATEWAY_MAX_CONCURRENCY BENCH_TARGET_URL
docker compose up -d --wait gateway >/dev/null
echo "==> comparison: $ROOT/COMPARISON.md"
