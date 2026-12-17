#!/usr/bin/env bash
# Runs k6 baseline scenarios against the demo backend and writes a report.
#
#   scripts/benchmark.sh                                  # all scenarios once
#   SCENARIOS="overload" RUNS=3 scripts/benchmark.sh      # repeatability check
#   BENCH_DURATION_SCALE=0.2 LABEL=quick scripts/benchmark.sh
#
# Output: docs/benchmarks/results/<UTC timestamp>-<LABEL>/
#   REPORT.md, metadata.md, and per scenario: report.md, analysis.json,
#   timeline.csv, endpoints.csv, summary.json, stats.jsonl, k6-stdout.txt,
#   k6.csv.gz (raw per-request samples; git-ignored because of size)
set -euo pipefail
cd "$(dirname "$0")/.."

SCENARIOS=${SCENARIOS:-"normal ramp spike overload mixed degradation recovery"}
RUNS=${RUNS:-1}
LABEL=${LABEL:-baseline}
PY_IMAGE=${PY_IMAGE:-python:3.14.11-slim-trixie}
OUT=${OUT:-docs/benchmarks/results/$(date -u +%Y-%m-%dT%H%MZ)-${LABEL}}
export HOST_UID HOST_GID
HOST_UID=$(id -u); HOST_GID=$(id -g)

scripts/init-env.sh >/dev/null
# Load .env, but explicitly exported variables (e.g. from compare.sh) take precedence.
overrides=$(export -p)
# shellcheck disable=SC1091
set -a; source .env; set +a
eval "$overrides"
[[ -n "${BENCH_DURATION_SCALE_OVERRIDE:-}" ]] && export BENCH_DURATION_SCALE=$BENCH_DURATION_SCALE_OVERRIDE

echo "==> starting environment"
services="demo-backend prometheus grafana"
[[ "${BENCH_TARGET_URL:-}" == *gateway* ]] && services="$services gateway"
docker compose up -d --build --wait $services >/dev/null

mkdir -p "$OUT"
{
  echo "# Benchmark environment"
  echo
  echo "- Started (UTC): $(date -u +%Y-%m-%dT%H:%M:%SZ)"
  echo "- Git commit: $(git rev-parse --short HEAD 2>/dev/null || echo 'none (uncommitted working tree)')"
  echo "- Working tree dirty: $([[ -n "$(git status --porcelain 2>/dev/null)" ]] && echo yes || echo no)"
  echo "- Host: $(uname -srm); CPU: $(grep -m1 'model name' /proc/cpuinfo | cut -d: -f2 | xargs) × $(nproc) logical; RAM: $(awk '/MemTotal/ {printf "%.1f GiB", $2/1048576}' /proc/meminfo)"
  echo "- Docker: $(docker version --format '{{.Server.Version}}'); Compose: $(docker compose version --short)"
  echo "- Images:"
  echo "- Target: \`${BENCH_TARGET_URL:-http://demo-backend:8000}\`"
  for img in flowshield-demo-backend:dev flowshield-gateway:dev grafana/k6:1.8.3 prom/prometheus:v3.17.0; do
    echo "  - \`$img\` → \`$(docker image inspect --format '{{.Id}}' "$img" 2>/dev/null | cut -c1-19)\`"
  done
  echo "- Scenarios: $SCENARIOS; runs per scenario: $RUNS"
  echo
  echo "## Configuration (non-secret values from .env)"
  echo
  echo '```'
  grep -E '^(DEMO_|BENCH_|BACKEND_|K6_)' .env | grep -vE 'TOKEN|PASSWORD|^BENCH_TARGET_URL' || true
  env | grep -E '^(GATEWAY_|BENCH_TARGET_URL|OVERHEAD_RPS)' | grep -vE 'TOKEN' | sort || true
  echo '```'
} > "$OUT/metadata.md"

