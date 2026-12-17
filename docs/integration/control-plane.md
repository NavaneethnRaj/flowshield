# Integration: gateways managed by the control plane

This guide covers putting an application behind a FlowShield gateway whose configuration comes
from the control plane (Phase 5). For a single gateway without a control plane, see
[`standalone.md`](standalone.md).

## 1. Start the environment

```bash
make dev        # generates .env and secrets/ on first run; starts gateway, control plane, backend, monitoring
```

- The control plane API is at `http://127.0.0.1:8090` (`/api/docs`).
- The bootstrap administrator is `admin`; the password is in `secrets/cp_admin_password`.
- A development gateway credential, `dev-gateway`, is in `secrets/cp_gateway_token`.

Switch the Compose gateway to control-plane mode:

```bash
GATEWAY_CONTROL_PLANE_URL=http://control-plane:8090 docker compose up -d --wait gateway
```

Until the first snapshot arrives, the gateway runs its local (bootstrap) configuration. After
that it runs the published configuration and keeps it across restarts: the last-known-good
snapshot is in the `gateway-state` volume.

## 2. Log in

```bash
CP=http://127.0.0.1:8090
TOKEN=$(curl -s -X POST $CP/api/v1/auth/login -H 'Content-Type: application/json' \
  -d "{\"username\":\"admin\",\"password\":\"$(cat secrets/cp_admin_password)\"}" \
  | python3 -c 'import sys,json;print(json.load(sys.stdin)["token"])')
H="Authorization: Bearer $TOKEN"
```

Create accounts for people instead of sharing `admin`. Operators edit and publish; viewers only
read.

```bash
curl -s -X POST $CP/api/v1/administrators -H "$H" -H 'Content-Type: application/json' \
  -d '{"username":"alice","password":"<a long passphrase>","role":"operator"}'
```

## 3. Register an application

The upstream host must be in `CP_ALLOWED_UPSTREAM_HOSTS` (control plane) **and** in the
gateway's `FLOWSHIELD_ALLOWED_UPSTREAM_HOSTS`.

```bash
curl -s -X POST $CP/api/v1/applications -H "$H" -H 'Content-Type: application/json' -d '{
  "name": "shop", "display_name": "Shop",
  "document": {
    "hostnames": ["shop.local"],
    "upstreams": [{"name": "api", "url": "http://demo-backend:8000", "default": true, "request_timeout": "10s",
                   "max_concurrency": 128, "concurrency": {"algorithm": "gradient", "latency_target": "250ms"}}],
    "policies":  [{"name": "interactive", "admission": "queue", "queue": {"max_length": 100, "max_wait": "250ms"}}],
    "workloads": [{"name": "web", "policy": "interactive", "default": true}],
    "routes":    [{"name": "slow", "path_prefix": "/api/slow", "rate_limit": {"rps": 200, "burst": 400}}]
  }}'
```

- **Hostnames** bind the application's routes to those `Host` values.
- An application **without** hostnames is the gateway's default application: it receives
  requests no other application's hostname matches.
- With no default application, unmatched requests get `404 no_route`.

## 4. Validate, publish, assign

```bash
curl -s -X POST $CP/api/v1/applications/shop/validate -H "$H"            # errors listed; nothing stored
curl -s -X POST $CP/api/v1/applications/shop/publish  -H "$H" -H 'Content-Type: application/json' -d '{"comment":"initial"}'
curl -s -X PUT  $CP/api/v1/gateways/dev-gateway/applications -H "$H" -H 'Content-Type: application/json' -d '["shop"]'
curl -s $CP/api/v1/gateways/dev-gateway -H "$H"   # instances[].in_sync == true once applied (≤ one poll interval)
curl -s -H 'Host: shop.local' http://127.0.0.1:8080/api/slow
```

For production gateways, create a credential per gateway or group:

```bash
curl -s -X POST $CP/api/v1/gateways -H "$H" -H 'Content-Type: application/json' -d '{"name":"edge-eu","applications":["shop"]}'
# → {"token": "fsg_…"}  shown once: give it to the gateway as FLOWSHIELD_CONTROL_PLANE_TOKEN_FILE
```

## 5. Change, roll back, audit

```bash
curl -s -X PUT $CP/api/v1/applications/shop/routes/slow -H "$H" -H 'Content-Type: application/json' \
  -d '{"name":"slow","path_prefix":"/api/slow","rate_limit":{"rps":50,"burst":100}}'
curl -s -X POST $CP/api/v1/applications/shop/publish -H "$H" -H 'Content-Type: application/json' -d '{}'
curl -s $CP/api/v1/applications/shop/versions/1/diff/2 -H "$H"
curl -s -X POST $CP/api/v1/applications/shop/rollback -H "$H" -H 'Content-Type: application/json' -d '{"version":1}'
curl -s "$CP/api/v1/audit?target_id=shop" -H "$H"
```

## 6. Running a gateway outside Compose

```bash
docker run -d --name flowshield -p 8080:8080 --network app-and-management \
  -e FLOWSHIELD_CONTROL_PLANE_URL=https://control-plane.internal:8090 \
  -e FLOWSHIELD_CONTROL_PLANE_TOKEN_FILE=/run/secrets/cp_gateway_token \
  -e FLOWSHIELD_ALLOWED_UPSTREAM_HOSTS=shop-api.internal \
  -e FLOWSHIELD_CONFIG_CACHE_FILE=/var/lib/flowshield/last-known-good.json \
  -v flowshield-state:/var/lib/flowshield -v ./cp_gateway_token:/run/secrets/cp_gateway_token:ro \
  flowshield-gateway:dev
```

Requirements:
- Outside development mode, the control plane URL must be `https`. Use
  `FLOWSHIELD_CONTROL_PLANE_CA_FILE` for a private CA.
- `FLOWSHIELD_ALLOWED_UPSTREAM_HOSTS` is mandatory. It bounds what the control plane can
  configure.

## 7. Behaviour during failures

| Situation | Gateway behaviour |
|---|---|
| Control plane or its database down | Keeps serving the active configuration; `/config` shows sync failures; polls back off to 60 s; readiness unaffected |
| Published configuration invalid for this gateway | Rejects it, keeps the previous one, reports `rejected` with the error (instance shows `degraded`) |
| Gateway restart while the control plane is down | Starts from the last-known-good cache (`source: cache`) |
| First start, no local upstream, no cache, control plane unreachable | **Fails closed**: `503 not_configured` for every request, `/readyz` 503, until a valid snapshot arrives |
| Control plane comes back | Gateway resynchronises; if the published revision equals the cached one, nothing is reloaded (`source` becomes `control_plane`) |

Gateway-side diagnostics, with the admin token: `GET :8081/config` and the metrics
`flowshield_config_sync_total`, `flowshield_config_reloads_total`,
`flowshield_config_active_info` and `flowshield_configured`.
