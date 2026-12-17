"""Draft configuration: application document <-> relational tables.

The draft of an application is the content of its child tables. Reading
assembles an ApplicationDocument; writing replaces the child rows in the
caller's transaction (the application row is locked by the caller), so a
draft is always referentially consistent.
"""

from sqlalchemy import delete, select
from sqlalchemy.orm import Session

from . import models as m
from .snapshot.durations import format_duration, parse_duration
from .snapshot.schema import parse_byte_size
from .spec import ApplicationDocument, BudgetSpec, PolicySpec, RouteSpec, UpstreamSpec, WorkloadSpec


def _ms(d: str | None) -> int | None:
    if d is None:
        return None
    ms = round(parse_duration(d) * 1000)
    if ms < 1:
        raise ValueError(f"duration {d!r} must be at least 1ms")
    return ms


def _dur(ms: int | None) -> str | None:
    return None if ms is None else format_duration(ms / 1000)


def _settings(model, fields: tuple[str, ...]) -> dict:
    return {k: v for k, v in model.model_dump(include=set(fields), exclude_none=True).items()}


def load_document(db: Session, app: m.Application) -> ApplicationDocument:
    aid = app.id
    hosts = db.scalars(select(m.ApplicationHostname.hostname).where(m.ApplicationHostname.application_id == aid)
                       .order_by(m.ApplicationHostname.hostname)).all()
    ups = db.scalars(select(m.Upstream).where(m.Upstream.application_id == aid).order_by(m.Upstream.id)).all()
    pols = db.scalars(select(m.ProtectionPolicy).where(m.ProtectionPolicy.application_id == aid)
                      .order_by(m.ProtectionPolicy.id)).all()
    buds = db.scalars(select(m.Budget).where(m.Budget.application_id == aid).order_by(m.Budget.id)).all()
    wls = db.scalars(select(m.Workload).where(m.Workload.application_id == aid).order_by(m.Workload.id)).all()
    rts = db.scalars(select(m.Route).where(m.Route.application_id == aid).order_by(m.Route.position, m.Route.id)).all()
    up_name = {u.id: u.name for u in ups}
    pol_name = {p.id: p.name for p in pols}
    bud_name = {b.id: b.name for b in buds}
    wl_name = {w.id: w.name for w in wls}
    uses: dict[int, list] = {}
    if wls:
        for wb in db.scalars(select(m.WorkloadBudget).where(m.WorkloadBudget.workload_id.in_(list(wl_name)))
                             .order_by(m.WorkloadBudget.workload_id, m.WorkloadBudget.budget_id)).all():
            uses.setdefault(wb.workload_id, []).append({"name": bud_name[wb.budget_id], "cost": wb.cost})
    return ApplicationDocument(
        hostnames=list(hosts),
        protection_mode=app.protection_mode,
        upstreams=[UpstreamSpec(name=u.name, url=u.url, default=u.is_default, preserve_host=u.preserve_host,
                                request_timeout=_dur(u.request_timeout_ms),
                                response_header_timeout=_dur(u.response_header_timeout_ms),
                                dial_timeout=_dur(u.dial_timeout_ms), max_concurrency=u.max_concurrency, **u.settings)
                   for u in ups],
        policies=[PolicySpec(name=p.name, admission=p.admission, priority=p.priority, weight=p.weight,
                             deadline=_dur(p.deadline_ms), **p.settings) for p in pols],
        budgets=[BudgetSpec(name=b.name, max_concurrency=b.max_concurrency, **b.settings) for b in buds],
        workloads=[WorkloadSpec(name=w.name, policy=pol_name.get(w.policy_id), default=w.is_default,
                                max_concurrency=w.max_concurrency, budgets=uses.get(w.id), **w.settings) for w in wls],
        routes=[RouteSpec(name=r.name, path_prefix=r.path_prefix, path=r.path_template, methods=r.methods,
                          header_source=r.header_source, upstream=up_name.get(r.upstream_id),
                          workload=wl_name.get(r.workload_id), max_concurrency=r.max_concurrency,
                          max_request_body_bytes=r.max_request_body_bytes, **r.settings) for r in rts],
    )


