"""FastAPI application factory for the demo backend.

Capacity model (see docs/architecture/09-simulation-environment.md):
every /api request first waits for a *worker* slot (bounded backlog), then
uses additional resources depending on the workload. A request that waits
holds no CPU, but its latency grows. This reproduces the queueing collapse
that FlowShield is designed to prevent.
"""

from __future__ import annotations

import asyncio
import hashlib
import hmac
import logging
import random
import time
from collections.abc import AsyncIterator, Awaitable, Callable
from concurrent.futures import ThreadPoolExecutor
from contextlib import asynccontextmanager
from typing import Annotated, Any

from fastapi import APIRouter, Depends, FastAPI, Header, HTTPException, Query, Request
from fastapi.responses import JSONResponse, Response, StreamingResponse
from prometheus_client import CONTENT_TYPE_LATEST, generate_latest

from . import __version__
from .booking import (
    BookingRequest,
    BookingStore,
    IdempotencyConflictError,
    MemoryBookingStore,
    SoldOutError,
    UnknownEventError,
)
from .config import Settings
from .db import Database, PostgresBookingStore
from .faults import FaultSpec, FaultState
from .limiter import AcquireTimeoutError, AdjustableLimiter, QueueFullError
from .metrics import Metrics

log = logging.getLogger("demo_backend")

ALLOWED_FAIL_STATUSES = (500, 502, 503, 504)


class Runtime:
    """All mutable state of one backend process."""

    def __init__(self, settings: Settings, clock: Callable[[], float] = time.monotonic,
                 rng: random.Random | None = None) -> None:
        s = settings
        self.settings = s
        self.clock = clock
        self.rng = rng or random.Random()
        self.metrics = Metrics()
        self.faults = FaultState(clock)
        self.workers = AdjustableLimiter("workers", s.workers, s.max_queue)
        # Inner resources are only reached by requests already holding a worker,
        # so their backlogs are bounded by the worker count.
        self.cpu = AdjustableLimiter("cpu", s.cpu_workers, s.workers)
        self.db_pool = AdjustableLimiter("db_pool", s.db_pool_size, s.workers)
        self.shared = AdjustableLimiter("shared_resource", s.shared_resource_slots, s.workers)
        self.downstream = AdjustableLimiter("downstream", s.downstream_capacity, s.workers)
        self.limiters = (self.workers, self.cpu, self.db_pool, self.shared, self.downstream)
        self.executor = ThreadPoolExecutor(max_workers=s.cpu_workers, thread_name_prefix="cpu")
        self.db: Database | None = None
        self.store: BookingStore
        if s.db_mode == "postgres":
            self.db = Database(s.database_url, s.db_pool_size, s.booking_events, s.booking_seats_per_event)
            self.store = PostgresBookingStore(self.db, s.booking_events, s.booking_seats_per_event)
        else:
            self.store = MemoryBookingStore(s.booking_events, s.booking_seats_per_event,
                                            s.idempotency_cache_size)
        self._ballast = bytearray()
        self.faults.on_change(self._apply_faults)
        self.metrics.register_state(self.limiters, self.faults, self.store.total_remaining)

    def _apply_faults(self, spec: FaultSpec) -> None:
        self.workers.set_capacity_factor(spec.worker_capacity_factor)
        self.downstream.set_capacity_factor(spec.downstream_capacity_factor)
        self.db_pool.set_capacity_factor(spec.db_capacity_factor)
        mb = min(spec.ballast_mb, self.settings.max_ballast_mb)
        ballast = bytearray(mb * 1024 * 1024)
        for i in range(0, len(ballast), 4096):  # touch pages so the memory is resident
            ballast[i] = 1
        self._ballast = ballast
        log.warning("faults changed", extra={"faults": spec.model_dump()})

    def scaled(self, ms: float) -> float:
        """Service time in seconds after the slowdown fault is applied."""
        return ms * self.faults.current().latency_multiplier / 1000.0


class Rejected(Exception):
    def __init__(self, status: int, error: str, retry_after: int | None = None) -> None:
        self.status = status
        self.error = error
        self.retry_after = retry_after


def _error(status: int, error: str, retry_after: int | None = None) -> JSONResponse:
    headers = {"Retry-After": str(retry_after)} if retry_after else None
    return JSONResponse({"error": error}, status_code=status, headers=headers)


