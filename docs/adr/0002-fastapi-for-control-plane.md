# ADR-0002: FastAPI for the control plane

- Status: Accepted
- Date: 2026-12-16
- Phase: 0

## Context

The control plane is a CRUD and workflow service: applications, policies,
versioned configuration, users, audit. It is not latency-critical and is never in
the request path. It needs strong input validation, an OpenAPI description for the
dashboard, relational persistence with migrations, and fast development.

## Decision

Use **Python + FastAPI + Pydantic** (validation and schemas), **SQLAlchemy 2.x**
(ORM/core) and **Alembic** (migrations) on **PostgreSQL**. The configuration schema is
the shared contract with the gateway: the control plane exports a JSON Schema, and
the gateway validates independently against equivalent rules (ADR-0004).

## Alternatives considered

| Option | Pros | Cons | Why not chosen |
|---|---|---|---|
| Go for the control plane too | Single language, shared config types | More boilerplate for CRUD, auth, migrations, admin features | Approved stack specifies FastAPI; Python is faster for admin workflows |
| Django + DRF | Batteries included (admin, auth) | Heavier, less natural async, OpenAPI less first-class | FastAPI + Pydantic fit the schema-first approach better |
| Node/NestJS | Same language as dashboard | Weaker validation story without extra libs | Not in approved stack |

## Consequences

- Two languages define config validation. Mitigation: a single canonical JSON Schema
  plus shared test fixtures (valid/invalid configs) run against both validators.
- Python runtime only inside containers; no host Python requirement.
