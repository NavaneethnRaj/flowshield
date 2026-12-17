"""Configuration lifecycle: validate, publish (atomic activation), rollback, distribution."""

import threading
from collections import OrderedDict
from dataclasses import dataclass

from sqlalchemy import func, select
from sqlalchemy.orm import Session

from . import models as m
from .compiler import assemble, canonical, compile_application, envelope, revision_of
from .draft import load_document
from .settings import get_settings
from .snapshot import SCHEMA_VERSION
from .snapshot.validate import validate_document
from .spec import ApplicationDocument, reference_problems


class ConfigInvalid(Exception):
    def __init__(self, errors: list[str]):
        super().__init__("; ".join(errors[:5]))
        self.errors = errors


@dataclass
class Compiled:
    document: ApplicationDocument
    fragment: dict
    content_hash: str


def compile_checked(app: m.Application, doc: ApplicationDocument) -> Compiled:
    """Validate one application on its own (references, compiled snapshot rules)."""
    errors = reference_problems(doc)
    if not doc.upstreams:
        errors.append("an application needs at least one upstream")
    if errors:
        raise ConfigInvalid(errors)
    fragment = compile_application(app.name, doc)
    config = assemble([(app.name, fragment)])
    _, errs = validate_document(config, allowed_upstream_hosts=get_settings().allowed_upstream_hosts)
    if errs:
        raise ConfigInvalid(errs)
    content = doc.model_dump(mode="json", exclude_none=True)
    return Compiled(doc, fragment, revision_of(canonical(content)))


def _active_fragments(db: Session, gateway_id: int, override: tuple[int, dict] | None = None) -> list[tuple[str, int, dict]]:
    rows = db.execute(
        select(m.Application.id, m.Application.name, m.ConfigVersion.version, m.ConfigVersion.compiled)
        .join(m.GatewayApplication, m.GatewayApplication.application_id == m.Application.id)
        .join(m.ConfigVersion, m.ConfigVersion.id == m.Application.active_version_id, isouter=True)
        .where(m.GatewayApplication.gateway_id == gateway_id)
        .order_by(m.Application.name)).all()
    out = []
    for app_id, name, version, compiled in rows:
        if override and app_id == override[0]:
            out.append((name, -1, override[1]))
        elif compiled is not None:
            out.append((name, version, compiled))
    return out


def check_gateways(db: Session, app: m.Application, fragment: dict | None) -> list[str]:
    """Validate every gateway snapshot the application is part of, with `fragment` as its config."""
    errors = []
    gws = db.execute(select(m.Gateway.id, m.Gateway.name).join(m.GatewayApplication)
                     .where(m.GatewayApplication.application_id == app.id)).all()
    for gid, gname in gws:
        frags = _active_fragments(db, gid, (app.id, fragment) if fragment is not None else None)
        if not frags:
            continue
        try:
            config = assemble([(n, f) for n, _, f in frags])
        except ValueError as e:
            errors.append(f"gateway {gname}: {e}")
            continue
        _, errs = validate_document(config, allowed_upstream_hosts=get_settings().allowed_upstream_hosts)
        errors += [f"gateway {gname}: {e}" for e in errs]
    return errors


def lock_application(db: Session, name: str) -> m.Application | None:
    return db.scalars(select(m.Application).where(m.Application.name == name).with_for_update()).first()


def publish(db: Session, app: m.Application, doc: ApplicationDocument, *, actor_id: int | None, comment: str,
            rolled_back_from: int | None = None) -> m.ConfigVersion:
    """Create the next immutable version and activate it. Caller holds the row lock and commits.

    Activation is the single UPDATE of applications.active_version_id inside
    the same transaction as the INSERT: readers see the old or the new
    version, never a partial one.
    """
    compiled = compile_checked(app, doc)
    errors = check_gateways(db, app, compiled.fragment)
    if errors:
        raise ConfigInvalid(errors)
    last = db.scalar(select(func.max(m.ConfigVersion.version)).where(m.ConfigVersion.application_id == app.id)) or 0
    v = m.ConfigVersion(application_id=app.id, version=last + 1, schema_version=SCHEMA_VERSION,
                        content=doc.model_dump(mode="json", exclude_none=True), compiled=compiled.fragment,
                        content_hash=compiled.content_hash, comment=comment, created_by_id=actor_id,
                        rolled_back_from=rolled_back_from)
    db.add(v)
    db.flush()
    app.active_version_id = v.id
    app.updated_at = func.now()
    db.flush()
    return v


def draft_status(db: Session, app: m.Application) -> dict:
    doc = load_document(db, app)
    h = revision_of(canonical(doc.model_dump(mode="json", exclude_none=True)))
    active = db.get(m.ConfigVersion, app.active_version_id) if app.active_version_id else None
    return {"draft_revision": app.draft_revision, "draft_hash": h,
            "active_version": active.version if active else None,
            "unpublished_changes": active is None or active.content_hash != h}


def diff(a, b, path: str = "") -> list[dict]:
    """Structural difference between two JSON documents (lists of named entities matched by name)."""
    out: list[dict] = []
    if isinstance(a, dict) and isinstance(b, dict):
        for k in sorted(set(a) | set(b)):
            p = f"{path}.{k}" if path else k
            if k not in a:
                out.append({"path": p, "change": "added", "new": b[k]})
            elif k not in b:
                out.append({"path": p, "change": "removed", "old": a[k]})
            else:
                out += diff(a[k], b[k], p)
    elif isinstance(a, list) and isinstance(b, list) and all(isinstance(x, dict) and "name" in x for x in a + b):
        an, bn = {x["name"]: x for x in a}, {x["name"]: x for x in b}
        for n in list(an) + [n for n in bn if n not in an]:
            p = f"{path}[{n}]"
            if n not in bn:
                out.append({"path": p, "change": "removed", "old": an[n]})
            elif n not in an:
                out.append({"path": p, "change": "added", "new": bn[n]})
            else:
                out += diff(an[n], bn[n], p)
    elif a != b:
        out.append({"path": path, "change": "modified", "old": a, "new": b})
    return out


# ---- distribution -------------------------------------------------------------------

class _SnapshotCache:
    """Compiled snapshot bytes per (gateway, active versions): bounded LRU."""

    def __init__(self, size: int = 256):
        self.size, self._d, self._lock = size, OrderedDict(), threading.Lock()

    def get(self, key):
        with self._lock:
            v = self._d.get(key)
            if v is not None:
                self._d.move_to_end(key)
            return v

    def put(self, key, value):
        with self._lock:
            self._d[key] = value
            self._d.move_to_end(key)
            while len(self._d) > self.size:
                self._d.popitem(last=False)


_cache = _SnapshotCache()


def gateway_snapshot(db: Session, gateway: m.Gateway) -> tuple[bytes, str, list[dict]] | None:
    """(body, revision, applications) for a gateway, or None when nothing is published for it."""
    frags = _active_fragments(db, gateway.id)
    if not frags:
        return None
    key = (gateway.id, tuple((n, v) for n, v, _ in frags))
    hit = _cache.get(key)
    if hit is not None and hit[0] is not None:
        return hit
    apps = [{"name": n, "version": v} for n, v, _ in frags]
    config = assemble([(n, f) for n, _, f in frags])
    body, rev = envelope(config, apps)
    _cache.put(key, (body, rev, apps))
    return body, rev, apps
