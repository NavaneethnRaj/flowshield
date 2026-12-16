#!/usr/bin/env bash
# Creates .env from .env.example and fills empty secrets with random values.
# Never overwrites an existing .env.
set -euo pipefail
cd "$(dirname "$0")/.."
if [[ -f .env ]]; then
  echo ".env exists; leaving it unchanged"
  exit 0
fi
rand() { head -c 32 /dev/urandom | od -An -tx1 | tr -d ' \n'; }
umask 077
while IFS= read -r line; do
  case "$line" in
    DEMO_ADMIN_TOKEN=|GRAFANA_ADMIN_PASSWORD=|POSTGRES_PASSWORD=) echo "${line}$(rand)" ;;
    *) echo "$line" ;;
  esac
done < .env.example > .env
echo "created .env with generated secrets (mode 600)"
