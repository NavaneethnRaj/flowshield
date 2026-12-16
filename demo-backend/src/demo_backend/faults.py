"""Development-only fault injection state.

Faults are a single immutable snapshot replaced atomically; an optional
expiry clears them automatically. Time comes from an injectable monotonic clock.
"""

from __future__ import annotations

import time
from collections.abc import Callable

from pydantic import BaseModel, ConfigDict, Field


class FaultSpec(BaseModel):
    """Requested faults. Every field is bounded."""

    model_config = ConfigDict(extra="forbid", frozen=True)

    latency_multiplier: float = Field(default=1.0, ge=1.0, le=100.0,
                                      description="Backend slowdown: scales all service times")
    extra_latency_ms: float = Field(default=0.0, ge=0.0, le=60_000.0,
                                    description="Increased processing latency added to every request")
    error_rate: float = Field(default=0.0, ge=0.0, le=1.0,
                              description="Probability of a random 500 response")
    unavailable: bool = Field(default=False, description="Temporary unavailability: all /api requests return 503")
    worker_capacity_factor: float = Field(default=1.0, gt=0.0, le=1.0,
                                          description="Resource exhaustion: fraction of workers still usable")
    ballast_mb: int = Field(default=0, ge=0, le=8192,
                            description="Resource exhaustion: memory held by the process (bounded by DEMO_MAX_BALLAST_MB)")
    downstream_capacity_factor: float = Field(default=1.0, gt=0.0, le=1.0,
                                              description="Reduced downstream (external API) capacity")
    db_capacity_factor: float = Field(default=1.0, gt=0.0, le=1.0,
                                      description="Reduced database pool capacity")
    duration_s: float | None = Field(default=None, gt=0.0, le=3600.0,
                                     description="Auto-clear after this many seconds")

    def is_noop(self) -> bool:
        return self.model_dump(exclude={"duration_s"}) == FaultSpec().model_dump(exclude={"duration_s"})


NO_FAULTS = FaultSpec()


class FaultState:
    def __init__(self, clock: Callable[[], float] = time.monotonic) -> None:
        self._clock = clock
        self._spec = NO_FAULTS
        self._expires_at: float | None = None
        self._listeners: list[Callable[[FaultSpec], None]] = []

    def on_change(self, listener: Callable[[FaultSpec], None]) -> None:
        self._listeners.append(listener)

    def current(self) -> FaultSpec:
        if self._expires_at is not None and self._clock() >= self._expires_at:
            self.clear()
        return self._spec

    def remaining_s(self) -> float | None:
        self.current()
        if self._expires_at is None:
            return None
        return max(0.0, self._expires_at - self._clock())

    def set(self, spec: FaultSpec) -> None:
        self._spec = spec
        self._expires_at = None if spec.duration_s is None else self._clock() + spec.duration_s
        self._notify()

    def clear(self) -> None:
        self._spec = NO_FAULTS
        self._expires_at = None
        self._notify()

    def _notify(self) -> None:
        for listener in self._listeners:
            listener(self._spec)
