"""Audit log (read-only API; admin role)."""

from datetime import datetime

from fastapi import APIRouter, Depends, Query
from pydantic import BaseModel
from sqlalchemy import select
from sqlalchemy.orm import Session

from .. import models as m
from ..db import get_db
from ..deps import ADMIN_ONLY, require

router = APIRouter(prefix="/api/v1/audit", tags=["audit"])


class AuditOut(BaseModel):
    id: int
    occurred_at: datetime
    actor_type: str
    actor_name: str
    action: str
    target_type: str
    target_id: str
    outcome: str
    source_ip: str | None
    request_id: str
    details: dict


@router.get("", response_model=list[AuditOut], summary="Audit events, newest first (keyset pagination with before_id)")
def list_audit(limit: int = Query(100, ge=1, le=1000), before_id: int | None = None, action: str | None = None,
               target_type: str | None = None, target_id: str | None = None, actor_name: str | None = None,
               _=Depends(require(*ADMIN_ONLY)), db: Session = Depends(get_db)):
    q = select(m.AuditEvent).order_by(m.AuditEvent.id.desc()).limit(limit)
    if before_id is not None:
        q = q.where(m.AuditEvent.id < before_id)
    for col, val in ((m.AuditEvent.action, action), (m.AuditEvent.target_type, target_type),
                     (m.AuditEvent.target_id, target_id), (m.AuditEvent.actor_name, actor_name)):
        if val is not None:
            q = q.where(col == val)
    return [AuditOut(id=e.id, occurred_at=e.occurred_at, actor_type=e.actor_type, actor_name=e.actor_name, action=e.action,
                     target_type=e.target_type, target_id=e.target_id, outcome=e.outcome,
                     source_ip=str(e.source_ip) if e.source_ip else None, request_id=e.request_id, details=e.details)
            for e in db.scalars(q)]
