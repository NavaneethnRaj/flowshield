"""SQLAlchemy models (PostgreSQL). Schema changes go through Alembic migrations.

Data model (docs/adr/0019-control-plane-data-model.md):

- roles, administrators, admin_sessions: authentication and RBAC.
- applications (+ application_hostnames): one protected application each.
  The application's *draft* configuration is the current content of its
  child tables: upstreams, protection_policies, budgets, workloads
  (+ workload_budgets) and routes. Foreign keys keep the draft referentially
  consistent (a route cannot point at a missing upstream). References between
  draft entities use NO ACTION: rows are removed in reference order
  (draft.clear_draft) before an application is deleted.
- config_versions: immutable published versions (source document + compiled
  fragment + hash). applications.active_version_id is the atomic activation
  pointer, changed in one transaction.
- gateways (+ gateway_applications): a gateway credential (hashed token) and
  the applications it serves. gateway_instances: running processes that
  registered with it (heartbeats, active revision, last acknowledgement).
  gateway_sync_events: bounded per-instance history of applied/rejected revisions.
- audit_events: append-only (UPDATE/DELETE rejected by a trigger).
"""

from datetime import datetime

from sqlalchemy import (
    BigInteger,
    Boolean,
    CheckConstraint,
    DateTime,
    ForeignKey,
    Index,
    Integer,
    SmallInteger,
    String,
    Text,
    UniqueConstraint,
    func,
    text,
)
from sqlalchemy.dialects.postgresql import ARRAY, INET, JSONB
from sqlalchemy.orm import DeclarativeBase, Mapped, mapped_column, relationship

APP_NAME_RE = "^[a-z0-9][a-z0-9-]{0,29}$"
ENTITY_NAME_RE = "^[a-z0-9][a-z0-9_-]{0,31}$"
GATEWAY_NAME_RE = "^[a-z0-9][a-z0-9_-]{0,62}$"
USERNAME_RE = "^[A-Za-z0-9._@-]{3,64}$"


class Base(DeclarativeBase):
    pass


def _ts(nullable: bool = False, default: bool = True) -> Mapped[datetime]:
    return mapped_column(DateTime(timezone=True), nullable=nullable, server_default=func.now() if default else None)


class Role(Base):
    __tablename__ = "roles"
    id: Mapped[int] = mapped_column(SmallInteger, primary_key=True)
    name: Mapped[str] = mapped_column(String(32), unique=True)
    description: Mapped[str] = mapped_column(Text)


class Administrator(Base):
    __tablename__ = "administrators"
    __table_args__ = (
        CheckConstraint(f"username ~ '{USERNAME_RE}'", name="ck_administrators_username"),
        CheckConstraint("failed_login_count >= 0", name="ck_administrators_failed_logins"),
        Index("uq_administrators_username_lower", text("lower(username)"), unique=True),
    )
    id: Mapped[int] = mapped_column(Integer, primary_key=True)
    username: Mapped[str] = mapped_column(String(64))
    password_hash: Mapped[str] = mapped_column(Text)
    role_id: Mapped[int] = mapped_column(ForeignKey("roles.id", ondelete="RESTRICT"), index=True)
    is_active: Mapped[bool] = mapped_column(Boolean, server_default=text("true"))
    failed_login_count: Mapped[int] = mapped_column(Integer, server_default=text("0"))
    locked_until: Mapped[datetime | None] = mapped_column(DateTime(timezone=True))
    last_login_at: Mapped[datetime | None] = mapped_column(DateTime(timezone=True))
    password_changed_at: Mapped[datetime] = _ts()
    created_at: Mapped[datetime] = _ts()
    updated_at: Mapped[datetime] = _ts()
    role: Mapped[Role] = relationship(lazy="joined", innerjoin=True)


