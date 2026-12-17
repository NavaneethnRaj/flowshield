"""Applications, their draft configuration, and the configuration lifecycle.

Draft:     GET/PUT /applications/{app}/draft, and per-entity CRUD under
           /applications/{app}/{upstreams|routes|workloads|policies|budgets}
Lifecycle: POST /applications/{app}/validate, /publish, /rollback;
           GET /applications/{app}/versions[/{v}], /versions/{a}/diff/{b}
"""

from datetime import datetime
from typing import Annotated, Any

from fastapi import APIRouter, Body, Depends, HTTPException, Path, Request, status
from pydantic import BaseModel, Field, ValidationError
from sqlalchemy import select
from sqlalchemy.exc import IntegrityError
from sqlalchemy.orm import Session

from .. import audit
from .. import models as m
from ..db import get_db
from ..deps import ADMIN_ONLY, READ_ROLES, WRITE_ROLES, now, require
from ..draft import clear_draft, load_document, store_document
from ..services import ConfigInvalid, compile_checked, diff, draft_status, lock_application, publish
from ..spec import (
    APP_NAME,
    ApplicationDocument,
    BudgetSpec,
    PolicySpec,
    RouteSpec,
    UpstreamSpec,
    WorkloadSpec,
    reference_problems,
)

router = APIRouter(prefix="/api/v1/applications", tags=["applications"])
AppPath = Annotated[str, Path(pattern=APP_NAME)]


class ApplicationCreate(BaseModel):
    name: str = Field(pattern=APP_NAME, description="slug; prefix of every compiled name")
    display_name: str = Field(min_length=1, max_length=200)
    description: str = Field("", max_length=4000)
    environment: str = Field("production", pattern="^[a-z0-9-]{1,32}$")
    owner: str | None = Field(None, max_length=200)
    document: ApplicationDocument | None = Field(None, description="optional initial draft")


class ApplicationUpdate(BaseModel):
    display_name: str | None = Field(None, min_length=1, max_length=200)
    description: str | None = Field(None, max_length=4000)
    environment: str | None = Field(None, pattern="^[a-z0-9-]{1,32}$")
    owner: str | None = Field(None, max_length=200)


class ApplicationOut(BaseModel):
    name: str
    display_name: str
    description: str
    environment: str
    owner: str | None
    protection_mode: str
    hostnames: list[str]
    active_version: int | None
    draft_revision: int
    unpublished_changes: bool
    created_at: datetime
    updated_at: datetime


def _get(db: Session, name: str, lock: bool = False) -> m.Application:
    app = lock_application(db, name) if lock else db.scalars(select(m.Application).where(m.Application.name == name)).first()
    if app is None:
        raise HTTPException(status.HTTP_404_NOT_FOUND, detail="application not found")
    return app


def _out(db: Session, app: m.Application) -> ApplicationOut:
    st = draft_status(db, app)
    hosts = db.scalars(select(m.ApplicationHostname.hostname).where(m.ApplicationHostname.application_id == app.id)
                       .order_by(m.ApplicationHostname.hostname)).all()
    return ApplicationOut(name=app.name, display_name=app.display_name, description=app.description,
                          environment=app.environment, owner=app.owner, protection_mode=app.protection_mode,
                          hostnames=list(hosts), active_version=st["active_version"], draft_revision=app.draft_revision,
                          unpublished_changes=st["unpublished_changes"], created_at=app.created_at, updated_at=app.updated_at)


def _save_draft(db: Session, app: m.Application, doc: ApplicationDocument, expected: int | None) -> None:
    if expected is not None and expected != app.draft_revision:
        raise HTTPException(status.HTTP_409_CONFLICT,
                            detail=f"draft changed (revision {app.draft_revision}, expected {expected}); reload and retry")
    problems = reference_problems(doc)
    if problems:
        raise HTTPException(status.HTTP_422_UNPROCESSABLE_CONTENT, detail=problems)
    try:
        store_document(db, app, doc)
    except IntegrityError as e:
        db.rollback()
        msg = "hostname already belongs to another application" if "application_hostnames" in str(e.orig) else "conflict"
        raise HTTPException(status.HTTP_409_CONFLICT, detail=msg) from None
    except ValueError as e:
        db.rollback()
        raise HTTPException(status.HTTP_422_UNPROCESSABLE_CONTENT, detail=[str(e)]) from None
    app.draft_revision += 1
    app.updated_at = now()


