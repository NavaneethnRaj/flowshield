# 04 — Control Plane Architecture and Configuration Lifecycle

Status: **Baseline (Phase 0)** · Implementation phase: 5 · Last reviewed: 2026-12-16

## 1. Responsibilities

- Application registration (name, environment, upstream URL(s), owner).
- Policy (protection profile) management and per-endpoint overrides.
- Validation of configuration against the canonical schema.
- Immutable versioning, diff and rollback.
- Distribution of compiled configuration snapshots to gateways.
- Administrative authentication, role-based authorisation, audit logging.
- Tracking of gateway instances and the configuration version each one runs.

The control plane is **never** in the request path. If it is down, gateways
keep serving with their last-known-good configuration.

## 2. Internal structure (FastAPI service)

```mermaid
flowchart TB
    subgraph CPS[control-plane container]
        R[HTTP routers<br/>/api/v1/admin/*, /api/v1/gateway/*]
        AU[AuthN/AuthZ<br/>sessions or tokens + RBAC]
        S1[Application service]
        S2[Policy service]
        S3[Config compiler + validator]
        S4[Distribution service<br/>ETag / version]
        S5[Audit service]
        REPO[Repositories — SQLAlchemy]
    end
    DB[(PostgreSQL<br/>Alembic migrations)]
    R --> AU --> S1 & S2 & S4
    S1 & S2 --> S3
    S1 & S2 & S3 --> S5
    S1 & S2 & S3 & S4 & S5 --> REPO --> DB
```

Planned core entities: `Application`, `Upstream`, `Policy`, `EndpointRule`,
`ConfigVersion` (immutable, compiled JSON + hash), `GatewayInstance`,
`AdminUser`, `ApiCredential`, `AuditEvent`.

## 3. Configuration lifecycle

```mermaid
stateDiagram-v2
    [*] --> Draft: operator edits policy
    Draft --> Validated: schema + semantic validation passes
    Draft --> Draft: validation errors returned
    Validated --> Published: publish (creates immutable ConfigVersion N)
    Published --> Distributed: gateway pulls N (ETag mismatch)
    Distributed --> Active: gateway validates locally and atomically swaps
    Distributed --> Rejected: gateway-side validation fails → keeps N-1, reports error
    Active --> Superseded: version N+1 becomes active
    Active --> RolledBack: operator rolls back → publishes copy of N-k as N+1
    Superseded --> [*]
```

Rules:

1. **Immutable versions.** A published version is never edited. A rollback
   publishes a new version whose content equals an earlier one, so the history
   stays linear and auditable.
2. **Double validation.** The control plane validates before publishing, and the
   gateway validates again before applying (defence in depth, version skew).
3. **Atomic application.** The gateway builds a complete new snapshot (classifier
   tables, limit scopes, rate limiter settings) off the request path, then
   swaps one pointer. In-flight requests finish under the snapshot they
   started with.
4. **State carry-over.** On reload, the adaptive limit state of scopes whose identity
   (`application/upstream/class`) is unchanged is kept, clamped to the new
   `[min,max]`. New scopes start at their configured initial limit.
5. **Last-known-good.** The gateway MAY persist the last applied snapshot to a local
   file (volume) so that it can restart without the control plane.

## 4. Configuration distribution

```mermaid
sequenceDiagram
    autonumber
    participant G as Gateway
    participant CP as Control plane
    participant DB as PostgreSQL
    loop every poll_interval (default 10s, with jitter)
        G->>CP: GET /api/v1/gateway/config<br/>Authorization: Bearer <gateway token><br/>If-None-Match: "v42-hash"
        CP->>DB: latest published version for this gateway's application set
        alt unchanged
            CP-->>G: 304 Not Modified
        else new version
            CP-->>G: 200 {version: 43, hash, snapshot}
            G->>G: verify hash, validate, build, atomic swap
            G->>CP: POST /api/v1/gateway/status {instance, active_version: 43}
        end
    end
    Note over G,CP: CP unreachable → keep current snapshot, back off exponentially (cap 60s),<br/>expose flowshield_config_sync_failures_total and readyz stays OK
```

**Pull rather than push** (ADR-0004): gateways may run in networks the control plane
cannot reach. Pull makes the gateway the only party that changes its own state, and
a failed control plane cannot block gateways. Long-polling MAY later reduce
propagation latency without changing this ownership model.

## 5. Administrative security

- Admin API reachable only on the internal `mgmt` network; in development it is
  exposed through the dashboard bound to `127.0.0.1`.
- Password hashing with a modern KDF (argon2id or bcrypt); no default production
  credentials. The initial admin is bootstrapped from an environment-provided secret.
- Roles: `viewer` (read), `operator` (edit policies, publish), `admin` (users,
  credentials, applications).
- Gateway credentials are per-instance or per-group tokens, stored hashed, and
  scoped to the configuration-pull and status-report endpoints only.
- Every mutating admin action writes an `AuditEvent` (actor, action, target,
  before/after hash, timestamp, source IP). Secrets are never written to audit records.
