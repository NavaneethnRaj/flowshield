"""In-memory token buckets for the management API (per client key, bounded).

Per control-plane process. With several replicas the effective limit is
per replica; account lockout (failed_login_count in the database) is global.
"""

import threading
import time
from collections import OrderedDict


class KeyedLimiter:
    """Token bucket per key; at most max_keys keys (least recently used evicted)."""

    def __init__(self, rate_per_sec: float, burst: int, max_keys: int = 10_000, now=time.monotonic):
        self.rate, self.burst, self.max_keys, self.now = rate_per_sec, float(burst), max_keys, now
        self._b: OrderedDict[str, tuple[float, float]] = OrderedDict()
        self._lock = threading.Lock()

    def allow(self, key: str) -> tuple[bool, float]:
        """Take a token. Returns (allowed, seconds until a token is available)."""
        if self.rate <= 0:
            return True, 0.0
        now = self.now()
        with self._lock:
            tokens, last = self._b.pop(key, (self.burst, now))
            tokens = min(self.burst, tokens + (now - last) * self.rate)
            ok = tokens >= 1
            if ok:
                tokens -= 1
            self._b[key] = (tokens, now)
            while len(self._b) > self.max_keys:
                self._b.popitem(last=False)
            return ok, 0.0 if ok else (1 - tokens) / self.rate

    def __len__(self) -> int:
        return len(self._b)