@router.get("", response_model=list[ApplicationOut], summary="List applications")
def list_apps(_=Depends(require(*READ_ROLES)), db: Session = Depends(get_db)):
    return [_out(db, a) for a in db.scalars(select(m.Application).order_by(m.Application.name))]


@router.post("", response_model=ApplicationOut, status_code=201, summary="Register an application")
def create_app(body: ApplicationCreate, request: Request, actor=Depends(require(*WRITE_ROLES)), db: Session = Depends(get_db)):
    app = m.Application(name=body.name, display_name=body.display_name, description=body.description,
                        environment=body.environment, owner=body.owner, created_by_id=actor.id)
    db.add(app)
    try:
        db.flush()
    except IntegrityError:
        db.rollback()
        raise HTTPException(status.HTTP_409_CONFLICT, detail="application name already exists") from None
    if body.document is not None:
        _save_draft(db, app, body.document, None)
    audit.record(db, action="application.create", actor=actor, request=request, target_type="application", target_id=app.name,
                 details={"display_name": app.display_name, "environment": app.environment})
    db.commit()
    return _out(db, app)


@router.get("/{app}", response_model=ApplicationOut, summary="Get an application")
def get_app(app: AppPath, _=Depends(require(*READ_ROLES)), db: Session = Depends(get_db)):
    return _out(db, _get(db, app))


@router.patch("/{app}", response_model=ApplicationOut, summary="Update application metadata")
def update_app(app: AppPath, body: ApplicationUpdate, request: Request, actor=Depends(require(*WRITE_ROLES)),
               db: Session = Depends(get_db)):
    a = _get(db, app, lock=True)
    changes = body.model_dump(exclude_none=True)
    for k, v in changes.items():
        setattr(a, k, v)
    a.updated_at = now()
    audit.record(db, action="application.update", actor=actor, request=request, target_type="application", target_id=app,
                 details=changes)
    db.commit()
    return _out(db, a)


@router.delete("/{app}", status_code=204, summary="Delete an application (not while assigned to a gateway)")
def delete_app(app: AppPath, request: Request, actor=Depends(require(*ADMIN_ONLY)), db: Session = Depends(get_db)):
    a = _get(db, app, lock=True)
    if db.scalars(select(m.GatewayApplication).where(m.GatewayApplication.application_id == a.id)).first():
        raise HTTPException(status.HTTP_409_CONFLICT, detail="application is assigned to a gateway; unassign it first")
    a.active_version_id = None
    clear_draft(db, a.id)  # draft references use NO ACTION: remove them in order
    db.delete(a)
    audit.record(db, action="application.delete", actor=actor, request=request, target_type="application", target_id=app)
    db.commit()


# ---- draft ------------------------------------------------------------------------------

class DraftOut(BaseModel):
    application: str
    draft_revision: int
    unpublished_changes: bool
    active_version: int | None
    document: ApplicationDocument


@router.get("/{app}/draft", response_model=DraftOut, response_model_exclude_none=True, summary="The draft configuration")
def get_draft(app: AppPath, _=Depends(require(*READ_ROLES)), db: Session = Depends(get_db)):
    a = _get(db, app)
    st = draft_status(db, a)
    return DraftOut(application=a.name, draft_revision=a.draft_revision, unpublished_changes=st["unpublished_changes"],
                    active_version=st["active_version"], document=load_document(db, a))


@router.put("/{app}/draft", response_model=DraftOut, response_model_exclude_none=True,
            summary="Replace the whole draft (optimistic concurrency: expected_draft_revision)")
