import asyncio
import time

import pytest

pytestmark = pytest.mark.anyio


async def test_health_endpoints(make_client):
    c, _ = make_client()
    assert (await c.get("/livez")).status_code == 200
    assert (await c.get("/readyz")).json() == {"status": "ready"}


@pytest.mark.parametrize("path", ["/api/light", "/api/slow", "/api/db", "/api/contention",
                                  "/api/external", "/api/cpu?iterations=100"])
async def test_workload_endpoints_succeed(make_client, path):
    c, rt = make_client()
    r = await c.get(path)
    assert r.status_code == 200, r.text
    assert all(l.inflight == 0 for l in rt.limiters)


async def test_cpu_endpoint_does_real_work(make_client):
    c, _ = make_client()
    a = (await c.get("/api/cpu?iterations=1000")).json()
    assert a["iterations"] == 1000 and len(a["digest"]) == 16


async def test_parameter_bounds(make_client):
    c, _ = make_client(max_param_ms=100, max_cpu_iterations=1000)
    assert (await c.get("/api/slow?ms=101")).status_code == 422
    assert (await c.get("/api/slow?ms=-1")).status_code == 422
    assert (await c.get("/api/cpu?iterations=1001")).status_code == 422
    assert (await c.get("/api/fail?status=200")).status_code == 422


@pytest.mark.parametrize("status", [500, 502, 503, 504])
async def test_intentional_failure(make_client, status):
    c, _ = make_client()
    r = await c.get(f"/api/fail?status={status}")
    assert r.status_code == status
    assert r.json() == {"error": "intentional_failure"}


async def test_worker_backlog_is_bounded(make_client):
    c, rt = make_client(workers=1, max_queue=1, slow_ms=200)
    rs = await asyncio.gather(*(c.get("/api/slow") for _ in range(3)))
    codes = sorted(r.status_code for r in rs)
    assert codes == [200, 200, 503]
    rejected = next(r for r in rs if r.status_code == 503)
    assert rejected.json()["error"] == "workers_queue_full"
    assert rejected.headers["Retry-After"] == "1"


async def test_queue_timeout(make_client):
    c, _ = make_client(workers=1, max_queue=10, queue_timeout_ms=50, slow_ms=300)
    rs = await asyncio.gather(c.get("/api/slow"), c.get("/api/slow"))
    assert sorted(r.status_code for r in rs) == [200, 503]


async def test_overload_increases_latency(make_client):
    """Queueing inside the backend: with 2 workers, 8 requests of 50 ms take ~4 rounds."""
    c, _ = make_client(workers=2, slow_ms=50)
    t0 = time.perf_counter()
    rs = await asyncio.gather(*(c.get("/api/slow") for _ in range(8)))
    elapsed = time.perf_counter() - t0
    assert all(r.status_code == 200 for r in rs)
    assert elapsed >= 0.19


async def test_downstream_timeout_returns_504(make_client):
    c, _ = make_client(downstream_ms=200, downstream_timeout_ms=50)
    r = await c.get("/api/external")
    assert r.status_code == 504 and r.json()["error"] == "downstream_timeout"


async def test_contention_timeout(make_client):
    c, _ = make_client(contention_ms=200, contention_timeout_ms=50, shared_resource_slots=1)
    rs = await asyncio.gather(c.get("/api/contention"), c.get("/api/contention"))
    assert sorted(r.status_code for r in rs) == [200, 503]


# ---- bookings ---------------------------------------------------------------

async def test_booking_flow_sold_out_and_idempotency(make_client):
    c, _ = make_client(booking_events=2, booking_seats_per_event=3)
    r = await c.post("/api/bookings", json={"event_id": 1, "quantity": 2}, headers={"Idempotency-Key": "k1"})
    assert r.status_code == 201 and r.json()["remaining"] == 1
    replay = await c.post("/api/bookings", json={"event_id": 1, "quantity": 2}, headers={"Idempotency-Key": "k1"})
    assert replay.status_code == 200 and replay.headers["Idempotent-Replayed"] == "true"
    assert replay.json()["booking_id"] == r.json()["booking_id"]
    conflict = await c.post("/api/bookings", json={"event_id": 1, "quantity": 1}, headers={"Idempotency-Key": "k1"})
    assert conflict.status_code == 409 and conflict.json()["error"] == "idempotency_key_conflict"
    sold = await c.post("/api/bookings", json={"event_id": 1, "quantity": 2})
    assert sold.status_code == 409 and sold.json()["error"] == "sold_out"
    assert (await c.get("/api/bookings/events/1")).json()["remaining"] == 1
    assert (await c.post("/api/bookings", json={"event_id": 3})).status_code == 404
    assert (await c.post("/api/bookings", json={"event_id": 1, "quantity": 99})).status_code == 422


async def test_concurrent_bookings_never_oversell(make_client):
    c, _ = make_client(booking_events=1, booking_seats_per_event=10, booking_write_ms=1, workers=64)
    rs = await asyncio.gather(*(c.post("/api/bookings", json={"event_id": 1}) for _ in range(30)))
    assert sum(r.status_code == 201 for r in rs) == 10
    assert sum(r.status_code == 409 for r in rs) == 20
    assert (await c.get("/api/bookings/events/1")).json()["remaining"] == 0


