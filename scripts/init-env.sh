#!/usr/bin/env bash
# Creates .env from .env.example and fills empty secrets with random values.
# If .env already exists, only secrets missing from it are appended (generated);
# existing values are never changed.
set -euo pipefail
cd "$(dirname "$0")/.."
SECRETS=(DEMO_ADMIN_TOKEN GRAFANA_ADMIN_PASSWORD POSTGRES_PASSWORD)
rand() { head -c 32 /dev/urandom | od -An -tx1 | tr -d ' \n'; }
umask 077

# File secrets (mounted read-only into containers). The directory is private to
# the host user (0700); the file is 0644 so that the non-root container users
# of the gateway (65532) and Prometheus (65534) can read it through the mount.
mkdir -p secrets && chmod 700 secrets
file_secret() { # name, value-generator
  if [[ ! -s "secrets/$1" ]]; then
    "$2" > "secrets/$1"
    chmod 644 "secrets/$1"
    echo "created secrets/$1"
  fi
}
gateway_cred() { echo "fsg_$(rand)"; }
file_secret gateway_admin_token rand
file_secret cp_db_password rand          # control-plane PostgreSQL
file_secret cp_admin_password rand       # initial control-plane administrator
file_secret cp_gateway_token gateway_cred  # development gateway credential
if [[ -f .env ]]; then
  added=0
  for k in "${SECRETS[@]}"; do
    if ! grep -qE "^${k}=.+" .env; then
      sed -i "/^${k}=\$/d" .env
      echo "${k}=$(rand)" >> .env
      added=$((added + 1))
    fi
  done
  echo ".env exists; added $added missing secret(s), nothing else changed"
  exit 0
fi
while IFS= read -r line; do
  key=${line%%=*}
  if [[ "$line" == "$key=" ]] && printf '%s\n' "${SECRETS[@]}" | grep -qx "$key"; then
    echo "${line}$(rand)"
  else
    echo "$line"
  fi
done < .env.example > .env
echo "created .env with generated secrets (mode 600)"