def put_draft(app: AppPath, document: ApplicationDocument, request: Request, expected_draft_revision: int | None = None,
              actor=Depends(require(*WRITE_ROLES)), db: Session = Depends(get_db)):
    a = _get(db, app, lock=True)
    _save_draft(db, a, document, expected_draft_revision)
    audit.record(db, action="draft.replace", actor=actor, request=request, target_type="application", target_id=app,
                 details={"draft_revision": a.draft_revision})
    db.commit()
    return get_draft(app, None, db)


# Per-entity CRUD: each change edits the draft document under the application lock.
_KINDS: dict[str, Any] = {"upstreams": UpstreamSpec, "routes": RouteSpec, "workloads": WorkloadSpec,
                          "policies": PolicySpec, "budgets": BudgetSpec}


def _entity_routes(kind: str, spec: type[BaseModel]) -> None:
    singular = kind[:-1] if kind != "policies" else "policy"

    @router.get(f"/{{app}}/{kind}", response_model=list[spec], response_model_exclude_none=True,
                summary=f"List the draft's {kind}", name=f"list_{kind}")
    def list_(app: AppPath, _=Depends(require(*READ_ROLES)), db: Session = Depends(get_db)):
        return getattr(load_document(db, _get(db, app)), kind)

    @router.get(f"/{{app}}/{kind}/{{name}}", response_model=spec, response_model_exclude_none=True,
                summary=f"Get a draft {singular}", name=f"get_{singular}")
    def get_(app: AppPath, name: str, _=Depends(require(*READ_ROLES)), db: Session = Depends(get_db)):
        for e in getattr(load_document(db, _get(db, app)), kind):
            if e.name == name:
                return e
        raise HTTPException(status.HTTP_404_NOT_FOUND, detail=f"{singular} not found")

    def mutate(app: str, request: Request, actor, db: Session, action: str, name: str, fn) -> None:
        a = _get(db, app, lock=True)
        doc = load_document(db, a)
        items = list(getattr(doc, kind))
        items = fn(items)
        try:
            doc = ApplicationDocument.model_validate({**doc.model_dump(exclude_none=True), kind: [
                i.model_dump(exclude_none=True) for i in items]})
        except ValidationError as e:
            raise HTTPException(status.HTTP_422_UNPROCESSABLE_CONTENT, detail=[x["msg"] for x in e.errors()]) from None
        _save_draft(db, a, doc, None)
        audit.record(db, action=f"{singular}.{action}", actor=actor, request=request, target_type=singular,
                     target_id=f"{app}.{name}", details={"draft_revision": a.draft_revision})
        db.commit()

    @router.post(f"/{{app}}/{kind}", response_model=spec, response_model_exclude_none=True, status_code=201,
                 summary=f"Add a {singular} to the draft", name=f"create_{singular}")
    def create(app: AppPath, request: Request, body: spec = Body(...), actor=Depends(require(*WRITE_ROLES)),  # type: ignore[valid-type]
               db: Session = Depends(get_db)):
        def fn(items):
            if any(i.name == body.name for i in items):
                raise HTTPException(status.HTTP_409_CONFLICT, detail=f"{singular} {body.name!r} already exists")
            return [*items, body]
        mutate(app, request, actor, db, "create", body.name, fn)
        return body

    @router.put(f"/{{app}}/{kind}/{{name}}", response_model=spec, response_model_exclude_none=True,
                summary=f"Replace a draft {singular}", name=f"update_{singular}")
    def update(app: AppPath, name: str, request: Request, body: spec = Body(...),  # type: ignore[valid-type]
               actor=Depends(require(*WRITE_ROLES)), db: Session = Depends(get_db)):
        if body.name != name:
            raise HTTPException(status.HTTP_422_UNPROCESSABLE_CONTENT, detail="renaming is not supported: delete and re-create")

        def fn(items):
            if not any(i.name == name for i in items):
                raise HTTPException(status.HTTP_404_NOT_FOUND, detail=f"{singular} not found")
            return [body if i.name == name else i for i in items]
        mutate(app, request, actor, db, "update", name, fn)
        return body

    @router.delete(f"/{{app}}/{kind}/{{name}}", status_code=204, summary=f"Remove a {singular} from the draft",
                   name=f"delete_{singular}")
    def remove(app: AppPath, name: str, request: Request, actor=Depends(require(*WRITE_ROLES)), db: Session = Depends(get_db)):
        def fn(items):
            if not any(i.name == name for i in items):
                raise HTTPException(status.HTTP_404_NOT_FOUND, detail=f"{singular} not found")
            return [i for i in items if i.name != name]
        try:
            mutate(app, request, actor, db, "delete", name, fn)
        except HTTPException as e:
            if e.status_code == 422:  # the rest of the draft still references it
                raise HTTPException(status.HTTP_409_CONFLICT, detail=e.detail) from None
            raise