async def _acquire(rt: Runtime, lim: AdjustableLimiter, timeout_s: float, reason_status: int = 503) -> None:
    start = rt.clock()
    try:
        await lim.acquire(timeout_s)
    except QueueFullError:
        rt.metrics.resource_rejections.labels(lim.name, "queue_full").inc()
        raise Rejected(503, f"{lim.name}_queue_full", retry_after=1) from None
    except AcquireTimeoutError:
        rt.metrics.resource_rejections.labels(lim.name, "timeout").inc()
        raise Rejected(reason_status, f"{lim.name}_timeout", retry_after=1) from None
    finally:
        rt.metrics.resource_wait.labels(lim.name).observe(rt.clock() - start)


def get_rt(request: Request) -> Runtime:
    return request.app.state.rt


RT = Annotated[Runtime, Depends(get_rt)]


async def handle(rt: Runtime, work: Callable[[], Awaitable[Any]]) -> Response:
    """Common request envelope: unavailability → worker slot → injected latency
    and errors → workload."""
    faults = rt.faults.current()
    if faults.unavailable:
        rt.metrics.injected_failures.labels("unavailable").inc()
        return _error(503, "temporarily_unavailable", retry_after=5)
    try:
        await _acquire(rt, rt.workers, rt.settings.queue_timeout_ms / 1000)
        try:
            if faults.extra_latency_ms > 0:
                await asyncio.sleep(faults.extra_latency_ms / 1000)
            if faults.error_rate > 0 and rt.rng.random() < faults.error_rate:
                rt.metrics.injected_failures.labels("random_error").inc()
                return _error(500, "injected_failure")
            result = await work()
        finally:
            rt.workers.release()
    except Rejected as r:
        return _error(r.status, r.error, r.retry_after)
    if isinstance(result, Response):
        return result
    return JSONResponse(result)


def _bounded_ms(rt: Runtime, value: float | None, default: float) -> float:
    ms = default if value is None else value
    if not 0 <= ms <= rt.settings.max_param_ms:
        raise HTTPException(422, f"ms must be between 0 and {rt.settings.max_param_ms}")
    return ms


api = APIRouter(prefix="/api")


@api.get("/light")
async def light(rt: RT) -> Response:
    async def work() -> dict[str, Any]:
        await asyncio.sleep(rt.scaled(rt.settings.light_ms))
        return {"ok": True}
    return await handle(rt, work)


@api.get("/slow")
async def slow(rt: RT, ms: Annotated[float | None, Query()] = None) -> Response:
    """Slow asynchronous work (I/O wait) that holds a worker slot."""
    service_ms = _bounded_ms(rt, ms, rt.settings.slow_ms)

    async def work() -> dict[str, Any]:
        await asyncio.sleep(rt.scaled(service_ms))
        return {"ok": True, "service_ms": service_ms}
    return await handle(rt, work)


@api.get("/stream")
async def stream(
    events: Annotated[int, Query(ge=1, le=600)] = 10,
    interval_ms: Annotated[int, Query(ge=10, le=10_000)] = 1000,
) -> Response:
    """Server-sent events: a long-lived response for long-lived-connection tests.

    It deliberately holds no worker slot (an idle stream costs the server little),
    and its total duration is bounded (events × interval ≤ 5 minutes).
    """
    if events * interval_ms > 300_000:
        raise HTTPException(422, "events × interval_ms must be ≤ 300000")

    async def gen() -> AsyncIterator[bytes]:
        for i in range(events):
            yield f"id: {i}\ndata: {{\"seq\": {i}}}\n\n".encode()
            if i < events - 1:
                await asyncio.sleep(interval_ms / 1000)

    return StreamingResponse(gen(), media_type="text/event-stream", headers={"Cache-Control": "no-store"})


def _burn_cpu(iterations: int) -> str:
    # pbkdf2_hmac releases the GIL, so cpu_workers threads use real cores.
    return hashlib.pbkdf2_hmac("sha256", b"flowshield", b"demo-salt", iterations).hex()[:16]


@api.get("/cpu")
async def cpu(rt: RT, iterations: Annotated[int | None, Query(ge=1)] = None) -> Response:
    n = rt.settings.cpu_iterations if iterations is None else iterations
    if n > rt.settings.max_cpu_iterations:
        raise HTTPException(422, f"iterations must be <= {rt.settings.max_cpu_iterations}")
    n = int(n * rt.faults.current().latency_multiplier)

    async def work() -> dict[str, Any]:
        await _acquire(rt, rt.cpu, rt.settings.queue_timeout_ms / 1000)
        try:
            digest = await asyncio.get_running_loop().run_in_executor(rt.executor, _burn_cpu, n)
        finally:
            rt.cpu.release()
        return {"ok": True, "iterations": n, "digest": digest}
    return await handle(rt, work)