class AdminSession(Base):
    __tablename__ = "admin_sessions"
    __table_args__ = (Index("ix_admin_sessions_admin_active", "administrator_id", postgresql_where=text("revoked_at IS NULL")),)
    id: Mapped[int] = mapped_column(BigInteger, primary_key=True)
    administrator_id: Mapped[int] = mapped_column(ForeignKey("administrators.id", ondelete="CASCADE"))
    token_hash: Mapped[str] = mapped_column(String(64), unique=True)  # SHA-256 of the bearer token
    created_at: Mapped[datetime] = _ts()
    expires_at: Mapped[datetime] = mapped_column(DateTime(timezone=True), index=True)
    last_used_at: Mapped[datetime | None] = mapped_column(DateTime(timezone=True))
    revoked_at: Mapped[datetime | None] = mapped_column(DateTime(timezone=True))
    client_ip: Mapped[str | None] = mapped_column(INET)
    administrator: Mapped[Administrator] = relationship(lazy="joined")


class Application(Base):
    __tablename__ = "applications"
    __table_args__ = (
        CheckConstraint(f"name ~ '{APP_NAME_RE}'", name="ck_applications_name"),
        CheckConstraint("protection_mode IN ('protect', 'observe')", name="ck_applications_protection_mode"),
        CheckConstraint("draft_revision >= 0", name="ck_applications_draft_revision"),
    )
    id: Mapped[int] = mapped_column(Integer, primary_key=True)
    name: Mapped[str] = mapped_column(String(30), unique=True)
    display_name: Mapped[str] = mapped_column(String(200))
    description: Mapped[str] = mapped_column(Text, server_default="")
    environment: Mapped[str] = mapped_column(String(32), server_default="production")
    owner: Mapped[str | None] = mapped_column(String(200))
    protection_mode: Mapped[str] = mapped_column(String(16), server_default="protect")
    draft_revision: Mapped[int] = mapped_column(Integer, server_default=text("0"))
    active_version_id: Mapped[int | None] = mapped_column(
        ForeignKey("config_versions.id", ondelete="SET NULL", use_alter=True, name="fk_applications_active_version"))
    created_by_id: Mapped[int | None] = mapped_column(ForeignKey("administrators.id", ondelete="SET NULL"))
    created_at: Mapped[datetime] = _ts()
    updated_at: Mapped[datetime] = _ts()


class ApplicationHostname(Base):
    __tablename__ = "application_hostnames"
    __table_args__ = (
        CheckConstraint("hostname = lower(hostname)", name="ck_hostnames_lowercase"),
        CheckConstraint(r"hostname ~ '^(\*\.)?[a-z0-9]([a-z0-9-]*[a-z0-9])?(\.[a-z0-9]([a-z0-9-]*[a-z0-9])?)*$'",
                        name="ck_hostnames_format"),
    )
    id: Mapped[int] = mapped_column(Integer, primary_key=True)
    application_id: Mapped[int] = mapped_column(ForeignKey("applications.id", ondelete="CASCADE"), index=True)
    # Globally unique: a hostname maps to exactly one application.
    hostname: Mapped[str] = mapped_column(String(253), unique=True)


class _AppChild:
    """Columns shared by every draft entity of an application."""

    id: Mapped[int] = mapped_column(Integer, primary_key=True)
    name: Mapped[str] = mapped_column(String(32))
    settings: Mapped[dict] = mapped_column(JSONB, server_default=text("'{}'::jsonb"))
    created_at: Mapped[datetime] = _ts()
    updated_at: Mapped[datetime] = _ts()


def _child_args(table: str, *extra):
    return (
        UniqueConstraint("application_id", "name", name=f"uq_{table}_app_name"),
        CheckConstraint(f"name ~ '{ENTITY_NAME_RE}'", name=f"ck_{table}_name"),
        *extra,
    )