for _kind, _spec in _KINDS.items():
    _entity_routes(_kind, _spec)


# ---- lifecycle ----------------------------------------------------------------------------

class ValidationOut(BaseModel):
    valid: bool
    errors: list[str]
    content_hash: str | None = None
    compiled: dict | None = Field(None, description="the application's fragment of gateway snapshots")


@router.post("/{app}/validate", response_model=ValidationOut, summary="Validate the draft (nothing is published)")
def validate_draft(app: AppPath, _=Depends(require(*READ_ROLES)), db: Session = Depends(get_db)):
    from ..services import check_gateways

    a = _get(db, app)
    doc = load_document(db, a)
    try:
        c = compile_checked(a, doc)
    except ConfigInvalid as e:
        return ValidationOut(valid=False, errors=e.errors)
    errors = check_gateways(db, a, c.fragment)
    return ValidationOut(valid=not errors, errors=errors, content_hash=c.content_hash, compiled=c.fragment)


class PublishRequest(BaseModel):
    comment: str = Field("", max_length=2000)
    expected_draft_revision: int | None = Field(None, description="refuse if the draft changed since you reviewed it")


class VersionOut(BaseModel):
    version: int
    schema_version: str
    content_hash: str
    comment: str
    active: bool
    rolled_back_from: int | None
    created_by: str | None
    created_at: datetime
    content: dict | None = None
    compiled: dict | None = None


def _vout(db: Session, app: m.Application, v: m.ConfigVersion, full: bool = False) -> VersionOut:
    who = db.get(m.Administrator, v.created_by_id) if v.created_by_id else None
    return VersionOut(version=v.version, schema_version=v.schema_version, content_hash=v.content_hash, comment=v.comment,
                      active=app.active_version_id == v.id, rolled_back_from=v.rolled_back_from,
                      created_by=who.username if who else None, created_at=v.created_at,
                      content=v.content if full else None, compiled=v.compiled if full else None)


def _invalid(db: Session, request: Request, actor, app: str, action: str, e: ConfigInvalid):
    db.rollback()
    audit.record(db, action=action, outcome="failure", actor=actor, request=request, target_type="application", target_id=app,
                 details={"errors": e.errors[:20]}, commit=True)
    raise HTTPException(status.HTTP_422_UNPROCESSABLE_CONTENT, detail={"message": "configuration is invalid", "errors": e.errors})


@router.post("/{app}/publish", response_model=VersionOut, status_code=201,
             summary="Publish the draft as a new immutable version and activate it atomically")
def publish_draft(app: AppPath, body: PublishRequest, request: Request, actor=Depends(require(*WRITE_ROLES)),
                  db: Session = Depends(get_db)):
    a = _get(db, app, lock=True)
    if body.expected_draft_revision is not None and body.expected_draft_revision != a.draft_revision:
        raise HTTPException(status.HTTP_409_CONFLICT, detail=f"draft changed (revision {a.draft_revision})")
    doc = load_document(db, a)
    try:
        v = publish(db, a, doc, actor_id=actor.id, comment=body.comment)
    except ConfigInvalid as e:
        _invalid(db, request, actor, app, "config.publish", e)
    audit.record(db, action="config.publish", actor=actor, request=request, target_type="application", target_id=app,
                 details={"version": v.version, "content_hash": v.content_hash, "comment": body.comment})
    db.commit()
    return _vout(db, a, v)


