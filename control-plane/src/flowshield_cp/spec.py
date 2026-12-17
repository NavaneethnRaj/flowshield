"""The application configuration document: draft content and published versions.

Entity names are local to the application (lowercase, no dots); the compiler
namespaces them as "<application>.<name>" in gateway snapshots. Nested tuning
blocks (concurrency, rate limits, circuit breaker, queue, long-lived) use the
snapshot schema types, so their rules are those of the gateway.
"""

from typing import Annotated, Literal

from pydantic import Field, field_validator, model_validator

from .snapshot.schema import (
    BudgetRef,
    ByteSize,
    CircuitBreaker,
    Concurrency,
    Duration,
    Method,
    ProtectionFields,
    RateLimit,
    Strict,
)

ENTITY_NAME = r"^[a-z0-9][a-z0-9_-]{0,31}$"
APP_NAME = r"^[a-z0-9][a-z0-9-]{0,29}$"
HOSTNAME = r"^(\*\.)?[a-z0-9]([a-z0-9-]*[a-z0-9])?(\.[a-z0-9]([a-z0-9-]*[a-z0-9])?)*$"

EntityName = Annotated[str, Field(pattern=ENTITY_NAME, description="lowercase letters, digits, '-', '_'; at most 32")]
AppName = Annotated[str, Field(pattern=APP_NAME, description="lowercase letters, digits, '-'; at most 30")]
Hostname = Annotated[str, Field(pattern=HOSTNAME, max_length=253, description="lowercase hostname, optionally '*.' wildcard")]


class UpstreamSpec(Strict):
    name: EntityName
    url: str = Field(max_length=2048, description="http(s)://host[:port][/base-path] — no credentials, query or fragment")
    default: bool = Field(False, description="the application's default upstream (routes without an upstream use it)")
    preserve_host: bool = False
    request_timeout: Duration | None = None
    response_header_timeout: Duration | None = None
    dial_timeout: Duration | None = None
    max_concurrency: int | None = Field(None, ge=1, le=100_000, description="concurrency safety bound (default 256)")
    concurrency: Concurrency | None = None
    rate_limit: RateLimit | None = None
    circuit_breaker: CircuitBreaker | None = None
    tls_server_name: str | None = Field(None, max_length=253)


class PolicySpec(ProtectionFields):
    name: EntityName


class BudgetSpec(Strict):
    name: EntityName
    max_concurrency: int | None = Field(None, ge=1, le=100_000)
    concurrency: Concurrency | None = None


class BudgetUse(BudgetRef):
    name: EntityName


class WorkloadSpec(ProtectionFields):
    name: EntityName
    policy: EntityName | None = None
    default: bool = Field(False, description="the application's default workload (routes without a workload use it)")
    max_concurrency: int | None = Field(None, ge=1, le=100_000)
    budgets: list[BudgetUse] | None = Field(None, max_length=8)


class RouteSpec(Strict):
    name: EntityName
    path_prefix: str | None = Field(None, max_length=1024)
    path: str | None = Field(None, max_length=1024, description="template: /api/events/{id}, /files/{*}")
    methods: list[Method] | None = None
    headers: dict[str, Annotated[str, Field(max_length=1024)]] | None = Field(None, max_length=8)
    header_source: Literal["trusted_proxy", "any"] | None = None
    upstream: EntityName | None = None
    workload: EntityName | None = None
    max_concurrency: int | None = Field(None, ge=1, le=100_000)
    concurrency: Concurrency | None = None
    rate_limit: RateLimit | None = None
    max_request_body_bytes: ByteSize | None = None

    @model_validator(mode="after")
    def _one_path(self):
        if (self.path is None) == (self.path_prefix is None):
            raise ValueError("set exactly one of path (template) or path_prefix")
        if not (self.path or self.path_prefix or "").startswith("/"):
            raise ValueError("path must start with /")
        return self


class ApplicationDocument(Strict):
    """An application's complete configuration (PUT /draft, published versions)."""

    hostnames: list[Hostname] = Field(default_factory=list, max_length=64,
                                      description="Host values routed to this application; empty: the gateway's default application")
    protection_mode: Literal["protect", "observe"] = "protect"
    upstreams: list[UpstreamSpec] = Field(default_factory=list, max_length=50)
    policies: list[PolicySpec] = Field(default_factory=list, max_length=32)
    budgets: list[BudgetSpec] = Field(default_factory=list, max_length=32)
    workloads: list[WorkloadSpec] = Field(default_factory=list, max_length=64)
    routes: list[RouteSpec] = Field(default_factory=list, max_length=500)

    @field_validator("hostnames")
    @classmethod
    def _unique_hosts(cls, v: list[str]) -> list[str]:
        if len(set(v)) != len(v):
            raise ValueError("hostnames must be unique")
        return v


def reference_problems(doc: ApplicationDocument) -> list[str]:
    """Names, uniqueness and references inside one application document."""
    problems: list[str] = []
    for kind in ("upstreams", "policies", "budgets", "workloads", "routes"):
        names = [e.name for e in getattr(doc, kind)]
        dups = sorted({n for n in names if names.count(n) > 1})
        if dups:
            problems.append(f"{kind}: duplicate names {dups}")
    ups = {u.name for u in doc.upstreams}
    pols = {p.name for p in doc.policies}
    buds = {b.name for b in doc.budgets}
    wls = {w.name for w in doc.workloads}
    if sum(u.default for u in doc.upstreams) > 1:
        problems.append("upstreams: at most one default upstream")
    if sum(w.default for w in doc.workloads) > 1:
        problems.append("workloads: at most one default workload")
    for w in doc.workloads:
        if w.policy and w.policy not in pols:
            problems.append(f"workloads.{w.name}: unknown policy {w.policy!r}")
        for b in w.budgets or []:
            if b.name not in buds:
                problems.append(f"workloads.{w.name}: unknown budget {b.name!r}")
    for r in doc.routes:
        if r.upstream and r.upstream not in ups:
            problems.append(f"routes.{r.name}: unknown upstream {r.upstream!r}")
        if r.workload and r.workload not in wls:
            problems.append(f"routes.{r.name}: unknown workload {r.workload!r}")
    return problems
