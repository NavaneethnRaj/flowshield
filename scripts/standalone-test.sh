#!/usr/bin/env bash
# Verifies standalone deployment exactly as documented:
#   docker run ... -e FLOWSHIELD_UPSTREAM_URL=http://backend:8000 flowshield-gateway:dev
# in an isolated network with an unmodified HTTP application as "backend".
# Uses its own names/ports and removes everything afterwards.
set -euo pipefail
cd "$(dirname "$0")/.."
NET=fs-standalone-test-net
PORT=${STANDALONE_PORT:-18080}
pass=0; fail=0
ok()  { echo "  PASS  $*"; pass=$((pass + 1)); }
bad() { echo "  FAIL  $*"; fail=$((fail + 1)); }
cleanup() { docker rm -f fs-standalone-gw fs-standalone-backend fs-standalone-bad >/dev/null 2>&1 || true; docker network rm $NET >/dev/null 2>&1 || true; }
trap cleanup EXIT
cleanup

docker build -q -t flowshield-gateway:dev --target runtime gateway >/dev/null
docker build -q -t flowshield-demo-backend:dev --target runtime demo-backend >/dev/null
docker network create $NET >/dev/null
# "Existing application": any HTTP service. Production mode, no FlowShield-specific config.
docker run -d --name fs-standalone-backend --network $NET --network-alias backend \
  -e DEMO_ENV=production flowshield-demo-backend:dev >/dev/null

docker run -d \
  --name fs-standalone-gw \
  -p 127.0.0.1:$PORT:8080 \
  --network $NET \
  -e FLOWSHIELD_UPSTREAM_URL=http://backend:8000 \
  flowshield-gateway:dev >/dev/null

for _ in $(seq 60); do
  [[ "$(docker inspect -f '{{.State.Health.Status}}' fs-standalone-gw)" == healthy ]] && break; sleep 0.5
done
[[ "$(docker inspect -f '{{.State.Health.Status}}' fs-standalone-gw)" == healthy ]] && ok "gateway container healthy" || bad "gateway container healthy"
for _ in $(seq 60); do curl -sf -o /dev/null "http://127.0.0.1:$PORT/api/light" && break; sleep 0.5; done

code=$(curl -s -o /tmp/fs-standalone-body -w '%{http_code}' "http://127.0.0.1:$PORT/api/slow?ms=5")
[[ $code == 200 ]] && grep -q '"ok":true' /tmp/fs-standalone-body && ok "request proxied to existing application" || bad "request proxied ($code)"
code=$(curl -s -o /dev/null -w '%{http_code}' -X POST -H 'Content-Type: application/json' -d '{"event_id":1}' "http://127.0.0.1:$PORT/api/bookings")
[[ $code == 201 ]] && ok "POST with body proxied (201)" || bad "POST proxied ($code)"
[[ "$(docker inspect -f '{{.Config.User}}' fs-standalone-gw)" == 65532:65532 ]] && ok "runs as non-root (65532)" || bad "non-root user"
curl -s -m 2 -o /dev/null "http://127.0.0.1:8081/livez" 2>/dev/null && [[ "$(docker port fs-standalone-gw 8081 2>/dev/null)" != "" ]] \
  && bad "admin port must not be published" || ok "admin port not published"
docker run --rm --network $NET curlimages/curl:8.11.1 -sf http://fs-standalone-gw:8081/metrics 2>/dev/null | grep -q flowshield_requests_incoming_total \
  && ok "metrics reachable on internal network" || bad "metrics on internal network"

# Invalid configuration: the gateway must refuse to start.
docker run -d --name fs-standalone-bad --network $NET -e FLOWSHIELD_UPSTREAM_URL=http://169.254.169.254 flowshield-gateway:dev >/dev/null
sleep 2
[[ "$(docker inspect -f '{{.State.ExitCode}}' fs-standalone-bad)" == 2 ]] && ok "refuses to start with metadata-IP upstream (exit 2)" || bad "invalid config exit code"

start=$(date +%s); docker stop -t 30 fs-standalone-gw >/dev/null; el=$(( $(date +%s) - start ))
docker logs fs-standalone-gw 2>&1 | grep -q '"shutdown complete"' && [[ $el -lt 30 ]] && ok "graceful stop in ${el}s" || bad "graceful stop"

echo; echo "standalone test: $pass passed, $fail failed"; [[ $fail -eq 0 ]]
