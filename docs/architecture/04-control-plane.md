# 04 — Control Plane Architecture and Configuration Lifecycle

Status: **Implemented (Phase 5)** · Last reviewed: 2026-12-17 ·
Decisions: [ADR-0002](../adr/0002-fastapi-for-control-plane.md), [ADR-0004](../adr/0004-data-plane-control-plane-separation.md),
[ADR-0017](../adr/0017-configuration-distribution-and-hot-reload.md), [ADR-0018](../adr/0018-control-plane-security-model.md),
[ADR-0019](../adr/0019-control-plane-data-model-and-versioning.md)

## 1. Responsibilities

- Application registration: name, hostnames, upstreams, routes, timeouts, protection mode,
  concurrency, queue, rate-limit and circuit-breaker policies (FR-CP-01, FR-CP-02).
- Validation with the gateway's rules, through a shared versioned schema and fixtures (FR-CP-03).
- Immutable versions, diff, atomic activation and rollback (FR-CP-04).
- Authenticated, versioned pull distribution to gateways (FR-CP-05).
- Administrator authentication and roles (viewer, operator, admin) (FR-CP-06).
- Append-only audit log (FR-CP-07).
- Tracking of gateway instances, their active revision and acknowledgements (FR-CP-08).

The control plane is **never** in the request path. When it, or its database, is down, gateways
keep serving with their last-known-good configuration (verified by `make test-cp-integration`).

## 2. Components (`control-plane/`, FastAPI)

```mermaid
flowchart TB
    subgraph CPS[control-plane container]
        MW[Middleware<br/>client network allowlist · rate limits · request IDs · security headers]
        AUTH[routers/auth + deps<br/>Argon2id · sessions · RBAC]
        APPS[routers/applications<br/>drafts · entity CRUD · validate · publish · rollback · diff]
        GWS[routers/gateways<br/>credentials · assignment · instances]
        DIST[routers/distribution<br/>register · config · heartbeat · ack]
        AUD[routers/audit_log]
        SVC[services · draft · compiler<br/>snapshot.validate = gateway rules]
        ORM[models — SQLAlchemy 2]
    end
    DB[(PostgreSQL 17<br/>Alembic migrations)]
    MIG[control-plane-migrate<br/>alembic upgrade head + bootstrap]
    MW --> AUTH & APPS & GWS & DIST & AUD
    APPS & GWS & DIST --> SVC --> ORM
    AUTH & AUD --> ORM --> DB
    MIG --> DB
```

| Module | Role |
|---|---|
| `settings.py` | `CP_*` environment; secrets from `*_FILE` |
| `models.py`, `migrations/` | Tables, constraints, indexes; Alembic `0001` (roles seeded, audit trigger) |
| `spec.py`, `draft.py` | Application document (API shape) ↔ draft tables |
| `snapshot/` | Snapshot schema v1 (Pydantic) and the semantic validator that mirrors the gateway |
| `compiler.py` | Application → namespaced fragment → gateway snapshot; canonical bytes and revision |
| `services.py` | Validate, publish (atomic activation), gateway snapshot checks, diff, snapshot cache |
| `security.py`, `deps.py`, `ratelimit.py`, `audit.py` | Hashing and tokens, auth dependencies, limiters, audit writer |
| `cli.py` | `health`, `bootstrap`, `export-schema`, `export-openapi` |

## 3. Data model

```mermaid
erDiagram
    roles ||--o{ administrators : has
    administrators ||--o{ admin_sessions : opens
    applications ||--o{ application_hostnames : "maps"
    applications ||--o{ upstreams : draft
    applications ||--o{ protection_policies : draft
    applications ||--o{ budgets : draft
    applications ||--o{ workloads : draft
    applications ||--o{ routes : draft
    protection_policies ||--o{ workloads : "policy of"
    workloads ||--o{ workload_budgets : uses
    budgets ||--o{ workload_budgets : "used by"
    upstreams ||--o{ routes : "target of"
    workloads ||--o{ routes : "class of"
    applications ||--o{ config_versions : "published as"
    applications |o--o| config_versions : "active_version_id"
    gateways ||--o{ gateway_applications : serves
    applications ||--o{ gateway_applications : "served by"
    gateways ||--o{ gateway_instances : runs
    gateway_instances ||--o{ gateway_sync_events : reports
```

- Constraints:
  - CHECKs on names, enumerations and ranges;
  - unique `(application_id, name)` for every draft entity;
  - a globally unique hostname;
  - a partial unique index for one default upstream and one default workload per application;
  - unique `(application_id, version)`;
  - unique token hashes.
- The audit log (`audit_events`) is append-only by trigger.
- Indexes:
  - foreign keys;
  - `audit_events (occurred_at)`, `(action)`, `(target_type, target_id)`, `(actor_type, actor_name)`;
  - `gateway_instances (last_seen_at)`;
  - `config_versions (application_id, created_at)`;
  - active sessions.

## 4. Configuration lifecycle