# Controller time series from Prometheus (scrape interval 5 s) for convergence analysis.
capture_controller() {
  local dir=$1 start=$2 end=$3 out="{"
  local first=1
  for q in 'flowshield_concurrency_limit{scope="upstream:default"}' \
           'flowshield_concurrency_recommended{scope="upstream:default"}' \
           'flowshield_inflight{scope="upstream:default"}'; do
    enc=$(printf '%s' "$q" | od -An -tx1 | tr -d ' \n' | sed 's/../%&/g')
    body=$(docker compose exec -T prometheus wget -qO- \
      "http://127.0.0.1:9090/api/v1/query_range?query=$enc&start=$start&end=$end&step=5" || echo '{}')
    name=${q%%\{*}
    [[ $first == 1 ]] || out+=","
    out+="\"$name\":$body"; first=0
  done
  echo "$out}" > "$dir/controller.json"
}

sample_stats() {  # docker stats for this project's containers only
  while :; do
    docker stats --no-stream --format '{{json .}}' 2>/dev/null | grep '"Name":"flowshield-' >> "$1" || true
  done
}

for s in $SCENARIOS; do
  for ((i = 1; i <= RUNS; i++)); do
    dir="$OUT/$s"; [[ $RUNS -gt 1 ]] && dir="$OUT/$s-run$i"
    mkdir -p "$dir"
    echo "==> $s (run $i/$RUNS) → $dir"
    docker compose exec -T demo-backend python -m demo_backend.cli reset >/dev/null
    docker compose exec -T demo-backend python -m demo_backend.cli wait-idle 120 >/dev/null
    run_start=$(date +%s)
    sample_stats "$dir/stats.jsonl" & sampler=$!
    set +e
    K6_RESULTS_DIR="$PWD/$dir" docker compose --profile loadtest run --rm --name flowshield-k6-bench \
      k6 run --quiet --out "csv=/results/k6.csv.gz" "/load-tests/scenarios/$s.js" > "$dir/k6-stdout.raw" 2>&1
    rc=$?
    # k6 logs one warning line per failed request; keep a count, not the lines.
    failed_lines=$(grep -c 'msg="Request Failed"' "$dir/k6-stdout.raw" || true)
    { grep -v 'msg="Request Failed"' "$dir/k6-stdout.raw"; echo "[benchmark.sh] removed $failed_lines per-request 'Request Failed' warning lines"; } > "$dir/k6-stdout.txt"
    rm -f "$dir/k6-stdout.raw"
    set -e
    kill "$sampler" 2>/dev/null; wait "$sampler" 2>/dev/null || true
    if [[ "${BENCH_TARGET_URL:-}" == *gateway* ]]; then
      sleep 6  # let Prometheus scrape the final state
      capture_controller "$dir" "$run_start" "$(date +%s)"
    fi
    if [[ $rc -ne 0 ]]; then
      echo "k6 failed for $s (exit $rc); see $dir/k6-stdout.txt" >&2
      tail -20 "$dir/k6-stdout.txt" >&2
      exit $rc
    fi
    docker run --rm -u "$HOST_UID:$HOST_GID" -v "$PWD/load-tests/analysis:/a:ro" -v "$PWD/$dir:/r" \
      "$PY_IMAGE" python -I /a/analyze.py /r
    grep -E 'Goodput / offered' "$dir/report.md" | sed "s/^/    /"
  done
done

docker compose exec -T demo-backend python -m demo_backend.cli reset >/dev/null

{
  echo "# Benchmark report: $(basename "$OUT")"
  echo
  echo "Generated by \`scripts/benchmark.sh\`. Target: \`${BENCH_TARGET_URL:-http://demo-backend:8000}\`."
  echo "Methodology: [08-performance-objectives.md]($(realpath --relative-to="$OUT" docs/architecture/08-performance-objectives.md))."
  echo
  sed '1d' "$OUT/metadata.md"
  echo
  echo "## Summary"
  echo
  echo "| Scenario | Offered/s | Generated/s | Dropped | Success/s | Goodput/s | Goodput/offered | Timeouts | 5xx | FlowShield rejections | p50 ok (ms) | p99 ok (ms) | k6 CPU max % | backend CPU max % | gateway CPU max % |"
  echo "|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|"
  for d in "$OUT"/*/; do
    [[ -f "$d/analysis.json" ]] || continue
    docker run --rm -v "$PWD/load-tests/analysis:/a:ro" -v "$PWD/$d:/r:ro" "$PY_IMAGE" \
      python -I /a/analyze.py --summary-row /r "$(basename "$d")/report.md"
  done
  echo
  echo "Rates are averages over each whole run (including low-load phases); see each scenario's timeline for phase behaviour."
  echo
  for d in "$OUT"/*/; do [[ -f "$d/report.md" ]] && { cat "$d/report.md"; echo; }; done
} > "$OUT/REPORT.md"

echo "==> report: $OUT/REPORT.md"
