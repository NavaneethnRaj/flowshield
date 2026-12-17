# Phase 5 — Implementation Plan: Control plane and configuration management

_Written 2026-12-17, before implementation (AGENTS.md A.1)._

## 0. Inputs reviewed

- AGENTS.md, PROJECT_STATUS.md, the Phase 4 completion report and the ADR index.
- ADR-0002 (FastAPI control plane), ADR-0004 (data/control plane separation; pull model;
  gateway-local safety ceilings), ADR-0007 (no synchronous DB in the request path) and ADR-0010
  (conservative failure).
- 04-control-plane (entities, lifecycle state machine, pull sequence, admin security).
- 06-failure-scenarios F-08 (control plane unreachable) and F-09 (invalid configuration).
- Requirements FR-CP-01…08 and FR-DP-18/19.
- Threat model (admin authentication, SSRF / upstream destinations).
- Gateway code:
  - `config`: strict YAML loader and `Validate`;
  - `gateway`: `New` builds everything once, so there is no reload path yet;
  - `control`, `queue`, `circuit` and `admission` (state that must survive a reload).
- Compose: the existing `postgres` service (profile `db`) is the demo backend's *simulated
  customer database*. It is not reused for management data.

## 1. Scope (from the phase prompt)

| # | Area | Deliverable |
|---|---|---|
| 1 | FastAPI service | `control-plane/` with modules for auth, administrators, applications (upstreams, hostnames, routes, workloads, policies, budgets), gateways, configuration lifecycle, distribution and audit. OpenAPI at `/api/openapi.json`, docs at `/api/docs`. |
| 2 | Persistence | PostgreSQL 17 + SQLAlchemy 2 + Alembic. Tables: roles, administrators, admin_sessions, applications, application_hostnames, upstreams, routes, workloads, protection_policies, budgets, config_versions, gateways, gateway_applications, gateway_instances, gateway_sync_events, audit_events. Constraints: FKs, unique names, CHECKs, partial indexes, and an append-only audit trigger. |
| 3 | Application registration | Name, hostnames, upstreams (URL, timeouts, preserve_host), routes, protection mode (protect/observe), concurrency, queue and rate-limit policies, circuit breakers. Multiple applications are isolated by hostname. |
| 4 | Lifecycle | Draft (table state) → validate → publish (immutable `config_versions` row; atomic activation in one transaction) → history → diff → rollback (a new version copied from an old one; the draft is restored). Invalid drafts are rejected with every error listed. |
| 5 | Shared schema | Versioned gateway snapshot schema `v1`: Pydantic models → `configs/schema/v1/gateway-snapshot.schema.json`. Shared valid/invalid fixtures are run by **both** the Python validator and the Go gateway. |
| 6 | Distribution | Per-gateway credentials (stored hashed). The gateway sends `register`, `GET config` (ETag / `If-None-Match`, 304), `heartbeat` and `ack` (applied / rejected + error). The gateway polls periodically with jitter and exponential back-off. The snapshot hash is verified over the exact bytes. |
| 7 | Gateway hot reload | Atomic runtime swap (one pointer). In-flight and queued requests finish under the objects they hold. Scopes whose identity is unchanged keep their limiters (in-flight accounting), controllers (adaptive state, or the limit carried over and clamped), breakers, buckets, client tables and transports. Superseded controllers are retired so they never touch a shared limiter. |
| 8 | Failure independence | The last-known-good snapshot is persisted atomically to a volume and used on restart when the control plane is down. CP or DB down, sync errors and invalid snapshots all leave the current config in place. Cold start with no valid config: fail closed (`503 not_configured`; readiness false). |
| 9 | Admin security | Argon2id passwords; opaque session tokens stored as SHA-256 hashes with expiry and revocation. Roles admin / operator / viewer, with viewer read-only. Login throttling and account lockout; per-IP management rate limit; audit of every mutation and of auth failures; secrets read from files; allowed-client CIDRs. The CP upstream allowlist plus the gateway-local `allowed_upstream_hosts` and the link-local block are enforced on both sides. The gateway also checks the **dial-time** IP, so DNS cannot point a name at metadata addresses. |
| 10 | Docker | Services `control-plane-db` (own volume, internal `cp-data` network), `control-plane-migrate` (`alembic upgrade head`, one-shot) and `control-plane` (health check, `127.0.0.1` publish only). An internal `management` network joins the gateway and the control plane. A `gateway-state` volume holds the LKG cache. Secrets are files. |

Out of scope: dashboard (Phase 6), distributed coordination or Redis (Phase 8), configuration
signing with asymmetric keys (documented as future), SSO/OIDC, multi-tenant organisations, and
retries.

## 2. Key design decisions

1. **Per-application versions; per-gateway compiled snapshot.**
   - Each application has its own linear version history and its own active-version pointer,
     changed in one transaction (`SELECT … FOR UPDATE` on the application row).
   - A gateway is assigned a set of applications. Its snapshot is the merge of those
     applications' **active** versions.
   - The snapshot revision is the SHA-256 of the canonical config bytes. It serves as the ETag.
2. **Namespacing.** Compiled names are `<app>.<name>`. This keeps applications independent and
   fits the gateway's 64-character name rule (app ≤ 30, entity ≤ 32 characters).
