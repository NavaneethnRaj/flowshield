#!/usr/bin/env bash
# Integration checks for the Phase 1 environment. Starts the stack if needed.
#   scripts/smoke-test.sh            # full run (includes PostgreSQL profile)
#   SMOKE_DB=0 scripts/smoke-test.sh # skip the db profile stage
set -euo pipefail
cd "$(dirname "$0")/.."
SMOKE_DB=${SMOKE_DB:-1}
pass=0; fail=0
ok()  { echo "  PASS  $*"; pass=$((pass + 1)); }
bad() { echo "  FAIL  $*"; fail=$((fail + 1)); }
check() { local name=$1; shift; if "$@" >/dev/null 2>&1; then ok "$name"; else bad "$name"; fi; }

# Runs an HTTP request from inside the backend container (the backend has no
# published port) and prints "<status> <body>".
breq() {
  docker compose exec -T demo-backend python -I -c '
import os, sys, urllib.request, urllib.error
m, p = sys.argv[1], sys.argv[2]
body = sys.argv[3].encode() if len(sys.argv) > 3 else None
h = {"Content-Type": "application/json", "X-Admin-Token": os.environ.get("DEMO_ADMIN_TOKEN", "")}
if len(sys.argv) > 4: h["Idempotency-Key"] = sys.argv[4]
r = urllib.request.Request("http://127.0.0.1:8000" + p, method=m, data=body, headers=h)
try:
    with urllib.request.urlopen(r, timeout=10) as resp: print(resp.status, resp.read().decode())
except urllib.error.HTTPError as e: print(e.code, e.read().decode())
' "$@"
}
status_is() { [[ "$(breq "${@:2}" | cut -d' ' -f1)" == "$1" ]]; }
prom() { docker compose exec -T prometheus wget -qO- "http://127.0.0.1:9090/api/v1/query?query=$1"; }
export -f breq status_is prom

scripts/init-env.sh >/dev/null
echo "==> starting environment"
docker compose up -d --build --wait >/dev/null 2>&1

echo "==> containers"
for svc in gateway demo-backend prometheus grafana; do
  check "$svc healthy" bash -c "docker compose ps --format '{{.Service}} {{.Health}}' | grep -qx '$svc healthy'"
done
check "demo-backend has no published host port" bash -c '[[ -z "$(docker port "$(docker compose ps -q demo-backend)")" ]]'
check "demo-backend runs as non-root" bash -c "[[ \$(docker compose exec -T demo-backend id -u) != 0 ]]"
check "prometheus runs as non-root" bash -c "[[ \$(docker compose exec -T prometheus id -u) != 0 ]]"
check "grafana runs as non-root" bash -c "[[ \$(docker compose exec -T grafana id -u) != 0 ]]"
check "gateway runs as non-root" bash -c "[[ \$(docker inspect -f '{{.Config.User}}' \$(docker compose ps -q gateway)) == 65532:65532 ]]"
check "gateway admin port not published" bash -c '[[ -z "$(docker port "$(docker compose ps -q gateway)" 8081 2>/dev/null)" ]]'
check "demo-backend root filesystem read-only" bash -c "! docker compose exec -T demo-backend touch /app/x"

echo "==> backend endpoints"
check "/livez 200" status_is 200 GET /livez
check "/readyz 200" status_is 200 GET /readyz
for p in /api/light /api/slow /api/cpu /api/db /api/contention /api/external /api/bookings/events/1; do
  check "GET $p 200" status_is 200 GET "$p"
done
check "POST /api/bookings 201" status_is 201 POST /api/bookings '{"event_id":1,"quantity":1}'
check "GET /api/fail?status=503 → 503" status_is 503 GET "/api/fail?status=503"