class Upstream(_AppChild, Base):
    __tablename__ = "upstreams"
    __table_args__ = _child_args(
        "upstreams",
        CheckConstraint("url ~ '^https?://'", name="ck_upstreams_url_scheme"),
        CheckConstraint("max_concurrency IS NULL OR max_concurrency BETWEEN 1 AND 100000", name="ck_upstreams_max_concurrency"),
        CheckConstraint("request_timeout_ms IS NULL OR request_timeout_ms BETWEEN 1 AND 86400000",
                        name="ck_upstreams_request_timeout"),
        CheckConstraint("response_header_timeout_ms IS NULL OR response_header_timeout_ms BETWEEN 1 AND 86400000",
                        name="ck_upstreams_response_header_timeout"),
        CheckConstraint("dial_timeout_ms IS NULL OR dial_timeout_ms BETWEEN 1 AND 86400000", name="ck_upstreams_dial_timeout"),
        Index("uq_upstreams_one_default", "application_id", unique=True, postgresql_where=text("is_default")),
    )
    application_id: Mapped[int] = mapped_column(ForeignKey("applications.id", ondelete="CASCADE"), index=True)
    url: Mapped[str] = mapped_column(String(2048))
    is_default: Mapped[bool] = mapped_column(Boolean, server_default=text("false"))
    preserve_host: Mapped[bool] = mapped_column(Boolean, server_default=text("false"))
    request_timeout_ms: Mapped[int | None] = mapped_column(Integer)
    response_header_timeout_ms: Mapped[int | None] = mapped_column(Integer)
    dial_timeout_ms: Mapped[int | None] = mapped_column(Integer)
    max_concurrency: Mapped[int | None] = mapped_column(Integer)


class ProtectionPolicy(_AppChild, Base):
    __tablename__ = "protection_policies"
    __table_args__ = _child_args(
        "protection_policies",
        CheckConstraint("admission IS NULL OR admission IN ('reject', 'queue')", name="ck_policies_admission"),
        CheckConstraint("priority IS NULL OR priority IN ('critical', 'high', 'normal', 'low')", name="ck_policies_priority"),
        CheckConstraint("weight IS NULL OR weight BETWEEN 1 AND 1000", name="ck_policies_weight"),
        CheckConstraint("deadline_ms IS NULL OR deadline_ms BETWEEN 1 AND 86400000", name="ck_policies_deadline"),
    )
    application_id: Mapped[int] = mapped_column(ForeignKey("applications.id", ondelete="CASCADE"), index=True)
    admission: Mapped[str | None] = mapped_column(String(16))
    priority: Mapped[str | None] = mapped_column(String(16))
    weight: Mapped[int | None] = mapped_column(Integer)
    deadline_ms: Mapped[int | None] = mapped_column(Integer)


class Budget(_AppChild, Base):
    __tablename__ = "budgets"
    __table_args__ = _child_args(
        "budgets", CheckConstraint("max_concurrency IS NULL OR max_concurrency BETWEEN 1 AND 100000", name="ck_budgets_max"))
    application_id: Mapped[int] = mapped_column(ForeignKey("applications.id", ondelete="CASCADE"), index=True)
    max_concurrency: Mapped[int | None] = mapped_column(Integer)


class Workload(_AppChild, Base):
    __tablename__ = "workloads"
    __table_args__ = _child_args(
        "workloads",
        CheckConstraint("max_concurrency IS NULL OR max_concurrency BETWEEN 1 AND 100000", name="ck_workloads_max"),
        Index("uq_workloads_one_default", "application_id", unique=True, postgresql_where=text("is_default")),
    )
    application_id: Mapped[int] = mapped_column(ForeignKey("applications.id", ondelete="CASCADE"), index=True)
    policy_id: Mapped[int | None] = mapped_column(ForeignKey("protection_policies.id"), index=True)
    is_default: Mapped[bool] = mapped_column(Boolean, server_default=text("false"))
    max_concurrency: Mapped[int | None] = mapped_column(Integer)


class WorkloadBudget(Base):
    __tablename__ = "workload_budgets"
    __table_args__ = (CheckConstraint("cost BETWEEN 1 AND 1000", name="ck_workload_budgets_cost"),)
    workload_id: Mapped[int] = mapped_column(ForeignKey("workloads.id", ondelete="CASCADE"), primary_key=True)
    budget_id: Mapped[int] = mapped_column(ForeignKey("budgets.id"), primary_key=True, index=True)
    cost: Mapped[int] = mapped_column(Integer, server_default=text("1"))