@api.get("/db")
async def db(rt: RT) -> Response:
    """Database-intensive request: waits for a pool connection, then runs a
    query (real aggregation in postgres mode, simulated time otherwise)."""
    async def work() -> dict[str, Any]:
        await _acquire(rt, rt.db_pool, rt.settings.db_acquire_timeout_ms / 1000)
        try:
            if rt.db is not None:
                try:
                    value = await rt.db.heavy_query(rt.settings.db_rows)
                except ConnectionError:
                    return _error(503, "database_not_ready", retry_after=2)
                return {"ok": True, "mode": "postgres", "value": value}
            await asyncio.sleep(rt.scaled(rt.settings.db_query_ms))
            return {"ok": True, "mode": "simulated"}
        finally:
            rt.db_pool.release()
    return await handle(rt, work)


@api.get("/contention")
async def contention(rt: RT) -> Response:
    """Shared-resource contention: all requests serialise on a small set of slots."""
    async def work() -> dict[str, Any]:
        await _acquire(rt, rt.shared, rt.settings.contention_timeout_ms / 1000)
        try:
            await asyncio.sleep(rt.scaled(rt.settings.contention_ms))
        finally:
            rt.shared.release()
        return {"ok": True}
    return await handle(rt, work)


@api.get("/external")
async def external(rt: RT) -> Response:
    """Simulated call to an external API with limited capacity and a timeout."""
    async def work() -> Any:
        try:
            async with asyncio.timeout(rt.settings.downstream_timeout_ms / 1000):
                await _acquire(rt, rt.downstream, None)
                try:
                    await asyncio.sleep(rt.scaled(rt.settings.downstream_ms))
                finally:
                    rt.downstream.release()
        except TimeoutError:
            rt.metrics.resource_rejections.labels("downstream", "timeout").inc()
            return _error(504, "downstream_timeout")
        return {"ok": True}
    return await handle(rt, work)


@api.post("/bookings", status_code=201)
async def create_booking(
    rt: RT, body: BookingRequest,
    idempotency_key: Annotated[str | None, Header(max_length=128)] = None,
) -> Response:
    """Booking-like write: DB connection + per-event serialisation + idempotency."""
    async def work() -> Response:
        await _acquire(rt, rt.db_pool, rt.settings.db_acquire_timeout_ms / 1000)
        try:
            res = await rt.store.book(body, idempotency_key, rt.scaled(rt.settings.booking_write_ms))
        except SoldOutError:
            return _error(409, "sold_out")
        except IdempotencyConflictError:
            return _error(409, "idempotency_key_conflict")
        except UnknownEventError:
            return _error(404, "unknown_event")
        except ConnectionError:
            return _error(503, "database_not_ready", retry_after=2)
        finally:
            rt.db_pool.release()
        payload = {"booking_id": res.booking_id, "event_id": res.event_id,
                   "quantity": res.quantity, "remaining": res.remaining}
        if res.replayed:
            return JSONResponse(payload, status_code=200, headers={"Idempotent-Replayed": "true"})
        return JSONResponse(payload, status_code=201)
    return await handle(rt, work)


@api.get("/bookings/events/{event_id}")
async def event_remaining(rt: RT, event_id: int) -> Response:
    async def work() -> Any:
        try:
            return {"event_id": event_id, "remaining": await rt.store.remaining(event_id)}
        except UnknownEventError:
            return _error(404, "unknown_event")
        except ConnectionError:
            return _error(503, "database_not_ready", retry_after=2)
    return await handle(rt, work)


@api.get("/fail")
async def fail(rt: RT, status: Annotated[int, Query()] = 500) -> Response:
    """Intentional failure with a status from a fixed allowlist."""
    if status not in ALLOWED_FAIL_STATUSES:
        raise HTTPException(422, f"status must be one of {ALLOWED_FAIL_STATUSES}")

    async def work() -> Response:
        await asyncio.sleep(rt.scaled(rt.settings.light_ms))
        rt.metrics.injected_failures.labels("fail_endpoint").inc()
        return _error(status, "intentional_failure")
    return await handle(rt, work)


# ---- development-only administration -------------------------------------

def require_admin(request: Request,
                  x_admin_token: Annotated[str | None, Header()] = None) -> Runtime:
    rt: Runtime = request.app.state.rt
    expected = rt.settings.admin_token
    if expected and not hmac.compare_digest((x_admin_token or "").encode(), expected.encode()):
        raise HTTPException(401, "invalid admin token")
    return rt


Admin = Annotated[Runtime, Depends(require_admin)]
admin = APIRouter(prefix="/admin")


def _limiter_state(rt: Runtime) -> dict[str, Any]:
    return {l.name: {"capacity": l.capacity, "base_capacity": l.base_capacity,
                     "inflight": l.inflight, "waiting": l.waiting} for l in rt.limiters}


