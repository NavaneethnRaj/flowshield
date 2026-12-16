"""Environment-based configuration with validation.

All settings use the ``DEMO_`` prefix. Invalid configuration aborts startup:
the backend must never run with a capacity model different from the one
the benchmark reports describe.
"""

from __future__ import annotations

import os
from collections.abc import Mapping
from typing import Literal

from pydantic import BaseModel, ConfigDict, Field, ValidationError, model_validator

Environment = Literal["development", "production"]
DbMode = Literal["simulated", "postgres"]


class Settings(BaseModel):
    model_config = ConfigDict(frozen=True, extra="forbid")

    env: Environment = "production"
    admin_token: str = Field(default="", repr=False)

    # Worker pool: models application-server worker threads. Every /api request
    # holds one worker slot while it runs.
    workers: int = Field(default=16, ge=1, le=4096)
    # Requests waiting for a worker (the backend's internal backlog). Bounded.
    max_queue: int = Field(default=2000, ge=0, le=100_000)
    queue_timeout_ms: int = Field(default=30_000, ge=1, le=300_000)

    # Per-workload service parameters.
    light_ms: float = Field(default=2.0, ge=0, le=60_000)
    slow_ms: float = Field(default=50.0, ge=0, le=60_000)
    cpu_workers: int = Field(default=2, ge=1, le=256)
    cpu_iterations: int = Field(default=20_000, ge=1, le=10_000_000)
    max_cpu_iterations: int = Field(default=2_000_000, ge=1, le=100_000_000)

    db_mode: DbMode = "simulated"
    database_url: str = Field(default="", repr=False)
    db_pool_size: int = Field(default=8, ge=1, le=512)
    db_query_ms: float = Field(default=30.0, ge=0, le=60_000)
    db_rows: int = Field(default=200_000, ge=1, le=50_000_000)
    db_acquire_timeout_ms: int = Field(default=2_000, ge=1, le=300_000)

    shared_resource_slots: int = Field(default=1, ge=1, le=1024)
    contention_ms: float = Field(default=10.0, ge=0, le=60_000)
    contention_timeout_ms: int = Field(default=5_000, ge=1, le=300_000)

    downstream_capacity: int = Field(default=8, ge=1, le=4096)
    downstream_ms: float = Field(default=100.0, ge=0, le=60_000)
    downstream_timeout_ms: int = Field(default=1_000, ge=1, le=300_000)

    booking_events: int = Field(default=100, ge=1, le=100_000)
    booking_seats_per_event: int = Field(default=1_000, ge=1, le=10_000_000)
    booking_write_ms: float = Field(default=15.0, ge=0, le=60_000)
    idempotency_cache_size: int = Field(default=10_000, ge=1, le=1_000_000)

    max_ballast_mb: int = Field(default=256, ge=0, le=8192)
    max_param_ms: float = Field(default=10_000.0, ge=0, le=300_000)

    @model_validator(mode="after")
    def _check(self) -> Settings:
        if self.db_mode == "postgres" and not self.database_url:
            raise ValueError("DEMO_DATABASE_URL is required when DEMO_DB_MODE=postgres")
        if self.cpu_iterations > self.max_cpu_iterations:
            raise ValueError("DEMO_CPU_ITERATIONS must be <= DEMO_MAX_CPU_ITERATIONS")
        return self

    @property
    def admin_enabled(self) -> bool:
        return self.env == "development"

    @classmethod
    def from_env(cls, environ: Mapping[str, str] | None = None) -> Settings:
        environ = os.environ if environ is None else environ
        values: dict[str, str] = {}
        for name in cls.model_fields:
            key = f"DEMO_{name.upper()}"
            if key in environ and environ[key] != "":
                values[name] = environ[key]
        unknown = sorted(
            k for k in environ
            if k.startswith("DEMO_") and k[5:].lower() not in cls.model_fields
        )
        if unknown:
            raise ValueError(f"unknown configuration variables: {', '.join(unknown)}")
        return cls.model_validate(values)


def load_settings() -> Settings:
    try:
        return Settings.from_env()
    except (ValidationError, ValueError) as exc:  # pragma: no cover - exercised via tests
        raise SystemExit(f"invalid demo-backend configuration:\n{exc}") from None
