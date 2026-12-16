import asyncio

import pytest

from demo_backend.limiter import AcquireTimeoutError, AdjustableLimiter, QueueFullError

pytestmark = pytest.mark.anyio


async def test_capacity_is_enforced_and_waiters_are_served_fifo():
    lim = AdjustableLimiter("t", capacity=1, max_waiters=10)
    order: list[int] = []
    await lim.acquire()

    async def waiter(i: int) -> None:
        await lim.acquire()
        order.append(i)
        lim.release()

    tasks = [asyncio.create_task(waiter(i)) for i in range(3)]
    await asyncio.sleep(0)
    assert lim.waiting == 3
    lim.release()
    await asyncio.gather(*tasks)
    assert order == [0, 1, 2]
    assert (lim.inflight, lim.waiting) == (0, 0)


async def test_queue_bound_rejects_immediately():
    lim = AdjustableLimiter("t", capacity=1, max_waiters=1)
    await lim.acquire()
    t = asyncio.create_task(lim.acquire())
    await asyncio.sleep(0)
    with pytest.raises(QueueFullError):
        await lim.acquire()
    lim.release()
    await t
    lim.release()


async def test_timeout_removes_waiter():
    lim = AdjustableLimiter("t", capacity=1, max_waiters=5)
    await lim.acquire()
    with pytest.raises(AcquireTimeoutError):
        await lim.acquire(timeout=0.01)
    assert lim.waiting == 0
    lim.release()
    assert lim.inflight == 0


async def test_cancellation_removes_waiter_and_leaks_no_slot():
    lim = AdjustableLimiter("t", capacity=1, max_waiters=5)
    await lim.acquire()
    t = asyncio.create_task(lim.acquire())
    await asyncio.sleep(0)
    t.cancel()
    with pytest.raises(asyncio.CancelledError):
        await t
    assert lim.waiting == 0
    lim.release()
    assert lim.inflight == 0


async def test_slot_granted_then_cancelled_is_handed_back():
    lim = AdjustableLimiter("t", capacity=1, max_waiters=5)
    await lim.acquire()
    t = asyncio.create_task(lim.acquire())
    await asyncio.sleep(0)
    lim.release()   # grants the slot to t (inflight back to 1)
    t.cancel()      # ...but t is cancelled before it resumes
    with pytest.raises(asyncio.CancelledError):
        await t
    assert lim.inflight == 0


async def test_capacity_factor_shrinks_and_grows():
    lim = AdjustableLimiter("t", capacity=4, max_waiters=10)
    lim.set_capacity_factor(0.5)
    assert lim.capacity == 2
    for _ in range(2):
        await lim.acquire()
    t = asyncio.create_task(lim.acquire())
    await asyncio.sleep(0)
    assert lim.waiting == 1
    lim.set_capacity_factor(1.0)  # growing wakes the waiter
    await t
    assert lim.inflight == 3
    lim.set_capacity_factor(0.01)
    assert lim.capacity == 1  # never below one slot


async def test_concurrent_stress_never_exceeds_capacity():
    lim = AdjustableLimiter("t", capacity=5, max_waiters=1000)
    peak = 0

    async def worker() -> None:
        nonlocal peak
        async with lim.slot():
            peak = max(peak, lim.inflight)
            await asyncio.sleep(0.001)

    await asyncio.gather(*(worker() for _ in range(300)))
    assert peak == 5
    assert (lim.inflight, lim.waiting) == (0, 0)


async def test_release_without_acquire_is_an_error():
    lim = AdjustableLimiter("t", capacity=1, max_waiters=0)
    with pytest.raises(RuntimeError):
        lim.release()
