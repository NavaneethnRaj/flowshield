# ADR-0019: Control-plane data model, drafts and versioning

- Status: Accepted
- Date: 2026-12-17
- Phase: 5

## Context

Administrators register applications and configure their upstreams, routes, workloads, policies
and budgets. Configuration must go through draft → validation → publish, with immutable
versions, atomic activation, history, diff and rollback. Several applications share gateways yet
must stay independent.

## Decision

1. **Per-application drafts in relational tables.** An application's draft is the content of its
   child tables:
   - `upstreams`, `protection_policies`, `budgets`;
   - `workloads` plus `workload_budgets`;
   - `routes`;
   - `application_hostnames`.

   Identity, references and the fields administrators filter on are columns: names, URL,
   default flags, path, methods, foreign keys, timeouts in ms, limits. Enumerated values have
   CHECK constraints. Nested tuning blocks (concurrency, rate limits, breaker, queue,
   long-lived) are JSONB validated by Pydantic models.

   Integrity:
   - foreign keys keep a draft consistent;
   - `(application_id, name)` is unique;
   - a partial unique index allows one default upstream and one default workload per
     application;
   - a hostname belongs to exactly one application (globally unique).
2. **One document shape.** The API reads and writes drafts either as a whole document
   (`GET/PUT /draft`, optimistic concurrency through `draft_revision`) or per entity (CRUD). Both
   go through the same validation, and every change replaces the draft rows under a row lock on
   the application.
3. **Immutable versions; atomic activation.**
   - Publishing compiles and validates the draft, then inserts a `config_versions` row.
   - The row holds the document, the compiled fragment and the content hash; `version` is
     unique per application.
   - In the same transaction, `applications.active_version_id` is updated. Readers see the old
     or the new version, never a partial one.
   - Versions are never updated.
4. **Rollback publishes a copy.**
   - Rolling back to version *k* publishes a new version with *k*'s content, recording
     `rolled_back_from`, and by default restores the draft. History stays linear and auditable.
   - Diff compares documents structurally (entities matched by name), version to version or
     version to draft.
5. **Validation before activation, twice.** Publishing validates:
   - the application alone (references, then the compiled snapshot against the shared schema
     rules);
   - every gateway snapshot the application is part of, recomputed with the candidate (for
     example, at most one application without hostnames per gateway).

   Any error rejects the publish with every message, and the active version is unchanged. Each
   gateway validates again when applying (ADR-0017).
6. **Compiled fragments are stored.** Distribution assembles a gateway's snapshot from the stored
   fragments of its applications' active versions. A control-plane upgrade that changes the
   compiler therefore does not silently change what is already published. Snapshots are cached
   per (gateway, active versions) in a bounded LRU.
7. **Shared, versioned schema.**
   - Pydantic models generate `configs/schema/v1/gateway-snapshot.schema.json`; a test fails if
     the committed file is stale.
   - The fixtures in `configs/schema/v1/fixtures/{valid,invalid}` run in both test suites (Go and
     pytest), and both validators must agree on each file.
8. **Bounded operational tables.**
   - `gateway_instances`: at most 200 per gateway; the least recently seen are dropped.
   - `gateway_sync_events`: the last 50 per instance.
   - `admin_sessions`: at most 10 active per administrator.
   - `audit_events` grows without limit by design (append-only). Retention and export belong to
     a later phase.
9. **Migrations.** Alembic only, run by the explicit one-shot `control-plane-migrate` service
   (`alembic upgrade head`, under a PostgreSQL advisory lock). The API container never migrates.
   Tests check that the models match the migrations (`compare_metadata`) and run down/up
   round-trips.

## Alternatives considered

| Option | Pros | Cons | Why not chosen |
|---|---|---|---|
| Draft as one JSONB document per application | Very simple | No referential integrity or constraints in the database; weak querying | The phase asks for data models with constraints and indexes |
| Global (cross-application) versions | One history | Applications not independent; one team's rollback reverts others | Per-application versions; gateways combine them |
| Versions store only the document, compile at distribution | Smaller rows | Compiler changes would alter published configuration | Store the compiled fragment |
| Soft-delete or edit versions | Flexible | Breaks immutability and auditability | Rejected |

## Consequences

- Draft edits rewrite all of an application's child rows. This is fine for configuration sizes
  of hundreds of entities. Row IDs are not stable across edits; names are the identity.
- Deleting an application requires removing it from gateways first. Its versions are deleted with
  it, and the audit log keeps the record.
- Draft entity references use `NO ACTION` foreign keys. Rows are removed in dependency order.
