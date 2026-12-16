"""Optional PostgreSQL integration (compose profile ``db``)."""

from __future__ import annotations

import asyncio
import logging

import asyncpg

from .booking import BookingRequest, BookingResult, IdempotencyConflictError, SoldOutError, UnknownEventError

log = logging.getLogger("demo_backend.db")

SCHEMA = """
CREATE TABLE IF NOT EXISTS demo_events (
    id        integer PRIMARY KEY,
    remaining integer NOT NULL CHECK (remaining >= 0)
);
CREATE TABLE IF NOT EXISTS demo_bookings (
    id              bigserial PRIMARY KEY,
    event_id        integer NOT NULL REFERENCES demo_events(id),
    quantity        integer NOT NULL,
    idempotency_key text UNIQUE,
    created_at      timestamptz NOT NULL DEFAULT now()
);
"""


class Database:
    """Owns the asyncpg pool. Connects in the background with retries so that
    the process starts (and reports not-ready) while PostgreSQL is starting."""

    def __init__(self, dsn: str, pool_size: int, events: int, seats: int) -> None:
        self._dsn = dsn
        self._pool_size = pool_size
        self._events = events
        self._seats = seats
        self.pool: asyncpg.Pool | None = None
        self._task: asyncio.Task[None] | None = None

    @property
    def ready(self) -> bool:
        return self.pool is not None

    def start(self) -> None:
        self._task = asyncio.create_task(self._connect_loop())

    async def _connect_loop(self) -> None:
        delay = 0.5
        while True:
            try:
                pool = await asyncpg.create_pool(self._dsn, min_size=1, max_size=self._pool_size,
                                                 command_timeout=30)
                async with pool.acquire() as conn:
                    await conn.execute(SCHEMA)
                    await conn.execute(
                        "INSERT INTO demo_events (id, remaining) SELECT g, $2 FROM generate_series(1, $1) g "
                        "ON CONFLICT (id) DO NOTHING", self._events, self._seats)
                self.pool = pool
                log.info("database connected")
                return
            except (OSError, asyncpg.PostgresError) as exc:
                log.warning("database not available, retrying", extra={"error": type(exc).__name__})
                await asyncio.sleep(delay)
                delay = min(delay * 2, 10.0)

    async def close(self) -> None:
        if self._task is not None:
            self._task.cancel()
        if self.pool is not None:
            await self.pool.close()

    def _require(self) -> asyncpg.Pool:
        if self.pool is None:
            raise ConnectionError("database not ready")
        return self.pool

    async def heavy_query(self, rows: int) -> int:
        pool = self._require()
        async with pool.acquire() as conn:
            return int(await conn.fetchval(
                "SELECT sum(g % 7) FROM generate_series(1, $1) AS g", rows))


class PostgresBookingStore:
    def __init__(self, db: Database, events: int, seats: int) -> None:
        self._db = db
        self._events = events
        self._seats = seats

    async def book(self, req: BookingRequest, idempotency_key: str | None, hold_s: float) -> BookingResult:
        if not 1 <= req.event_id <= self._events:
            raise UnknownEventError(req.event_id)
        pool = self._db._require()
        async with pool.acquire() as conn, conn.transaction():
            if idempotency_key is not None:
                prev = await conn.fetchrow(
                    "SELECT b.id, b.event_id, b.quantity, e.remaining FROM demo_bookings b "
                    "JOIN demo_events e ON e.id = b.event_id WHERE b.idempotency_key = $1",
                    idempotency_key)
                if prev is not None:
                    if (prev["event_id"], prev["quantity"]) != (req.event_id, req.quantity):
                        raise IdempotencyConflictError(idempotency_key)
                    return BookingResult(prev["id"], prev["event_id"], prev["quantity"],
                                         prev["remaining"], replayed=True)
            remaining = await conn.fetchval(
                "UPDATE demo_events SET remaining = remaining - $2 "
                "WHERE id = $1 AND remaining >= $2 RETURNING remaining", req.event_id, req.quantity)
            if remaining is None:
                raise SoldOutError(req.event_id)
            if hold_s > 0:
                await conn.execute("SELECT pg_sleep($1)", hold_s)  # row lock held, like a slow transaction
            try:
                booking_id = await conn.fetchval(
                    "INSERT INTO demo_bookings (event_id, quantity, idempotency_key) "
                    "VALUES ($1, $2, $3) RETURNING id", req.event_id, req.quantity, idempotency_key)
            except asyncpg.UniqueViolationError:
                # Concurrent request with the same key won; this transaction rolls back.
                raise IdempotencyConflictError(idempotency_key or "") from None
            return BookingResult(booking_id, req.event_id, req.quantity, remaining)

    async def remaining(self, event_id: int) -> int:
        if not 1 <= event_id <= self._events:
            raise UnknownEventError(event_id)
        pool = self._db._require()
        return int(await pool.fetchval("SELECT remaining FROM demo_events WHERE id = $1", event_id))

    def total_remaining(self) -> int | None:
        return None  # would need a query per scrape; not exported in postgres mode

    async def reset(self) -> None:
        pool = self._db._require()
        async with pool.acquire() as conn, conn.transaction():
            await conn.execute("TRUNCATE demo_bookings")
            await conn.execute("UPDATE demo_events SET remaining = $1", self._seats)
