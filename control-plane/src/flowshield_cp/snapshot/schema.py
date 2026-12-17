"""Pydantic models of the gateway snapshot schema v1 (structure and field ranges).

Field names and value formats are exactly those of the gateway configuration
file (gateway/internal/config): durations are Go duration strings, byte sizes
are integers or strings such as "1MiB". Unknown fields are rejected at every
level, as the gateway's strict decoder does. Cross-field rules (references,
resolved limits) live in validate.py.

Gateway-local settings (listeners, TLS files, security, logging, global
limits) are deliberately absent: a snapshot can only describe routing, and
`tls.ca_file` / `tls.insecure_skip_verify` cannot be set remotely.
"""

from typing import Annotated, Literal

from pydantic import AfterValidator, BaseModel, ConfigDict, Field, model_validator

from .durations import DURATION_PATTERN, parse_duration

NAME_PATTERN = r"^[A-Za-z0-9._-]{1,64}$"
Name = Annotated[str, Field(pattern=NAME_PATTERN, description="[A-Za-z0-9._-]{1,64}; used as a metric label")]


def _check_duration(v: str) -> str:
    parse_duration(v)
    return v


Duration = Annotated[
    str,
    Field(pattern=DURATION_PATTERN, description="Go duration, e.g. '250ms', '30s', '1m30s'"),
    AfterValidator(_check_duration),
]

_BYTE_UNITS = (("GiB", 1 << 30), ("MiB", 1 << 20), ("KiB", 1 << 10), ("GB", 10**9), ("MB", 10**6), ("KB", 10**3), ("B", 1))


def parse_byte_size(v: int | str) -> int:
    if isinstance(v, int):
        if v < 0:
            raise ValueError("byte size must be >= 0")
        return v
    s = v.strip()
    mult = 1
    for suffix, m in _BYTE_UNITS:
        if s.endswith(suffix):
            mult, s = m, s[: -len(suffix)].strip()
            break
    if not s.isdigit():
        raise ValueError(f"invalid byte size {v!r} (e.g. 65536, '64KiB', '1MiB')")
    return int(s) * mult


def _check_bytes(v: int | str) -> int | str:
    parse_byte_size(v)
    return v


ByteSize = Annotated[int | str, AfterValidator(_check_bytes), Field(description="bytes: integer or '64KiB', '1MiB', ...")]


class Strict(BaseModel):
    model_config = ConfigDict(extra="forbid", populate_by_name=True)


class RateLimit(Strict):
    rps: float = Field(ge=0, le=10_000_000, description="tokens per second; 0 disables")
    burst: int | None = Field(None, ge=0, le=10_000_000)

    @model_validator(mode="after")
    def _burst(self):
        if self.rps > 0 and not (self.burst and 1 <= self.burst <= 10_000_000):
            raise ValueError("burst must be in [1, 10000000] when rps > 0")
        return self


class AIMD(Strict):
    increase: int | None = Field(None, ge=1)
    decrease_factor: float | None = Field(None, gt=0, lt=1)
    utilization_threshold: float | None = Field(None, gt=0, le=1)
    increase_after_windows: int | None = Field(None, ge=1)


class Gradient(Strict):
    tolerance: float | None = Field(None, ge=1)
    smoothing: float | None = Field(None, gt=0, le=1)
    min_gradient: float | None = Field(None, gt=0, lt=1)
    max_increase_ratio: float | None = Field(None, gt=0, le=1)
    baseline_up_alpha: float | None = Field(None, gt=0, lt=1)
    baseline_down_alpha: float | None = Field(None, gt=0, le=1)
    decrease_factor: float | None = Field(None, gt=0, lt=1)


class Concurrency(Strict):
    algorithm: Literal["fixed", "aimd", "gradient"] | None = None
    mode: Literal["protect", "observe"] | None = None
    initial_limit: int | None = Field(None, ge=1, le=100_000)
    min_limit: int | None = Field(None, ge=1, le=100_000)
    max_limit: int | None = Field(None, ge=1, le=100_000)
    latency_target: Duration | None = None
    latency_percentile: float | None = Field(None, gt=0, lt=1)
    max_error_ratio: float | None = Field(None, ge=0, lt=1)
    min_samples: int | None = Field(None, ge=1, le=100_000)
    min_duration: Duration | None = None
    max_duration: Duration | None = None
    cooldown: Duration | None = None
    stale_after: Duration | None = None
    idle_reset_after: Duration | None = None
    aimd: AIMD | None = None
    gradient: Gradient | None = None


