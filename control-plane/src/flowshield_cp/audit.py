"""Append-only audit log of administrative and gateway actions (FR-CP-07).

Details are sanitised: keys that look like secrets are replaced, long values
truncated. Passwords and tokens are never written, not even hashed.
"""

from typing import Any

from fastapi import Request
from sqlalchemy.orm import Session

from .models import AuditEvent

_SECRET_KEYS = ("password", "token", "secret", "authorization", "cookie", "credential", "api_key", "apikey")
REDACTED = "[REDACTED]"


def sanitize(value: Any, depth: int = 0) -> Any:
    if depth > 6:
        return "[TRUNCATED]"
    if isinstance(value, dict):
        out = {}
        for k, v in list(value.items())[:200]:
            ks = str(k)
            out[ks] = REDACTED if any(s in ks.lower() for s in _SECRET_KEYS) else sanitize(v, depth + 1)
        return out
    if isinstance(value, list | tuple):
        return [sanitize(v, depth + 1) for v in list(value)[:200]]
    if isinstance(value, str) and len(value) > 2000:
        return value[:2000] + "…"
    return value


def client_ip(request: Request | None) -> str | None:
    if request is None:
        return None
    return getattr(request.state, "client_ip", None) or (request.client.host if request.client else None)


def record(db: Session, *, action: str, outcome: str = "success", actor=None, actor_type: str | None = None,
           actor_name: str = "", target_type: str = "", target_id: str | int = "", request: Request | None = None,
           details: dict | None = None, commit: bool = False) -> None:
    """Add an audit event to the session (committed with the caller's transaction unless commit=True)."""
    if actor is not None:
        actor_type = actor_type or "administrator"
        actor_name = actor_name or getattr(actor, "username", "") or getattr(actor, "name", "")
    ev = AuditEvent(
        actor_type=actor_type or "anonymous",
        actor_id=getattr(actor, "id", None),
        actor_name=actor_name[:128],
        action=action,
        target_type=target_type,
        target_id=str(target_id)[:128],
        outcome=outcome,
        source_ip=client_ip(request),
        request_id=(getattr(request.state, "request_id", "") if request else "")[:128],
        details=sanitize(details or {}),
    )
    db.add(ev)
    if commit:
        db.commit()
