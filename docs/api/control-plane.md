# Control Plane API (v1)

Base URL in development: `http://127.0.0.1:8090`. Interactive documentation: `/api/docs`.
The OpenAPI document is served at `/api/openapi.json`, and a committed copy is in
[`control-plane.openapi.json`](control-plane.openapi.json) (regenerate it with
`make cp-openapi`).

All bodies are JSON. Errors use `{"detail": ...}`. Every response carries `X-Request-Id`, and
`Cache-Control: no-store`.

## Authentication

```bash
TOKEN=$(curl -s -X POST http://127.0.0.1:8090/api/v1/auth/login -H 'Content-Type: application/json' \
  -d "{\"username\":\"admin\",\"password\":\"$(cat secrets/cp_admin_password)\"}" | python3 -c 'import sys,json;print(json.load(sys.stdin)["token"])')
curl -s -H "Authorization: Bearer $TOKEN" http://127.0.0.1:8090/api/v1/auth/me
```

| Method and path | Role | Purpose |
|---|---|---|
| `POST /api/v1/auth/login` | — | `{username, password}` → `{token, expires_at, administrator}` (rate limited, lockout) |
| `POST /api/v1/auth/logout` | any | Revoke the current session |
| `GET /api/v1/auth/me` | any | The authenticated administrator |
| `POST /api/v1/auth/password` | any | Change your password (revokes your other sessions) |
| `GET /api/v1/roles` | viewer+ | admin, operator, viewer |
| `GET/POST /api/v1/administrators`, `PATCH /api/v1/administrators/{id}` | admin | Create; change role, activation or password (sessions revoked) |

## Applications and drafts

| Method and path | Role | Purpose |
|---|---|---|
| `GET/POST /api/v1/applications` | viewer+ / operator+ | List; register (`name`, `display_name`, optional initial `document`) |
| `GET/PATCH/DELETE /api/v1/applications/{app}` | viewer+ / operator+ / admin | Metadata; deletion requires no gateway assignment |
| `GET/PUT /api/v1/applications/{app}/draft` | viewer+ / operator+ | Whole draft document (`?expected_draft_revision=`) |
| `GET/POST /api/v1/applications/{app}/{kind}` | viewer+ / operator+ | `kind` = `upstreams`, `routes`, `workloads`, `policies`, `budgets` |
| `GET/PUT/DELETE /api/v1/applications/{app}/{kind}/{name}` | viewer+ / operator+ | One draft entity (deleting a referenced entity → `409`) |

Application document (the draft and the `content` of a version):

```json
{
  "hostnames": ["shop.example.com"],
  "protection_mode": "protect",
  "upstreams": [{"name": "api", "url": "http://shop-api.internal:8000", "default": true,
                 "request_timeout": "15s", "max_concurrency": 200,
                 "concurrency": {"algorithm": "gradient", "latency_target": "250ms"},
                 "rate_limit": {"rps": 500, "burst": 1000},
                 "circuit_breaker": {"failure_ratio": 0.5, "open_duration": "5s"}}],
  "policies": [{"name": "interactive", "admission": "queue",
                "queue": {"max_length": 200, "max_wait": "300ms"}, "priority": "high"}],
  "budgets": [{"name": "db", "max_concurrency": 20}],
  "workloads": [{"name": "web", "policy": "interactive", "default": true},
                {"name": "checkout", "policy": "interactive", "budgets": [{"name": "db", "cost": 2}]}],
  "routes": [{"name": "checkout", "path_prefix": "/checkout/", "methods": ["POST"], "workload": "checkout"},
             {"name": "event", "path": "/events/{id}"}]
}
```

Field meanings and ranges are those of the gateway configuration
([`../architecture/10-gateway.md`](../architecture/10-gateway.md),
[`../architecture/12-traffic-management.md`](../architecture/12-traffic-management.md)).
Durations use Go syntax (`250ms`, `1m30s`). Entity names are lowercase `[a-z0-9_-]`, at most 32
characters.

## Configuration lifecycle

| Method and path | Role | Purpose |
|---|---|---|
| `POST /api/v1/applications/{app}/validate` | viewer+ | `{valid, errors[], content_hash, compiled}`; nothing is stored |
| `POST /api/v1/applications/{app}/publish` | operator+ | `{comment, expected_draft_revision?}` → `201` version; `422 {errors}` when invalid |
| `POST /api/v1/applications/{app}/rollback` | operator+ | `{version, comment?, restore_draft=true}` → `201` new version (copy) |
| `GET /api/v1/applications/{app}/versions` | viewer+ | History, newest first |
| `GET /api/v1/applications/{app}/versions/{v}` | viewer+ | Document and compiled fragment |
| `GET /api/v1/applications/{app}/versions/{a}/diff/{b}` | viewer+ | `{changes: [{path, change, old, new}]}`; `b` may be `draft` |

## Gateways (administration)

| Method and path | Role | Purpose |
|---|---|---|
| `GET /api/v1/gateways`, `GET /api/v1/gateways/{name}` | viewer+ | Applications, published revision, instances (`online`, `in_sync`, last ack) |
| `POST /api/v1/gateways` | admin | `{name, applications[]}` → credential `token` (**shown once**) |
| `PATCH /api/v1/gateways/{name}` | admin | `{description?, is_enabled?}` |
| `PUT /api/v1/gateways/{name}/applications` | admin | Set served applications (the combined snapshot must be valid) |
| `POST /api/v1/gateways/{name}/rotate-token` | admin | New credential; the old one stops working |
| `DELETE /api/v1/gateways/{name}` | admin | Delete the gateway and its credential |
| `GET /api/v1/gateways/{name}/snapshot` | viewer+ | Preview of the snapshot this gateway receives |

## Distribution (gateways only: `Authorization: Bearer fsg_…`)

| Method and path | Purpose |
|---|---|
| `POST /api/v1/gateway/register` | `{instance_id, gateway_version, hostname, schema_versions, active_revision, config_source}` |
| `GET /api/v1/gateway/config` | `200` envelope with `ETag: "<revision>"`; `304` when `If-None-Match` matches; `204` nothing published |
| `POST /api/v1/gateway/heartbeat` | `{instance_id, active_revision, config_source, status: ok, degraded or not_configured, last_error}` |
| `POST /api/v1/gateway/ack` | `{instance_id, revision, result: applied or rejected, error}` |

The snapshot envelope and schema are documented in
[`../../configs/schema/v1/README.md`](../../configs/schema/v1/README.md).

## Audit and health

| Method and path | Role | Purpose |
|---|---|---|
| `GET /api/v1/audit?limit=&before_id=&action=&target_type=&target_id=&actor_name=` | admin | Newest first; keyset pagination |
| `GET /healthz` | — | Liveness |
| `GET /readyz` | — | `503` when the database is unreachable |

## Status codes

| Code | Meaning |
|---|---|
| `401` | Missing, invalid or expired token (`WWW-Authenticate: Bearer`) |
| `403` | Role insufficient (audited), or client network not allowed |
| `409` | Name or hostname conflict, draft changed (`expected_draft_revision`), entity still referenced, application still assigned |
| `422` | Invalid input or configuration (`detail.errors` lists every problem) |
| `429` | Rate limited (`Retry-After`) |
