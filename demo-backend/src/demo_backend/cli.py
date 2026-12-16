"""Small admin CLI used by Make targets and scripts inside the container.

Talks to the local admin API, so it works in images without curl:
    python -m demo_backend.cli status
    python -m demo_backend.cli faults set '{"error_rate":0.2,"duration_s":60}'
    python -m demo_backend.cli faults clear
    python -m demo_backend.cli reset
    python -m demo_backend.cli wait-idle [timeout_s]
    python -m demo_backend.cli health
"""

from __future__ import annotations

import json
import os
import sys
import time
import urllib.error
import urllib.request

BASE = os.environ.get("BACKEND_CLI_URL", "http://127.0.0.1:8000")


def _call(method: str, path: str, body: str | None = None) -> tuple[int, str]:
    req = urllib.request.Request(BASE + path, method=method,
                                 data=body.encode() if body is not None else None)
    req.add_header("Content-Type", "application/json")
    token = os.environ.get("DEMO_ADMIN_TOKEN", "")
    if token:
        req.add_header("X-Admin-Token", token)
    try:
        with urllib.request.urlopen(req, timeout=5) as resp:
            return resp.status, resp.read().decode()
    except urllib.error.HTTPError as exc:
        return exc.code, exc.read().decode()


def main(argv: list[str]) -> int:
    if not argv:
        print(__doc__)
        return 2
    cmd, *rest = argv
    if cmd == "health":
        try:
            code, _ = _call("GET", "/livez")
        except OSError:
            return 1
        return 0 if code == 200 else 1
    if cmd == "status":
        code, out = _call("GET", "/admin/status")
    elif cmd == "reset":
        code, out = _call("POST", "/admin/reset")
    elif cmd == "faults" and rest[:1] == ["set"] and len(rest) == 2:
        code, out = _call("PUT", "/admin/faults", rest[1])
    elif cmd == "faults" and rest[:1] == ["clear"]:
        code, out = _call("DELETE", "/admin/faults")
    elif cmd == "faults":
        code, out = _call("GET", "/admin/faults")
    elif cmd == "wait-idle":
        deadline = time.monotonic() + float(rest[0] if rest else 60)
        while True:
            code, out = _call("GET", "/admin/status")
            if code != 200:
                break
            res = json.loads(out)["resources"]
            if all(r["inflight"] == 0 and r["waiting"] == 0 for r in res.values()):
                print("idle")
                return 0
            if time.monotonic() > deadline:
                print("timeout waiting for idle backend", file=sys.stderr)
                return 1
            time.sleep(0.5)
    else:
        print(__doc__)
        return 2
    print(out)
    return 0 if 200 <= code < 300 else 1


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