_UP_SETTINGS = ("concurrency", "rate_limit", "circuit_breaker", "tls_server_name")
_POL_SETTINGS = ("queue", "rate_limit", "client_rate_limit", "concurrency", "long_lived")
_WL_SETTINGS = ("admission", "priority", "weight", "deadline", "queue", "rate_limit", "client_rate_limit", "concurrency",
                "long_lived")
_RT_SETTINGS = ("headers", "concurrency", "rate_limit")


def clear_draft(db: Session, aid: int) -> None:
    """Delete every draft row of an application, in reference order."""
    db.execute(delete(m.Route).where(m.Route.application_id == aid))
    db.execute(delete(m.Workload).where(m.Workload.application_id == aid))  # workload_budgets cascade
    db.execute(delete(m.Budget).where(m.Budget.application_id == aid))
    db.execute(delete(m.ProtectionPolicy).where(m.ProtectionPolicy.application_id == aid))
    db.execute(delete(m.Upstream).where(m.Upstream.application_id == aid))
    db.execute(delete(m.ApplicationHostname).where(m.ApplicationHostname.application_id == aid))
    db.flush()


def store_document(db: Session, app: m.Application, doc: ApplicationDocument) -> None:
    """Replace the application's draft. Caller holds the application row lock and commits."""
    aid = app.id
    clear_draft(db, aid)
    app.protection_mode = doc.protection_mode
    for h in doc.hostnames:
        db.add(m.ApplicationHostname(application_id=aid, hostname=h))
    ups = {}
    for u in doc.upstreams:
        row = m.Upstream(application_id=aid, name=u.name, url=u.url, is_default=u.default, preserve_host=u.preserve_host,
                         request_timeout_ms=_ms(u.request_timeout), response_header_timeout_ms=_ms(u.response_header_timeout),
                         dial_timeout_ms=_ms(u.dial_timeout), max_concurrency=u.max_concurrency,
                         settings=_settings(u, _UP_SETTINGS))
        db.add(row)
        ups[u.name] = row
    pols = {}
    for p in doc.policies:
        row = m.ProtectionPolicy(application_id=aid, name=p.name, admission=p.admission, priority=p.priority, weight=p.weight,
                                 deadline_ms=_ms(p.deadline), settings=_settings(p, _POL_SETTINGS))
        db.add(row)
        pols[p.name] = row
    buds = {}
    for b in doc.budgets:
        row = m.Budget(application_id=aid, name=b.name, max_concurrency=b.max_concurrency,
                       settings=_settings(b, ("concurrency",)))
        db.add(row)
        buds[b.name] = row
    db.flush()
    wls = {}
    for w in doc.workloads:
        row = m.Workload(application_id=aid, name=w.name, policy_id=pols[w.policy].id if w.policy else None,
                         is_default=w.default, max_concurrency=w.max_concurrency, settings=_settings(w, _WL_SETTINGS))
        db.add(row)
        wls[w.name] = (row, w)
    db.flush()
    for row, w in wls.values():
        for b in w.budgets or []:
            db.add(m.WorkloadBudget(workload_id=row.id, budget_id=buds[b.name].id, cost=b.cost or 1))
    for i, r in enumerate(doc.routes):
        db.add(m.Route(application_id=aid, name=r.name, position=i, path_prefix=r.path_prefix, path_template=r.path,
                       methods=r.methods, header_source=r.header_source,
                       upstream_id=ups[r.upstream].id if r.upstream else None,
                       workload_id=wls[r.workload][0].id if r.workload else None, max_concurrency=r.max_concurrency,
                       max_request_body_bytes=None if r.max_request_body_bytes is None else parse_byte_size(r.max_request_body_bytes),
                       settings=_settings(r, _RT_SETTINGS)))
    db.flush()
