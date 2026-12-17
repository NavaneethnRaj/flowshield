"""Configuration distribution (gateway side): register, config pull, heartbeat, ack.

Gateways authenticate with their own credential (Bearer fsg_...), which is
scoped to these four endpoints only. The gateway always initiates; nothing
here is on the gateway's request path (ADR-0004, ADR-0017).
"""

from typing import Literal

from fastapi import APIRouter, Depends, Header, HTTPException, Request, Response, status
from pydantic import BaseModel, Field
from sqlalchemy import delete, select
from sqlalchemy.orm import Session

from .. import audit
from .. import models as m
from ..db import get_db
from ..deps import current_gateway, now
from ..services import gateway_snapshot

router = APIRouter(prefix="/api/v1/gateway", tags=["distribution"])
MAX_INSTANCES_PER_GATEWAY = 200
SYNC_EVENTS_KEPT = 50


class Register(BaseModel):
    instance_id: str = Field(min_length=1, max_length=128, pattern=r"^[^\s/]+$")
    gateway_version: str = Field("", max_length=64)
    hostname: str = Field("", max_length=253)
    schema_versions: list[str] = Field(default_factory=list, max_length=8)
    active_revision: str = Field("", max_length=80)
    config_source: str = Field("", max_length=16)


class Heartbeat(BaseModel):
    instance_id: str = Field(min_length=1, max_length=128, pattern=r"^[^\s/]+$")
    gateway_version: str = Field("", max_length=64)
    active_revision: str = Field("", max_length=80)
    config_source: str = Field("", max_length=16)
    status: Literal["ok", "degraded", "not_configured"] = "ok"
    last_error: str = Field("", max_length=4000)
    uptime_seconds: int = Field(0, ge=0)


class Ack(BaseModel):
    instance_id: str = Field(min_length=1, max_length=128, pattern=r"^[^\s/]+$")
    revision: str = Field(max_length=80)
    result: Literal["applied", "rejected"]
    error: str = Field("", max_length=4000)


def _instance(db: Session, gw: m.Gateway, instance_id: str, request: Request) -> m.GatewayInstance:
    inst = db.scalars(select(m.GatewayInstance).where(m.GatewayInstance.gateway_id == gw.id,
                                                      m.GatewayInstance.instance_id == instance_id)).first()
    if inst is None:
        # Bounded: forget the least recently seen instances (e.g. replaced containers).
        rows = db.scalars(select(m.GatewayInstance.id).where(m.GatewayInstance.gateway_id == gw.id)
                          .order_by(m.GatewayInstance.last_seen_at.desc()).offset(MAX_INSTANCES_PER_GATEWAY - 1)).all()
        if rows:
            db.execute(delete(m.GatewayInstance).where(m.GatewayInstance.id.in_(rows)))
        inst = m.GatewayInstance(gateway_id=gw.id, instance_id=instance_id)
        db.add(inst)
    inst.last_seen_at = now()
    inst.last_ip = audit.client_ip(request)
    return inst


@router.post("/register", summary="Gateway instance registration")
def register(body: Register, request: Request, gw: m.Gateway = Depends(current_gateway), db: Session = Depends(get_db)):
    if body.schema_versions and "1" not in body.schema_versions:
        raise HTTPException(status.HTTP_422_UNPROCESSABLE_CONTENT, detail="gateway does not support snapshot schema 1")
    inst = _instance(db, gw, body.instance_id, request)
    inst.hostname, inst.gateway_version, inst.schema_versions = body.hostname, body.gateway_version, body.schema_versions
    inst.active_revision, inst.config_source, inst.registered_at = body.active_revision, body.config_source, now()
    audit.record(db, action="gateway.register", actor=gw, actor_type="gateway", request=request, target_type="gateway_instance",
                 target_id=f"{gw.name}/{body.instance_id}", details={"version": body.gateway_version,
                                                                     "active_revision": body.active_revision})
    db.commit()
    return {"gateway": gw.name, "instance_id": body.instance_id}


@router.get("/config", summary="Pull the gateway's configuration snapshot (ETag / If-None-Match)",
            responses={200: {"description": "snapshot envelope"}, 204: {"description": "nothing published yet"},
                       304: {"description": "unchanged"}})
def config(request: Request, if_none_match: str | None = Header(None), gw: m.Gateway = Depends(current_gateway),
           db: Session = Depends(get_db)):
    try:
        snap = gateway_snapshot(db, gw)
    except ValueError as e:  # an inconsistent assignment; the gateway keeps its configuration
        raise HTTPException(status.HTTP_503_SERVICE_UNAVAILABLE, detail=str(e)) from None
    if snap is None:
        return Response(status_code=204)
    body, rev, _ = snap
    etag = f'"{rev}"'
    headers = {"ETag": etag, "Cache-Control": "no-store"}
    if if_none_match and etag in [t.strip() for t in if_none_match.split(",")]:
        return Response(status_code=304, headers=headers)
    return Response(content=body, media_type="application/json", headers=headers)


@router.post("/heartbeat", summary="Gateway liveness and active revision")
def heartbeat(body: Heartbeat, request: Request, gw: m.Gateway = Depends(current_gateway), db: Session = Depends(get_db)):
    inst = _instance(db, gw, body.instance_id, request)
    inst.gateway_version = body.gateway_version or inst.gateway_version
    inst.active_revision, inst.config_source = body.active_revision, body.config_source
    inst.status, inst.last_error = body.status, body.last_error
    db.commit()
    return {"ok": True}


@router.post("/ack", summary="Acknowledge a configuration revision (applied or rejected)")
def ack(body: Ack, request: Request, gw: m.Gateway = Depends(current_gateway), db: Session = Depends(get_db)):
    inst = _instance(db, gw, body.instance_id, request)
    db.flush()
    inst.last_ack_revision, inst.last_ack_result, inst.last_ack_error, inst.last_ack_at = (
        body.revision, body.result, body.error or None, now())
    db.add(m.GatewaySyncEvent(instance_pk=inst.id, revision=body.revision, result=body.result, error=body.error))
    db.flush()
    old = db.scalars(select(m.GatewaySyncEvent.id).where(m.GatewaySyncEvent.instance_pk == inst.id)
                     .order_by(m.GatewaySyncEvent.occurred_at.desc(), m.GatewaySyncEvent.id.desc()).offset(SYNC_EVENTS_KEPT)).all()
    if old:
        db.execute(delete(m.GatewaySyncEvent).where(m.GatewaySyncEvent.id.in_(old)))
    audit.record(db, action=f"gateway.config_{body.result}", outcome="success" if body.result == "applied" else "failure",
                 actor=gw, actor_type="gateway", request=request, target_type="gateway_instance",
                 target_id=f"{gw.name}/{body.instance_id}", details={"revision": body.revision, "error": body.error[:2000]})
    db.commit()
    return {"ok": True}
