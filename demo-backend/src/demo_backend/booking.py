"""Booking-like write transactions with idempotency keys.

Two stores satisfy the same contract: an in-memory store (default) and a
PostgreSQL store (compose profile ``db``). Both are bounded: in-memory
idempotency records are kept in an LRU of fixed size.
"""

from __future__ import annotations

import asyncio
import itertools
from collections import OrderedDict
from dataclasses import dataclass
from typing import Protocol

from pydantic import BaseModel, ConfigDict, Field


class BookingRequest(BaseModel):
    model_config = ConfigDict(extra="forbid")
    event_id: int = Field(ge=1)
    quantity: int = Field(default=1, ge=1, le=10)


@dataclass(frozen=True)
class BookingResult:
    booking_id: int
    event_id: int
    quantity: int
    remaining: int
    replayed: bool = False


class SoldOutError(Exception):
    pass


class IdempotencyConflictError(Exception):
    """The idempotency key was already used with a different request."""


class UnknownEventError(Exception):
    pass


class BookingStore(Protocol):
    async def book(self, req: BookingRequest, idempotency_key: str | None, hold_s: float) -> BookingResult: ...
    async def remaining(self, event_id: int) -> int: ...
    def total_remaining(self) -> int | None: ...
    async def reset(self) -> None: ...


class MemoryBookingStore:
    def __init__(self, events: int, seats_per_event: int, idempotency_cache_size: int) -> None:
        self._events = events
        self._seats = seats_per_event
        self._cache_size = idempotency_cache_size
        self._locks = [asyncio.Lock() for _ in range(events)]
        self._remaining = [seats_per_event] * events
        self._ids = itertools.count(1)
        self._idem: OrderedDict[str, tuple[BookingRequest, BookingResult]] = OrderedDict()

    def _index(self, event_id: int) -> int:
        if not 1 <= event_id <= self._events:
            raise UnknownEventError(event_id)
        return event_id - 1

    def _lookup(self, key: str | None, req: BookingRequest) -> BookingResult | None:
        if key is None or key not in self._idem:
            return None
        prev_req, prev = self._idem[key]
        self._idem.move_to_end(key)
        if prev_req != req:
            raise IdempotencyConflictError(key)
        return BookingResult(**{**prev.__dict__, "replayed": True})

    async def book(self, req: BookingRequest, idempotency_key: str | None, hold_s: float) -> BookingResult:
        i = self._index(req.event_id)
        if (hit := self._lookup(idempotency_key, req)) is not None:
            return hit
        async with self._locks[i]:  # row-lock analogue: writes to one event serialise
            if (hit := self._lookup(idempotency_key, req)) is not None:
                return hit
            if hold_s > 0:
                await asyncio.sleep(hold_s)
            if self._remaining[i] < req.quantity:
                raise SoldOutError(req.event_id)
            self._remaining[i] -= req.quantity
            result = BookingResult(next(self._ids), req.event_id, req.quantity, self._remaining[i])
            if idempotency_key is not None:
                self._idem[idempotency_key] = (req, result)
                while len(self._idem) > self._cache_size:
                    self._idem.popitem(last=False)
            return result

    async def remaining(self, event_id: int) -> int:
        return self._remaining[self._index(event_id)]

    def total_remaining(self) -> int | None:
        return sum(self._remaining)

    async def reset(self) -> None:
        self._remaining = [self._seats] * self._events
        self._idem.clear()
        self._ids = itertools.count(1)
