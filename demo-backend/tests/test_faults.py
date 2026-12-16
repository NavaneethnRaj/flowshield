import pytest
from pydantic import ValidationError

from demo_backend.faults import FaultSpec, FaultState


class FakeClock:
    def __init__(self) -> None:
        self.t = 100.0

    def __call__(self) -> float:
        return self.t


def test_fault_expires_after_duration():
    clock = FakeClock()
    state = FaultState(clock)
    seen = []
    state.on_change(seen.append)
    state.set(FaultSpec(error_rate=0.5, duration_s=10))
    assert state.current().error_rate == 0.5
    assert state.remaining_s() == 10
    clock.t += 10
    assert state.current().error_rate == 0.0
    assert state.remaining_s() is None
    assert [s.error_rate for s in seen] == [0.5, 0.0]


def test_noop_detection():
    assert FaultSpec().is_noop()
    assert FaultSpec(duration_s=5).is_noop()
    assert not FaultSpec(unavailable=True).is_noop()


@pytest.mark.parametrize("bad", [
    {"error_rate": 1.5}, {"latency_multiplier": 0.5}, {"worker_capacity_factor": 0},
    {"duration_s": 7200}, {"unknown": 1},
])
def test_fault_bounds_are_validated(bad):
    with pytest.raises(ValidationError):
        FaultSpec(**bad)
