"""Adjustable, bounded concurrency limiter for the asyncio event loop.

Models a finite resource (worker threads, DB pool, downstream connections).
The effective capacity can be changed at runtime (fault injection) without
losing waiters. The number of waiters is bounded.
"""

from __future__ import annotations

import asyncio
from collections import deque
from collections.abc import AsyncIterator
from contextlib import asynccontextmanager


class QueueFullError(Exception):
    """Raised when the waiter backlog is at its bound."""


class AcquireTimeoutError(Exception):
    """Raised when a slot could not be obtained in time."""


class AdjustableLimiter:
    def __init__(self, name: str, capacity: int, max_waiters: int) -> None:
        if capacity < 1:
            raise ValueError("capacity must be >= 1")
        if max_waiters < 0:
            raise ValueError("max_waiters must be >= 0")
        self.name = name
        self._base_capacity = capacity
        self._capacity = capacity
        self._max_waiters = max_waiters
        self._inflight = 0
        self._waiters: deque[asyncio.Future[None]] = deque()

    @property
    def base_capacity(self) -> int:
        return self._base_capacity

    @property
    def capacity(self) -> int:
        return self._capacity

    @property
    def inflight(self) -> int:
        return self._inflight

    @property
    def waiting(self) -> int:
        return len(self._waiters)

    def set_capacity_factor(self, factor: float) -> None:
        """Scale capacity relative to the configured base (min 1 slot)."""
        if not 0 < factor <= 1:
            raise ValueError("factor must be in (0, 1]")
        self._capacity = max(1, int(self._base_capacity * factor))
        self._wake()

    def _wake(self) -> None:
        while self._waiters and self._inflight < self._capacity:
            fut = self._waiters.popleft()
            if fut.done():  # cancelled / timed out waiter already left
                continue
            self._inflight += 1
            fut.set_result(None)

    async def acquire(self, timeout: float | None = None) -> None:  # noqa: ASYNC109 - must resolve grant/timeout races itself
        if self._inflight < self._capacity and not self._waiters:
            self._inflight += 1
            return
        if len(self._waiters) >= self._max_waiters:
            raise QueueFullError(self.name)
        fut: asyncio.Future[None] = asyncio.get_running_loop().create_future()
        self._waiters.append(fut)
        try:
            if timeout is None:
                await fut
            else:
                async with asyncio.timeout(timeout):
                    await fut
        except BaseException as exc:
            if fut.done() and not fut.cancelled():
                # The slot was granted at the same moment as the timeout or
                # cancellation: hand it on so that it is not leaked.
                self.release()
            else:
                fut.cancel()
                try:
                    self._waiters.remove(fut)
                except ValueError:
                    pass
            if isinstance(exc, TimeoutError):
                raise AcquireTimeoutError(self.name) from None
            raise

    def release(self) -> None:
        if self._inflight <= 0:
            raise RuntimeError(f"release without acquire on {self.name}")
        self._inflight -= 1
        self._wake()

    @asynccontextmanager
    async def slot(self, timeout: float | None = None) -> AsyncIterator[None]:  # noqa: ASYNC109
        await self.acquire(timeout)
        try:
            yield
        finally:
            self.release()