@admin.get("/faults")
async def get_faults(rt: Admin) -> dict[str, Any]:
    return {"faults": rt.faults.current().model_dump(), "remaining_s": rt.faults.remaining_s()}


@admin.put("/faults")
async def put_faults(rt: Admin, spec: FaultSpec) -> dict[str, Any]:
    if spec.ballast_mb > rt.settings.max_ballast_mb:
        raise HTTPException(422, f"ballast_mb must be <= {rt.settings.max_ballast_mb}")
    rt.faults.set(spec)
    return await get_faults(rt)


@admin.delete("/faults")
async def delete_faults(rt: Admin) -> dict[str, Any]:
    rt.faults.clear()
    return await get_faults(rt)


@admin.post("/reset")
async def reset(rt: Admin) -> dict[str, Any]:
    rt.faults.clear()
    try:
        await rt.store.reset()
    except ConnectionError:
        raise HTTPException(503, "database not ready") from None
    return {"reset": True}


@admin.get("/status")
async def status(rt: Admin) -> dict[str, Any]:
    s = rt.settings
    return {
        "version": __version__,
        "env": s.env,
        "db_mode": s.db_mode,
        "db_ready": rt.db.ready if rt.db else None,
        "faults": rt.faults.current().model_dump(),
        "resources": _limiter_state(rt),
        "config": s.model_dump(exclude={"admin_token", "database_url"}),
    }


# ---- application -----------------------------------------------------------

class MetricsMiddleware:
    """Records request count and duration per route template (bounded labels)."""

    def __init__(self, app: Any, rt_getter: Callable[[], Runtime]) -> None:
        self.app = app
        self.rt_getter = rt_getter

    async def __call__(self, scope: dict[str, Any], receive: Any, send: Any) -> None:
        if scope["type"] != "http" or not scope["path"].startswith("/api"):
            await self.app(scope, receive, send)
            return
        rt = self.rt_getter()
        start = rt.clock()
        status_code = 500

        async def send_wrapper(message: dict[str, Any]) -> None:
            nonlocal status_code
            if message["type"] == "http.response.start":
                status_code = message["status"]
            await send(message)

        try:
            await self.app(scope, receive, send_wrapper)
        finally:
            route = scope.get("route")
            endpoint = getattr(route, "path", "unmatched")
            method = scope["method"] if scope["method"] in ("GET", "POST", "PUT", "DELETE") else "OTHER"
            rt.metrics.requests.labels(endpoint, method, str(status_code)).inc()
            rt.metrics.duration.labels(endpoint, method).observe(rt.clock() - start)


def create_app(settings: Settings, runtime: Runtime | None = None) -> FastAPI:
    rt = runtime or Runtime(settings)

    @asynccontextmanager
    async def lifespan(app: FastAPI) -> AsyncIterator[None]:
        if rt.db is not None:
            rt.db.start()

        async def expire_faults() -> None:
            while True:  # makes fault expiry take effect without traffic
                await asyncio.sleep(1)
                rt.faults.current()

        ticker = asyncio.create_task(expire_faults())
        log.info("demo backend started", extra={
            "version": __version__, "env": settings.env, "db_mode": settings.db_mode,
            "workers": settings.workers, "admin_enabled": settings.admin_enabled})
        try:
            yield
        finally:
            ticker.cancel()
            if rt.db is not None:
                await rt.db.close()
            rt.executor.shutdown(wait=False, cancel_futures=True)
            log.info("demo backend stopped")

    app = FastAPI(title="FlowShield demo backend", version=__version__, lifespan=lifespan,
                  docs_url="/docs" if settings.admin_enabled else None,
                  redoc_url=None,
                  openapi_url="/openapi.json" if settings.admin_enabled else None)
    app.state.rt = rt
    app.include_router(api)
    if settings.admin_enabled:
        app.include_router(admin)

    @app.get("/livez", include_in_schema=False)
    async def livez() -> dict[str, str]:
        return {"status": "ok"}

    @app.get("/readyz", include_in_schema=False)
    async def readyz() -> Response:
        if rt.faults.current().unavailable:
            return _error(503, "temporarily_unavailable")
        if rt.db is not None and not rt.db.ready:
            return _error(503, "database_not_ready")
        return JSONResponse({"status": "ready"})

    @app.get("/metrics", include_in_schema=False)
    async def metrics() -> Response:
        return Response(generate_latest(rt.metrics.registry), media_type=CONTENT_TYPE_LATEST)

    app.add_middleware(MetricsMiddleware, rt_getter=lambda: rt)
    return app