class RollbackRequest(BaseModel):
    version: int = Field(ge=1, description="the version whose content becomes active again")
    comment: str = Field("", max_length=2000)
    restore_draft: bool = Field(True, description="also reset the draft to that version's content")


@router.post("/{app}/rollback", response_model=VersionOut, status_code=201,
             summary="Roll back: publish a copy of an earlier version as a new version")
def rollback(app: AppPath, body: RollbackRequest, request: Request, actor=Depends(require(*WRITE_ROLES)),
             db: Session = Depends(get_db)):
    a = _get(db, app, lock=True)
    old = db.scalars(select(m.ConfigVersion).where(m.ConfigVersion.application_id == a.id,
                                                   m.ConfigVersion.version == body.version)).first()
    if old is None:
        raise HTTPException(status.HTTP_404_NOT_FOUND, detail="version not found")
    doc = ApplicationDocument.model_validate(old.content)
    try:
        v = publish(db, a, doc, actor_id=actor.id, comment=body.comment or f"rollback to version {body.version}",
                    rolled_back_from=body.version)
    except ConfigInvalid as e:  # e.g. another application on a shared gateway now conflicts
        _invalid(db, request, actor, app, "config.rollback", e)
    if body.restore_draft:
        store_document(db, a, doc)
        a.draft_revision += 1
    audit.record(db, action="config.rollback", actor=actor, request=request, target_type="application", target_id=app,
                 details={"to_version": body.version, "new_version": v.version, "restore_draft": body.restore_draft})
    db.commit()
    return _vout(db, a, v)


@router.get("/{app}/versions", response_model=list[VersionOut], response_model_exclude_none=True,
            summary="Configuration history (newest first)")
def versions(app: AppPath, limit: int = 50, _=Depends(require(*READ_ROLES)), db: Session = Depends(get_db)):
    a = _get(db, app)
    rows = db.scalars(select(m.ConfigVersion).where(m.ConfigVersion.application_id == a.id)
                      .order_by(m.ConfigVersion.version.desc()).limit(max(1, min(limit, 500)))).all()
    return [_vout(db, a, v) for v in rows]


def _version(db: Session, a: m.Application, n: int) -> m.ConfigVersion:
    v = db.scalars(select(m.ConfigVersion).where(m.ConfigVersion.application_id == a.id, m.ConfigVersion.version == n)).first()
    if v is None:
        raise HTTPException(status.HTTP_404_NOT_FOUND, detail=f"version {n} not found")
    return v


@router.get("/{app}/versions/{version}", response_model=VersionOut, response_model_exclude_none=True,
            summary="One version, with its document and compiled fragment")
def get_version(app: AppPath, version: int, _=Depends(require(*READ_ROLES)), db: Session = Depends(get_db)):
    a = _get(db, app)
    return _vout(db, a, _version(db, a, version), full=True)


@router.get("/{app}/versions/{a}/diff/{b}", summary="Differences between two versions (b relative to a); 'draft' allowed for b")
def version_diff(app: AppPath, a: int, b: str, _=Depends(require(*READ_ROLES)), db: Session = Depends(get_db)):
    ap = _get(db, app)
    left = _version(db, ap, a).content
    if b == "draft":
        right = load_document(db, ap).model_dump(mode="json", exclude_none=True)
    elif b.isdigit():
        right = _version(db, ap, int(b)).content
    else:
        raise HTTPException(status.HTTP_422_UNPROCESSABLE_CONTENT, detail="b must be a version number or 'draft'")
    return {"from": a, "to": b, "changes": diff(left, right)}