class Route(_AppChild, Base):
    __tablename__ = "routes"
    __table_args__ = _child_args(
        "routes",
        CheckConstraint("(path_prefix IS NULL) <> (path_template IS NULL)", name="ck_routes_one_path"),
        CheckConstraint("coalesce(path_prefix, path_template) LIKE '/%'", name="ck_routes_path_slash"),
        CheckConstraint("header_source IS NULL OR header_source IN ('trusted_proxy', 'any')", name="ck_routes_header_source"),
        CheckConstraint("max_concurrency IS NULL OR max_concurrency BETWEEN 1 AND 100000", name="ck_routes_max"),
        CheckConstraint("max_request_body_bytes IS NULL OR max_request_body_bytes BETWEEN 0 AND 1073741824", name="ck_routes_body"),
        Index("ix_routes_app_position", "application_id", "position"),
    )
    application_id: Mapped[int] = mapped_column(ForeignKey("applications.id", ondelete="CASCADE"))
    position: Mapped[int] = mapped_column(Integer)
    path_prefix: Mapped[str | None] = mapped_column(String(1024))
    path_template: Mapped[str | None] = mapped_column(String(1024))
    methods: Mapped[list[str] | None] = mapped_column(ARRAY(String(8)))
    header_source: Mapped[str | None] = mapped_column(String(16))
    upstream_id: Mapped[int | None] = mapped_column(ForeignKey("upstreams.id"), index=True)
    workload_id: Mapped[int | None] = mapped_column(ForeignKey("workloads.id"), index=True)
    max_concurrency: Mapped[int | None] = mapped_column(Integer)
    max_request_body_bytes: Mapped[int | None] = mapped_column(BigInteger)


class ConfigVersion(Base):
    __tablename__ = "config_versions"
    __table_args__ = (
        UniqueConstraint("application_id", "version", name="uq_config_versions_app_version"),
        CheckConstraint("version >= 1", name="ck_config_versions_version"),
        CheckConstraint("content_hash ~ '^[0-9a-f]{64}$'", name="ck_config_versions_hash"),
        Index("ix_config_versions_app_created", "application_id", "created_at"),
    )
    id: Mapped[int] = mapped_column(Integer, primary_key=True)
    application_id: Mapped[int] = mapped_column(ForeignKey("applications.id", ondelete="CASCADE"))
    version: Mapped[int] = mapped_column(Integer)
    schema_version: Mapped[str] = mapped_column(String(16))
    content: Mapped[dict] = mapped_column(JSONB)  # the published application document (draft source)
    compiled: Mapped[dict] = mapped_column(JSONB)  # the application's fragment of gateway snapshots
    content_hash: Mapped[str] = mapped_column(String(64))
    comment: Mapped[str] = mapped_column(Text, server_default="")
    rolled_back_from: Mapped[int | None] = mapped_column(Integer)
    created_by_id: Mapped[int | None] = mapped_column(ForeignKey("administrators.id", ondelete="SET NULL"))
    created_at: Mapped[datetime] = _ts()


class Gateway(Base):
    __tablename__ = "gateways"
    __table_args__ = (CheckConstraint(f"name ~ '{GATEWAY_NAME_RE}'", name="ck_gateways_name"),)
    id: Mapped[int] = mapped_column(Integer, primary_key=True)
    name: Mapped[str] = mapped_column(String(63), unique=True)
    description: Mapped[str] = mapped_column(Text, server_default="")
    token_hash: Mapped[str] = mapped_column(String(64), unique=True)  # SHA-256 of the credential
    token_hint: Mapped[str] = mapped_column(String(12))  # first characters, for identification only
    is_enabled: Mapped[bool] = mapped_column(Boolean, server_default=text("true"))
    created_by_id: Mapped[int | None] = mapped_column(ForeignKey("administrators.id", ondelete="SET NULL"))
    created_at: Mapped[datetime] = _ts()
    token_rotated_at: Mapped[datetime | None] = mapped_column(DateTime(timezone=True))


class GatewayApplication(Base):
    __tablename__ = "gateway_applications"
    gateway_id: Mapped[int] = mapped_column(ForeignKey("gateways.id", ondelete="CASCADE"), primary_key=True)
    application_id: Mapped[int] = mapped_column(ForeignKey("applications.id", ondelete="RESTRICT"), primary_key=True, index=True)


