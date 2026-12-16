# ADR-0003: Modular monorepo

- Status: Accepted
- Date: 2026-12-16
- Phase: 0

## Context

FlowShield has several components (gateway, control plane, dashboard, demo
backend, observability config, load tests) that change together. Examples are
configuration schema changes, metric names and benchmark scenarios. Atomic
cross-component changes and one set of documentation matter more than
independent release cadences at this stage.

## Decision

Use one Git repository with top-level directories per component (layout in
AGENTS.md §12). Each component owns its build (`go.mod`, `pyproject.toml`,
`package.json`) and Dockerfile. There are no shared runtime libraries across
languages. The shared contracts are documents and schemas under `configs/` and
`docs/`. A root `Makefile` and `compose.yaml` orchestrate everything.

## Alternatives considered

| Option | Pros | Cons | Why not chosen |
|---|---|---|---|
| Polyrepo | Independent versioning and access control | Cross-cutting changes need coordinated PRs; schema drift | Too much overhead for a single product team |
| Monorepo with build system (Bazel, Nx) | Incremental builds, dependency graph | Steep tooling cost for a small codebase | Premature; Makefile + Docker is sufficient |

## Consequences

- Components are created only in their phase (no placeholder services).
- CI (when added) must scope jobs by changed path to keep feedback fast.
- If the gateway is later released independently, its image is versioned separately
  while it stays in the monorepo.