class UpstreamTLS(Strict):
    server_name: str | None = Field(None, max_length=253)


class CircuitBreaker(Strict):
    enabled: bool | None = None
    window: Duration | None = None
    min_requests: int | None = Field(None, ge=1, le=1_000_000)
    failure_ratio: float | None = Field(None, gt=0, le=1)
    open_duration: Duration | None = None
    half_open_requests: int | None = Field(None, ge=1, le=1000)
    failure_statuses: list[Annotated[int, Field(ge=500, le=599)]] | None = Field(None, max_length=100)


class Upstream(Strict):
    name: Name
    url: str = Field(max_length=2048)
    max_concurrency: int | None = Field(None, ge=1, le=100_000)
    concurrency: Concurrency | None = None
    preserve_host: bool | None = None
    dial_timeout: Duration | None = None
    tls_handshake_timeout: Duration | None = None
    response_header_timeout: Duration | None = None
    request_timeout: Duration | None = None
    idle_conn_timeout: Duration | None = None
    max_idle_conns_per_host: int | None = Field(None, ge=1, le=10_000)
    tls: UpstreamTLS | None = None
    rate_limit: RateLimit | None = None
    circuit_breaker: CircuitBreaker | None = None


Method = Literal["GET", "HEAD", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"]


class Route(Strict):
    name: Name
    path_prefix: str | None = Field(None, max_length=1024)
    path: str | None = Field(None, max_length=1024, description="template: /api/events/{id}, /files/{*}")
    hosts: list[Annotated[str, Field(min_length=1, max_length=253)]] | None = Field(None, max_length=64)
    headers: dict[str, Annotated[str, Field(max_length=1024)]] | None = Field(None, max_length=8)
    header_source: Literal["trusted_proxy", "any"] | None = None
    workload: Name | None = None
    methods: list[Method] | None = None
    upstream: Name | None = None
    max_concurrency: int | None = Field(None, ge=0, le=100_000)
    concurrency: Concurrency | None = None
    rate_limit: RateLimit | None = None
    max_request_body_bytes: ByteSize | None = None


class QueueSettings(Strict):
    strategy: Literal["fifo", "lifo"] | None = None
    max_length: int | None = Field(None, ge=1, le=100_000)
    max_wait: Duration | None = None


class LongLived(Strict):
    max_streams: int | None = Field(None, ge=1, le=1_000_000)
    max_duration: Duration | None = None


class ProtectionFields(Strict):
    admission: Literal["reject", "queue"] | None = None
    queue: QueueSettings | None = None
    priority: Literal["critical", "high", "normal", "low"] | None = None
    weight: int | None = Field(None, ge=1, le=1000)
    deadline: Duration | None = None
    rate_limit: RateLimit | None = None
    client_rate_limit: RateLimit | None = None
    concurrency: Concurrency | None = None
    long_lived: LongLived | None = None


class Policy(ProtectionFields):
    name: Name


class BudgetRef(Strict):
    name: Name
    cost: int | None = Field(None, ge=1, le=1000)


class Budget(Strict):
    name: Name
    max_concurrency: int | None = Field(None, ge=0, le=100_000)
    concurrency: Concurrency | None = None


class Workload(ProtectionFields):
    name: Name
    policy: Name | None = None
    max_concurrency: int | None = Field(None, ge=0, le=100_000)
    budgets: list[BudgetRef] | None = Field(None, max_length=8)


class SnapshotConfig(Strict):
    """The routing configuration a gateway receives (snapshot `config`)."""

    upstreams: list[Upstream] = Field(max_length=100)
    routes: list[Route] | None = Field(None, max_length=1000)
    workloads: list[Workload] | None = Field(None, max_length=256)
    policies: list[Policy] | None = Field(None, max_length=64)
    budgets: list[Budget] | None = Field(None, max_length=128)
    default_workload: Name | None = None
    unmatched_route: Literal["default", "reject"] | None = None


class SnapshotApplication(Strict):
    name: str
    version: int


class Snapshot(Strict):
    """Envelope served to gateways. `revision` = lowercase hex SHA-256 of the exact `config` bytes."""

    schema_version: str = Field(pattern=r"^1(\.\d+)?$")
    revision: str = Field(pattern=r"^[0-9a-f]{64}$")
    generated_at: str | None = None
    applications: list[SnapshotApplication]
    config: SnapshotConfig