class GatewayInstance(Base):
    __tablename__ = "gateway_instances"
    __table_args__ = (
        UniqueConstraint("gateway_id", "instance_id", name="uq_gateway_instances_instance"),
        CheckConstraint("status IN ('registered', 'ok', 'degraded', 'not_configured')", name="ck_gateway_instances_status"),
        CheckConstraint("last_ack_result IS NULL OR last_ack_result IN ('applied', 'rejected')", name="ck_gateway_instances_ack"),
    )
    id: Mapped[int] = mapped_column(Integer, primary_key=True)
    gateway_id: Mapped[int] = mapped_column(ForeignKey("gateways.id", ondelete="CASCADE"))
    instance_id: Mapped[str] = mapped_column(String(128))
    hostname: Mapped[str] = mapped_column(String(253), server_default="")
    gateway_version: Mapped[str] = mapped_column(String(64), server_default="")
    schema_versions: Mapped[list[str]] = mapped_column(ARRAY(String(8)), server_default="{}")
    status: Mapped[str] = mapped_column(String(16), server_default="registered")
    active_revision: Mapped[str] = mapped_column(String(80), server_default="")
    config_source: Mapped[str] = mapped_column(String(16), server_default="")
    last_error: Mapped[str] = mapped_column(Text, server_default="")
    last_ack_revision: Mapped[str | None] = mapped_column(String(80))
    last_ack_result: Mapped[str | None] = mapped_column(String(16))
    last_ack_error: Mapped[str | None] = mapped_column(Text)
    last_ack_at: Mapped[datetime | None] = mapped_column(DateTime(timezone=True))
    last_ip: Mapped[str | None] = mapped_column(INET)
    registered_at: Mapped[datetime] = _ts()
    last_seen_at: Mapped[datetime] = _ts()


Index("ix_gateway_instances_last_seen", GatewayInstance.last_seen_at)


class GatewaySyncEvent(Base):
    __tablename__ = "gateway_sync_events"
    __table_args__ = (
        CheckConstraint("result IN ('applied', 'rejected')", name="ck_gateway_sync_events_result"),
        Index("ix_gateway_sync_events_instance", "instance_pk", "occurred_at"),
    )
    id: Mapped[int] = mapped_column(BigInteger, primary_key=True)
    instance_pk: Mapped[int] = mapped_column(ForeignKey("gateway_instances.id", ondelete="CASCADE"))
    revision: Mapped[str] = mapped_column(String(80))
    result: Mapped[str] = mapped_column(String(16))
    error: Mapped[str] = mapped_column(Text, server_default="")
    occurred_at: Mapped[datetime] = _ts()


class AuditEvent(Base):
    __tablename__ = "audit_events"
    __table_args__ = (
        CheckConstraint("actor_type IN ('administrator', 'gateway', 'system', 'anonymous')", name="ck_audit_actor_type"),
        CheckConstraint("outcome IN ('success', 'denied', 'failure')", name="ck_audit_outcome"),
        Index("ix_audit_events_target", "target_type", "target_id"),
        Index("ix_audit_events_actor", "actor_type", "actor_name"),
        Index("ix_audit_events_action", "action"),
    )
    id: Mapped[int] = mapped_column(BigInteger, primary_key=True)
    occurred_at: Mapped[datetime] = mapped_column(DateTime(timezone=True), server_default=func.now(), index=True)
    actor_type: Mapped[str] = mapped_column(String(16))
    actor_id: Mapped[int | None] = mapped_column(Integer)
    actor_name: Mapped[str] = mapped_column(String(128), server_default="")
    action: Mapped[str] = mapped_column(String(64))
    target_type: Mapped[str] = mapped_column(String(32), server_default="")
    target_id: Mapped[str] = mapped_column(String(128), server_default="")
    outcome: Mapped[str] = mapped_column(String(16))
    source_ip: Mapped[str | None] = mapped_column(INET)
    request_id: Mapped[str] = mapped_column(String(128), server_default="")
    details: Mapped[dict] = mapped_column(JSONB, server_default=text("'{}'::jsonb"))
