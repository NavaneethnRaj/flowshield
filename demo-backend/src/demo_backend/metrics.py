"""Prometheus metrics. Label values come only from route templates and closed
enumerations, so that cardinality is bounded."""

from __future__ import annotations

from collections.abc import Callable, Iterable

from prometheus_client import CollectorRegistry, Counter, Histogram
from prometheus_client.core import GaugeMetricFamily
from prometheus_client.gc_collector import GCCollector
from prometheus_client.platform_collector import PlatformCollector
from prometheus_client.process_collector import ProcessCollector

from .faults import FaultState
from .limiter import AdjustableLimiter

LATENCY_BUCKETS = (0.001, 0.0025, 0.005, 0.01, 0.025, 0.05, 0.075, 0.1, 0.15, 0.25,
                   0.5, 0.75, 1.0, 1.5, 2.5, 5.0, 10.0, 30.0)


class Metrics:
    def __init__(self) -> None:
        self.registry = CollectorRegistry(auto_describe=True)
        ProcessCollector(registry=self.registry)
        PlatformCollector(registry=self.registry)
        GCCollector(registry=self.registry)
        self.requests = Counter(
            "demo_http_requests_total", "HTTP requests completed by the demo backend",
            ["endpoint", "method", "status"], registry=self.registry)
        self.duration = Histogram(
            "demo_http_request_duration_seconds",
            "Server-side request duration including internal queueing",
            ["endpoint", "method"], buckets=LATENCY_BUCKETS, registry=self.registry)
        self.resource_wait = Histogram(
            "demo_resource_wait_seconds", "Time spent waiting for a simulated resource",
            ["resource"], buckets=LATENCY_BUCKETS, registry=self.registry)
        self.resource_rejections = Counter(
            "demo_resource_rejections_total", "Requests rejected while acquiring a resource",
            ["resource", "reason"], registry=self.registry)
        self.injected_failures = Counter(
            "demo_injected_failures_total", "Responses produced by fault injection or /api/fail",
            ["kind"], registry=self.registry)

    def register_state(self, limiters: Iterable[AdjustableLimiter], faults: FaultState,
                       seats_remaining: Callable[[], int | None]) -> None:
        self.registry.register(_StateCollector(list(limiters), faults, seats_remaining))


class _StateCollector:
    """Reads live limiter and fault state at scrape time."""

    def __init__(self, limiters: list[AdjustableLimiter], faults: FaultState,
                 seats_remaining: Callable[[], int | None]) -> None:
        self._limiters = limiters
        self._faults = faults
        self._seats = seats_remaining

    def collect(self):  # noqa: ANN201 - prometheus collector protocol
        cap = GaugeMetricFamily("demo_resource_capacity", "Effective capacity of a simulated resource", labels=["resource"])
        base = GaugeMetricFamily("demo_resource_base_capacity", "Configured capacity of a simulated resource", labels=["resource"])
        inflight = GaugeMetricFamily("demo_resource_inflight", "Slots currently in use", labels=["resource"])
        waiting = GaugeMetricFamily("demo_resource_waiting", "Requests waiting for a slot", labels=["resource"])
        for lim in self._limiters:
            cap.add_metric([lim.name], lim.capacity)
            base.add_metric([lim.name], lim.base_capacity)
            inflight.add_metric([lim.name], lim.inflight)
            waiting.add_metric([lim.name], lim.waiting)
        yield from (cap, base, inflight, waiting)

        spec = self._faults.current()
        f = GaugeMetricFamily("demo_fault_value", "Current fault injection settings (neutral values = no fault)", labels=["fault"])
        for name, value in spec.model_dump(exclude={"duration_s"}).items():
            f.add_metric([name], float(value))
        yield f
        active = GaugeMetricFamily("demo_fault_active", "1 if any fault is injected")
        active.add_metric([], 0.0 if spec.is_noop() else 1.0)
        yield active

        seats = self._seats()
        if seats is not None:
            s = GaugeMetricFamily("demo_booking_seats_remaining", "Seats remaining across all events")
            s.add_metric([], seats)
            yield s