echo "==> gateway"
GW="http://127.0.0.1:$(grep -E '^GATEWAY_HOST_PORT=' .env | cut -d= -f2 || echo 8080)"
check "GET through gateway → 200" bash -c "[[ \$(curl -s -o /dev/null -w '%{http_code}' $GW/api/light) == 200 ]]"
check "POST through gateway → 201" bash -c "[[ \$(curl -s -o /dev/null -w '%{http_code}' -X POST -H 'Content-Type: application/json' -d '{\"event_id\":1}' $GW/api/bookings) == 201 ]]"
check "upstream status propagated (503 from /api/fail)" bash -c "curl -s -D - -o /dev/null '$GW/api/fail?status=503' | grep -q '^HTTP/1.1 503' && ! curl -s -D - -o /dev/null '$GW/api/fail?status=503' | grep -qi x-flowshield-reject-reason"
check "absolute-form proxy request refused" bash -c "curl -s -o /dev/null -w '%{http_code}' --request-target 'http://example.com/' $GW | grep -qx 400"
check "concurrency limit → 503 concurrency_limit" bash -c "for i in \$(seq 40); do curl -s -o /dev/null -D - '$GW/api/slow?ms=1500' & done 2>/dev/null | grep -qi 'x-flowshield-reject-reason: concurrency_limit'; wait"
check "admin metrics require token" bash -c "docker run --rm --network flowshield_observability curlimages/curl:8.11.1 -s -o /dev/null -w '%{http_code}' http://gateway:8081/metrics | grep -qx 401"
admin_get() { docker run --rm --network flowshield_observability -v "$PWD/secrets/gateway_admin_token:/t:ro" curlimages/curl:8.11.1 \
  sh -c 'curl -s -H "Authorization: Bearer $(cat /t)" "http://gateway:8081$0"' "$1"; }
check "adaptive controller listed on /controllers" bash -c "$(declare -f admin_get); admin_get /controllers | grep -q '\"algorithm\": *\"gradient\"'"
check "metrics export flowshield_concurrency_limit" bash -c "$(declare -f admin_get); admin_get /metrics | grep -q '^flowshield_concurrency_limit{'"
check "circuit breaker listed and closed on /circuits" bash -c "$(declare -f admin_get); admin_get /circuits | grep -q '\"state\": *\"closed\"'"
check "default workload queue listed on /queues" bash -c "$(declare -f admin_get); admin_get /queues | grep -q '\"name\": *\"default\"'"
check "lifecycle terminal states exported" bash -c "$(declare -f admin_get); admin_get /metrics | grep -q '^flowshield_requests_terminal_total{'"

echo "==> fault injection"
check "admin requires token" bash -c "docker compose exec -T demo-backend python -I -c \"
import urllib.request, urllib.error
try: urllib.request.urlopen('http://127.0.0.1:8000/admin/status')
except urllib.error.HTTPError as e: raise SystemExit(0 if e.code == 401 else 1)
raise SystemExit(1)\""
check "set error_rate=1" status_is 200 PUT /admin/faults '{"error_rate":1.0}'
check "  → /api/light returns 500" status_is 500 GET /api/light
check "set unavailable" status_is 200 PUT /admin/faults '{"unavailable":true}'
check "  → /api/light returns 503" status_is 503 GET /api/light
check "  → /readyz returns 503" status_is 503 GET /readyz
check "set worker_capacity_factor=0.25 + downstream 0.5" status_is 200 PUT /admin/faults '{"worker_capacity_factor":0.25,"downstream_capacity_factor":0.5}'
check "  → status shows workers capacity 4" bash -c "docker compose exec -T demo-backend python -m demo_backend.cli status | grep -Eq '\"workers\": *\\{\"capacity\": *4'"
check "set latency_multiplier=20 (slow → ~1 s)" status_is 200 PUT /admin/faults '{"latency_multiplier":20,"duration_s":3}'
check "  → /api/slow takes ≥ 900 ms" bash -c "s=\$(date +%s%N); docker compose exec -T demo-backend python -m demo_backend.cli faults >/dev/null; \
   docker compose exec -T demo-backend python -I -c \"import urllib.request,time;t=time.time();urllib.request.urlopen('http://127.0.0.1:8000/api/slow');raise SystemExit(0 if time.time()-t>=0.9 else 1)\""
check "  → fault auto-expires after duration_s" bash -c "sleep 3.5; docker compose exec -T demo-backend python -m demo_backend.cli faults | grep -Eq '\"remaining_s\": *null'"
check "set ballast_mb=64 (memory exhaustion)" status_is 200 PUT /admin/faults '{"ballast_mb":64}'
check "clear faults" status_is 200 DELETE /admin/faults
check "  → /api/light returns 200" status_is 200 GET /api/light