3. **Host isolation.**
   - Every compiled route of an application gets the application's hostnames, plus an
     application catch-all route (`/`).
   - At most one application per gateway may have no hostnames (the *default application*).
   - Without a default application, unmatched requests get `404 no_route`: new gateway option
     `unmatched_route: reject`. They are never sent to an arbitrary upstream.
4. **What is remote vs local.**
   - The control plane manages `upstreams`, `routes`, `workloads`, `policies`, `budgets`,
     `default_workload` and `unmatched_route`.
   - Listener, admin, TLS, security (allowed upstream hosts, trusted proxies, allowed hosts),
     logging, global limits and queue / stream ceilings stay **gateway-local**. These are the
     safety ceilings of ADR-0004 §4: a remote snapshot can never widen them.
   - Remote snapshots may not set file paths (`tls.ca_file`).
5. **Reload reuse is identity-based.** The key is the scope name, plus an equal config where
   behaviour depends on it.
   - Reused limiters keep in-flight counts, so a reload never doubles capacity.
   - A changed controller config creates a new controller seeded with the old limit clamped to
     the new `[min, max]`. It emits a `config_reload` limit event (ADR-0008 rule).
   - A removed workload's queue is retired: its waiters are still dispatched, then it is dropped.
6. **Sessions instead of JWT.** Opaque random tokens, SHA-256 at rest, an expiry and immediate
   revocation (logout, deactivation, password change). Nothing to sign and no key to manage.
7. **Audit is append-only in the database.** A trigger rejects `UPDATE` and `DELETE`. Details
   are redacted: no passwords, tokens or session secrets.

## 3. Work breakdown

1. Gateway:
   - `runtime` split and `Reload(cfg)` with reuse and retirement;
   - `unmatched_route`, `not_configured` and `no_route` reasons;
   - dial-time destination check;
   - remote snapshot parsing and validation (`config/remote.go`);
   - sync client (`internal/cpsync`): register, poll, heartbeat, ack, LKG cache, back-off,
     metrics;
   - admin `GET /config`.
   - Tests: reload under concurrent load (race), carry-over, queue retirement, breaker reuse,
     invalid snapshot, hash mismatch, 304, back-off, LKG restart, cold start, shared fixtures.
2. Shared schema and fixtures in `configs/schema/v1/`.
3. Control plane: settings, models, migration `0001`, security, RBAC dependencies, rate
   limiting, audit, compiler and validator, routers, bootstrap CLI, OpenAPI.
   - pytest against a real PostgreSQL (throwaway container): auth, RBAC matrix, lifecycle,
     rollback, invalid configs, distribution protocol, audit immutability, rate limiting,
     migrations up and down, schema drift and fixtures.
4. Docker:
   - `control-plane/Dockerfile` (deps → test → runtime, non-root);
   - Compose services, networks and volumes; `.env.example`; `init-env.sh` secrets;
   - Makefile targets: `test-control-plane`, `cp-migrate`, `cp-lock`, `schema`.
5. Integration (`scripts/control-plane-test.sh`, `make test-cp-integration`):
   - migrations through Docker;
   - log in, register an app, publish, and see the gateway apply it, with traffic routed by the
     new config;
   - an invalid publish is rejected;
   - rollback;
   - stop the control plane, then stop PostgreSQL: traffic keeps flowing;
   - restart the gateway with the CP down: LKG is used;
   - RBAC denial; audit records present; reload under load with k6 (no errors from the reload).
6. Documentation:
   - ADR-0017 (config distribution and hot reload), ADR-0018 (control-plane security model),
     ADR-0019 (data model and versioning);
   - `04-control-plane` rewritten to as-built; `docs/api/control-plane.md`; threat model;
     integration guide; DEVELOPMENT, README, CHANGELOG, PROJECT_STATUS; completion report.

## 4. Acceptance mapping

| Criterion | Evidence |
|---|---|
| Register and configure applications | pytest lifecycle tests; integration script |
| Atomic gateway updates | reload-under-load Go test (race) + k6 during publish |
| Invalid configs rejected | Python validator, shared fixtures (both sides), gateway ack `rejected` |
| Rollback works | pytest + integration (traffic follows the rolled-back version) |
| Independence from management failures | integration: CP stopped, DB stopped, gateway restart from LKG |
| AuthN/AuthZ enforced | RBAC matrix tests; integration 401/403 |
| Migrations through Docker | `control-plane-migrate` service; up/down test |
| Integration and failure tests pass | `make test`, `make test-integration`, `make test-cp-integration` output |

## 5. Risks

| Risk | Mitigation |
|---|---|
| Python and Go validators drift | Shared fixtures run by both; JSON Schema generated, and its drift checked in tests |
| Reload races (shared limiters, retired controllers) | `retired` flag checked under the controller lock; `-race` stress test |
| Snapshot bytes re-encoded in transit | Gateway hashes the raw `config` bytes (`json.RawMessage`); the CP writes the body itself |
| DB outage during publish | Single transaction; the gateway is unaffected (pull keeps the old revision) |
| Credential leakage in logs or audit | Tokens are never logged; a redaction helper; tests assert no secrets in audit details |
