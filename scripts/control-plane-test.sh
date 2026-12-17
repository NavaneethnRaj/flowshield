#!/usr/bin/env bash
# Phase 5 integration and failure tests: control plane + gateway in Docker.
#
#   scripts/control-plane-test.sh     (make test-cp-integration)
#
# Runs against the Compose stack. The gateway is switched to control-plane
# mode (GATEWAY_CONTROL_PLANE_URL) for the run and restored to the default
# (standalone) afterwards. Checks: migrations through Docker, RBAC,
# registration, publish → gateway apply, hostname isolation, invalid
# configurations (control plane and gateway side), rollback, reload under
# k6 load, control plane down, database down, gateway restart from the
# last-known-good cache, recovery, audit log.
set -euo pipefail
cd "$(dirname "$0")/.."
PY_IMAGE=${PYTHON_IMAGE:-python:3.14.11-slim-trixie}
pass=0; fail=0
STATE=$(mktemp -d)
trap 'rm -rf "$STATE"' EXIT
ok()  { echo "  PASS  $*"; pass=$((pass + 1)); }
bad() { echo "  FAIL  $*"; fail=$((fail + 1)); }
check() { local name=$1; shift; if "$@" >/dev/null 2>&1; then ok "$name"; else bad "$name"; fi; }

# One driver step (Python, inside the internal management network).
step() {
  local out rc=0
  out=$(docker run --rm -u "$(id -u):$(id -g)" --network flowshield_management \
    -v "$PWD/scripts/cp_integration.py:/t.py:ro" -v "$STATE:/state" -v "$PWD/secrets:/secrets:ro" \
    -e CP_ADMIN_USERNAME="${CP_ADMIN_USERNAME:-admin}" "$PY_IMAGE" python -I /t.py "$@" 2>&1) || rc=$?
  echo "$out"
  pass=$((pass + $(grep -c '  PASS  ' <<<"$out" || true)))
  fail=$((fail + $(grep -c '  FAIL  ' <<<"$out" || true)))
  if [[ $rc -ne 0 ]] && ! grep -q '  FAIL  ' <<<"$out"; then bad "step $1 crashed (exit $rc)"; fi
}
cp_container() { docker compose ps -aq "$1"; }

scripts/init-env.sh >/dev/null
export GATEWAY_CONTROL_PLANE_URL=http://control-plane:8090 GATEWAY_CONFIG_POLL_INTERVAL=2s
export CP_ALLOWED_UPSTREAM_HOSTS=demo-backend
echo "==> starting environment (gateway in control-plane mode)"
docker compose up -d --build --wait >/dev/null 2>&1
docker compose rm -sf gateway >/dev/null 2>&1
docker volume rm -f flowshield_gateway-state >/dev/null 2>&1 || true
docker compose up -d --wait gateway >/dev/null 2>&1

echo "==> containers and migrations"
for svc in control-plane control-plane-db gateway; do
  check "$svc healthy" bash -c "docker compose ps --format '{{.Service}} {{.Health}}' | grep -qx '$svc healthy'"
done
check "control-plane-migrate exited 0" bash -c "[[ \$(docker inspect -f '{{.State.ExitCode}}' $(cp_container control-plane-migrate)) == 0 ]]"
check "migration service is re-runnable (idempotent)" docker compose run --rm control-plane-migrate
check "database schema at head (alembic current)" bash -c \
  "docker compose run --rm --entrypoint alembic control-plane-migrate current 2>/dev/null | grep -q '0001 (head)'"
check "control plane runs as non-root" bash -c "[[ \$(docker compose exec -T control-plane id -u) != 0 ]]"
check "control plane root filesystem read-only" bash -c "! docker compose exec -T control-plane touch /app/x"
check "control-plane database not published" bash -c '[[ -z "$(docker port "$(docker compose ps -q control-plane-db)")" ]]'
check "control plane published on 127.0.0.1 only" bash -c \
  "docker port \$(docker compose ps -q control-plane) 8090 | grep -qx '127.0.0.1:${CP_HOST_PORT:-8090}'"
check "database unreachable from the gateway network" bash -c \
  "! docker run --rm --network flowshield_management $PY_IMAGE python -c \"import socket; socket.create_connection(('control-plane-db', 5432), 3)\""
check "OpenAPI document served" bash -c "curl -sf http://127.0.0.1:${CP_HOST_PORT:-8090}/api/openapi.json | grep -q '\"/api/v1/applications/{app}/publish\"'"

echo "==> authentication and authorization"
step setup
step authz
echo "==> registration, publish, distribution"
step register_publish
echo "==> invalid configuration"
step invalid_publish
step publish_v2
echo "==> gateway-side rejection (double validation)"
CP_ALLOWED_UPSTREAM_HOSTS=demo-backend,other-backend docker compose up -d --wait control-plane >/dev/null 2>&1
step gateway_rejects
docker compose up -d --wait control-plane >/dev/null 2>&1
echo "==> rollback"
step rollback

echo "==> reload under load (k6, 100 req/s, 6 publishes)"
docker compose --profile loadtest run --rm -e BASE_URL=http://gateway:8080 -e RELOAD_DURATION=45s \
  k6 run --quiet /load-tests/scenarios/reload.js >"$STATE/k6.log" 2>&1 &
k6pid=$!
sleep 5
step publish_many
if wait $k6pid; then ok "k6: every request succeeded during 6 configuration reloads"
else bad "k6 reload run failed"; tail -30 "$STATE/k6.log"; fi
grep -E "http_reqs|http_req_failed|checks" "$STATE/k6.log" | sed 's/^/        /' || true

echo "==> failure independence"
docker compose stop control-plane >/dev/null 2>&1
sleep 5
step traffic_ok
step sync_failing
docker compose stop control-plane-db >/dev/null 2>&1
docker start "$(cp_container control-plane)" >/dev/null
sleep 6
check "control plane reports the database unavailable (readyz 503)" bash -c \
  "[[ \$(curl -s -o /dev/null -w '%{http_code}' http://127.0.0.1:${CP_HOST_PORT:-8090}/readyz) == 503 ]]"
step traffic_ok
step sync_failing
echo "==> gateway restart while control plane database is down (last-known-good)"
docker compose restart gateway >/dev/null 2>&1
check "gateway healthy after restart" bash -c "for i in \$(seq 30); do docker compose ps --format '{{.Service}} {{.Health}}' | grep -qx 'gateway healthy' && exit 0; sleep 1; done; exit 1"
step gateway_status cache
step traffic_ok
echo "==> recovery"
docker compose start control-plane-db >/dev/null 2>&1
step resynced
step gateway_status control_plane
step traffic_ok
echo "==> audit"
step audit
step cleanup

echo "==> restoring the default (standalone) gateway"
unset GATEWAY_CONTROL_PLANE_URL GATEWAY_CONFIG_POLL_INTERVAL CP_ALLOWED_UPSTREAM_HOSTS
docker compose up -d --wait >/dev/null 2>&1
check "gateway healthy in standalone mode" bash -c "docker compose ps --format '{{.Service}} {{.Health}}' | grep -qx 'gateway healthy'"

echo
echo "control-plane integration: $pass passed, $fail failed"
[[ $fail -eq 0 ]]