echo "==> observability"
sleep 6  # one scrape interval + margin
check "prometheus target demo-backend up" bash -c "prom 'up%7Bjob%3D%22demo-backend%22%7D' | grep -q '\"1\"'"
check "prometheus target gateway up (bearer token)" bash -c "prom 'up%7Bjob%3D%22gateway%22%7D' | grep -q '\"1\"'"
check "prometheus has gateway rejections" bash -c "prom 'sum(flowshield_rejections_total)' | grep -q '\"value\"'"
check "prometheus has demo_http_requests_total samples" bash -c "prom 'sum(demo_http_requests_total)' | grep -q '\"value\"'"
check "prometheus has process CPU/memory metrics" bash -c "prom 'process_resident_memory_bytes%7Bjob%3D%22demo-backend%22%7D' | grep -q '\"value\"'"
check "prometheus saw injected 5xx" bash -c "prom 'sum(demo_http_requests_total%7Bstatus%3D~%225..%22%7D)' | grep -q '\"value\"'"
check "grafana dashboard provisioned" bash -c "docker compose exec -T grafana sh -c 'curl -sf -u \"\$GF_SECURITY_ADMIN_USER:\$GF_SECURITY_ADMIN_PASSWORD\" http://127.0.0.1:3000/api/dashboards/uid/flowshield-demo-backend' | grep -q 'Incoming traffic'"
check "grafana datasource healthy" bash -c "docker compose exec -T grafana sh -c 'curl -sf -u \"\$GF_SECURITY_ADMIN_USER:\$GF_SECURITY_ADMIN_PASSWORD\" http://127.0.0.1:3000/api/datasources/uid/prometheus/health' | grep -q OK"

echo "==> k6 scripts"
export HOST_UID HOST_GID; HOST_UID=$(id -u); HOST_GID=$(id -g)
for s in load-tests/scenarios/*.js; do
  check "k6 inspect $(basename "$s")" docker compose --profile loadtest run --rm --no-deps k6 inspect "/load-tests/scenarios/$(basename "$s")"
done

echo "==> graceful shutdown"
start=$(date +%s)
docker compose restart -t 15 demo-backend >/dev/null 2>&1
elapsed=$(( $(date +%s) - start ))
check "restart completed within grace period (${elapsed}s)" test "$elapsed" -lt 15
check "backend logged clean shutdown" bash -c "docker compose logs --since 30s demo-backend | grep -q 'demo backend stopped'"
docker compose up -d --wait demo-backend >/dev/null 2>&1

if [[ "$SMOKE_DB" == "1" ]]; then
  echo "==> database profile (PostgreSQL)"
  DEMO_DB_MODE=postgres docker compose --profile db up -d --wait postgres demo-backend >/dev/null 2>&1
  check "postgres healthy" bash -c "docker compose ps --format '{{.Service}} {{.Health}}' | grep -qx 'postgres healthy'"
  check "backend ready in postgres mode" bash -c 'for i in $(seq 30); do docker compose exec -T demo-backend python -m demo_backend.cli status 2>/dev/null | grep -Eq "\"db_ready\": *true" && exit 0; sleep 1; done; exit 1'
  check "reset in postgres mode" status_is 200 POST /admin/reset
  check "/api/db runs a real query" bash -c "breq GET /api/db | grep -q '\"mode\":\"postgres\"'"
  check "booking write in postgres → 201" status_is 201 POST /api/bookings '{"event_id":2,"quantity":1}'
  check "idempotent first write in postgres → 201" status_is 201 POST /api/bookings '{"event_id":3,"quantity":1}' smoke-key-1
  check "idempotent replay in postgres → 200" status_is 200 POST /api/bookings '{"event_id":3,"quantity":1}' smoke-key-1
  check "idempotency key reuse with other body → 409" status_is 409 POST /api/bookings '{"event_id":4,"quantity":1}' smoke-key-1
  docker compose up -d --wait demo-backend >/dev/null 2>&1   # back to simulated mode
  docker compose --profile db stop postgres >/dev/null 2>&1
  check "backend back in simulated mode" bash -c "docker compose exec -T demo-backend python -m demo_backend.cli status | grep -Eq '\"db_mode\": *\"simulated\"'"
fi

echo
echo "smoke test: $pass passed, $fail failed"
[[ $fail -eq 0 ]]
