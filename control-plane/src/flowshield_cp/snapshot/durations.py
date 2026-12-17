"""Go time.Duration string format ("250ms", "1h30m", "1.5s"): parsing for validation."""

import re

_UNITS = {"ns": 1e-9, "us": 1e-6, "µs": 1e-6, "μs": 1e-6, "ms": 1e-3, "s": 1.0, "m": 60.0, "h": 3600.0}
_PART = re.compile(r"(\d+(?:\.\d*)?|\.\d+)(ns|us|µs|μs|ms|s|m|h)")
DURATION_PATTERN = r"^(0|((\d+(\.\d*)?|\.\d+)(ns|us|µs|μs|ms|s|m|h))+)$"


def parse_duration(s: str) -> float:
    """Seconds represented by a Go duration string. Negative durations are not accepted."""
    if not isinstance(s, str) or not s:
        raise ValueError("duration must be a non-empty string such as '250ms' or '1m30s'")
    if s == "0":
        return 0.0
    pos, total = 0, 0.0
    for m in _PART.finditer(s):
        if m.start() != pos:
            break
        total += float(m.group(1)) * _UNITS[m.group(2)]
        pos = m.end()
    if pos != len(s):
        raise ValueError(f"invalid duration {s!r} (use Go syntax, e.g. '250ms', '30s', '1m30s')")
    return total


def format_duration(seconds: float) -> str:
    """Shortest exact Go duration for a whole number of milliseconds."""
    ms = round(seconds * 1000)
    if ms == 0:
        return "0"
    for unit, size in (("h", 3_600_000), ("m", 60_000), ("s", 1000)):
        if ms % size == 0:
            return f"{ms // size}{unit}"
    return f"{ms}ms"