async def test_idempotency_cache_is_bounded(make_client):
    c, rt = make_client(idempotency_cache_size=2)
    for k in ("a", "b", "c"):
        await c.post("/api/bookings", json={"event_id": 1}, headers={"Idempotency-Key": k})
    assert len(rt.store._idem) == 2


# ---- fault injection --------------------------------------------------------

async def put_faults(c, **spec):
    r = await c.put("/admin/faults", json=spec)
    assert r.status_code == 200, r.text
    return r


async def test_unavailable_fault(make_client):
    c, _ = make_client()
    await put_faults(c, unavailable=True)
    r = await c.get("/api/light")
    assert r.status_code == 503 and r.headers["Retry-After"] == "5"
    assert (await c.get("/readyz")).status_code == 503
    assert (await c.get("/livez")).status_code == 200
    await c.delete("/admin/faults")
    assert (await c.get("/api/light")).status_code == 200


async def test_error_rate_fault(make_client):
    c, _ = make_client()
    await put_faults(c, error_rate=1.0)
    assert (await c.get("/api/light")).status_code == 500
    await put_faults(c, error_rate=0.0)
    assert (await c.get("/api/light")).status_code == 200


async def test_slowdown_and_extra_latency_faults(make_client):
    c, _ = make_client(light_ms=10)
    await put_faults(c, latency_multiplier=10)
    t0 = time.perf_counter()
    await c.get("/api/light")
    assert time.perf_counter() - t0 >= 0.095
    await put_faults(c, extra_latency_ms=100)
    t0 = time.perf_counter()
    await c.get("/api/light")
    assert time.perf_counter() - t0 >= 0.1


async def test_capacity_reduction_faults(make_client):
    c, rt = make_client(workers=10, downstream_capacity=8, db_pool_size=4)
    await put_faults(c, worker_capacity_factor=0.2, downstream_capacity_factor=0.5, db_capacity_factor=0.5)
    assert (rt.workers.capacity, rt.downstream.capacity, rt.db_pool.capacity) == (2, 4, 2)
    status = (await c.get("/admin/status")).json()
    assert status["resources"]["workers"]["capacity"] == 2
    await c.delete("/admin/faults")
    assert rt.workers.capacity == 10


async def test_memory_ballast_fault_is_bounded(make_client):
    c, rt = make_client(max_ballast_mb=4)
    assert (await c.put("/admin/faults", json={"ballast_mb": 5})).status_code == 422
    await put_faults(c, ballast_mb=4)
    assert len(rt._ballast) == 4 * 1024 * 1024
    await c.delete("/admin/faults")
    assert len(rt._ballast) == 0


async def test_invalid_fault_rejected(make_client):
    c, _ = make_client()
    assert (await c.put("/admin/faults", json={"error_rate": 2})).status_code == 422


async def test_reset_clears_faults_and_inventory(make_client):
    c, rt = make_client(booking_events=1, booking_seats_per_event=1)
    await c.post("/api/bookings", json={"event_id": 1})
    await put_faults(c, error_rate=1.0)
    assert (await c.post("/admin/reset")).status_code == 200
    assert rt.faults.current().is_noop()
    assert (await c.get("/api/bookings/events/1")).json()["remaining"] == 1


# ---- admin restrictions -----------------------------------------------------

async def test_admin_not_mounted_in_production(make_client):
    c, _ = make_client(env="production")
    assert (await c.get("/admin/status")).status_code == 404
    assert (await c.put("/admin/faults", json={"unavailable": True})).status_code == 404
    assert (await c.get("/docs")).status_code == 404
    assert (await c.get("/api/light")).status_code == 200


async def test_admin_token_required_when_configured(make_client):
    c, _ = make_client(admin_token="t0ken")
    assert (await c.get("/admin/status")).status_code == 401
    assert (await c.get("/admin/status", headers={"X-Admin-Token": "wrong"})).status_code == 401
    r = await c.get("/admin/status", headers={"X-Admin-Token": "t0ken"})
    assert r.status_code == 200
    assert "t0ken" not in r.text


# ---- metrics ----------------------------------------------------------------

async def test_metrics_use_route_templates_and_expose_state(make_client):
    c, _ = make_client()
    await c.get("/api/slow?ms=1")
    await c.get("/api/bookings/events/7")
    await c.get("/api/fail?status=503")
    await c.get("/api/does-not-exist")
    text = (await c.get("/metrics")).text
    assert 'demo_http_requests_total{endpoint="/api/slow",method="GET",status="200"} 1.0' in text
    assert 'endpoint="/api/bookings/events/{event_id}"' in text
    assert 'demo_http_requests_total{endpoint="/api/fail",method="GET",status="503"} 1.0' in text
    assert 'endpoint="unmatched"' in text
    assert 'demo_resource_capacity{resource="workers"} 16.0' in text
    assert "demo_fault_active 0.0" in text
    assert "process_resident_memory_bytes" in text


async def test_stream_sends_bounded_events(make_client):
    c, _ = make_client()
    r = await c.get("/api/stream", params={"events": 3, "interval_ms": 10})
    assert r.status_code == 200
    assert r.headers["content-type"].startswith("text/event-stream")
    assert r.text.count("data: ") == 3
    r = await c.get("/api/stream", params={"events": 600, "interval_ms": 10_000})
    assert r.status_code == 422
