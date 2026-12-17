#!/usr/bin/env bash
# Throwaway PostgreSQL for the control-plane test suite (make test-control-plane).
#   scripts/cp-test-db.sh up     start it on its own network and wait until ready
#   scripts/cp-test-db.sh down   remove the container and the network (only these two)
set -euo pipefail
PG=flowshield-cp-test-pg
NET=flowshield-cp-test
case "${1:-}" in
  up)
    docker network create "$NET" >/dev/null
    docker run -d --rm --name "$PG" --network "$NET" -e POSTGRES_USER=cp -e POSTGRES_PASSWORD=cp-test \
      -e POSTGRES_DB=cp postgres:17.12-alpine3.25 >/dev/null
    for _ in $(seq 30); do
      docker exec "$PG" pg_isready -U cp -d cp >/dev/null 2>&1 && exit 0
      sleep 1
    done
    echo "test PostgreSQL did not become ready" >&2
    exit 1
    ;;
  down)
    docker container stop "$PG" >/dev/null 2>&1 || true   # started with --rm: stopping removes it
    docker network inspect "$NET" >/dev/null 2>&1 && docker network disconnect -f "$NET" "$PG" >/dev/null 2>&1 || true
    docker network inspect "$NET" >/dev/null 2>&1 && docker network remove "$NET" >/dev/null || true
    ;;
  *) echo "usage: $0 up|down" >&2; exit 2 ;;
esac