```mermaid
stateDiagram-v2
    [*] --> Draft: register application / edit entities / PUT draft
    Draft --> Draft: edit (draft_revision + 1)
    Draft --> Validated: POST validate (nothing stored)
    Draft --> Rejected: POST publish with any error, all listed, active version unchanged
    Draft --> Active: POST publish creates immutable version N, activated in the same transaction
    Active --> Distributed: gateway pulls (ETag differs)
    Distributed --> Applied: gateway validates, swaps atomically, persists LKG, ack applied
    Distributed --> GatewayRejected: gateway validation fails, keeps previous, ack rejected
    Active --> Superseded: version N+1 published
    Active --> RolledBack: POST rollback to k publishes a copy of version k as N+1, draft restored
```

Rules:
1. **Immutable versions.** A version is never edited. Rollback publishes a copy, so history stays
   linear.
2. **Validation before activation.** Publishing validates:
   - the application alone (references, then the compiled snapshot against the gateway's rules);
   - every gateway snapshot it is part of (for example, at most one application without
     hostnames per gateway; upstream and route ceilings).
3. **Atomic activation.** `INSERT config_versions` and `UPDATE applications.active_version_id`
   commit together, under a row lock on the application.
4. **Double validation.** Each gateway validates again against its own local settings, and can
   reject a snapshot the control plane accepted (for example, when its upstream allowlist is
   narrower).
5. **Optimistic concurrency.** `expected_draft_revision` on `PUT /draft` and on publish refuses
   to act on a draft that changed since it was reviewed.

## 5. Compilation (application → gateway snapshot)

- **Namespacing.** Names become `<application>.<name>` (application ≤ 30 characters, entity
  ≤ 32), so applications never collide in a gateway.
- **Hostnames.** Every route of an application with hostnames gets those hosts, and the
  application gets a catch-all route `<app>._default` (`/`).
- **Default application.** At most one application per gateway may have no hostnames. It
  receives unmatched requests: its default upstream goes first, `unmatched_route: default`.
  Without one, `unmatched_route: reject`, and unknown hosts get `404 no_route`.
- **Self-contained upstream limits.** Upstream concurrency is always explicit (default
  `gradient`, `max_limit` = `max_concurrency` or 256).
- **Protection mode.** `protection_mode: observe` switches every concurrency scope of the
  application to observe mode.
- **Defaults.** Routes without an upstream or workload use the application's default (flagged,
  or the first upstream / an implicit `<app>.default` workload).

## 6. Distribution

```mermaid
sequenceDiagram
    autonumber
    participant G as Gateway (cpsync)
    participant CP as Control plane
    participant DB as PostgreSQL
    G->>CP: POST /api/v1/gateway/register (Bearer fsg_…)
    loop every poll_interval ±10 % (default 10 s)
        G->>CP: GET /api/v1/gateway/config<br/>If-None-Match: "<revision>"
        CP->>DB: active versions of this gateway's applications
        alt nothing published
            CP-->>G: 204
        else unchanged
            CP-->>G: 304
        else new revision
            CP-->>G: 200 {schema_version, revision = sha256(config bytes), applications, config}
            G->>G: verify hash → merge into local config → Validate → build snapshot → atomic swap → persist LKG
            G->>CP: POST /ack {revision, applied | rejected, error}
        end
        G->>CP: POST /heartbeat {active_revision, source, status}
    end
    Note over G,CP: errors → keep the active configuration, back off ×2 up to 60 s,<br/>flowshield_config_sync_total{result="error"}, readiness unaffected
```

The gateway side is [`10-gateway.md`](10-gateway.md) §10 and ADR-0017.

## 7. Administrative security (summary of ADR-0018)

| Control | Implementation |
|---|---|
| Authentication | Argon2id passwords; `POST /auth/login` → opaque `fss_` token (SHA-256 at rest), 8 h expiry, logout and revocation |
| Lockout | 5 failures → 15 min (database-enforced); dummy-hash timing for unknown users |
| Authorization | viewer (read), operator (+ drafts, publish, rollback), admin (+ gateways, credentials, administrators, audit, delete applications); denials audited |
| Gateway credentials | `fsg_` token, hashed, rotate or disable; valid only on `/api/v1/gateway/*` |
| Audit | append-only (trigger); actor, action, target, outcome, IP, request ID; secrets redacted |
| Rate limits | login 10/min, admin API 20/s (burst 60), gateway API 5/s (burst 30), per client IP |
| Network | `CP_ALLOWED_CLIENT_CIDRS`; `X-Forwarded-For` only from `CP_TRUSTED_PROXIES`; published on 127.0.0.1; database on an internal network |
| Secrets | files (`*_FILE`), generated by `scripts/init-env.sh`; no default credentials |
| Destinations | control-plane allowlist and link-local block, then each gateway's local allowlist and dial-time link-local check |

## 8. Deployment

Compose services:
- `control-plane-db` (PostgreSQL 17, volume `cpdata`, network `cp-data` only);
- `control-plane-migrate` (one-shot `alembic upgrade head` plus idempotent bootstrap);
- `control-plane` (2 uvicorn workers, read-only root filesystem, non-root, health check,
  `127.0.0.1:8090`, networks `management`, `cp-data`, `dev-access`).

The gateway joins `management` and pulls when `GATEWAY_CONTROL_PLANE_URL` is set. By default it
stays standalone, so Phase 2–4 workflows are unchanged. The API reference is
[`../api/control-plane.md`](../api/control-plane.md); the integration guide is
[`../integration/control-plane.md`](../integration/control-plane.md).
