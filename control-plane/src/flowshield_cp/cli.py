"""Command line: health check, bootstrap, schema/OpenAPI export.

  python -m flowshield_cp.cli health            exit 0 when /healthz answers (container health check)
  python -m flowshield_cp.cli bootstrap         create the initial administrator / development gateway (idempotent)
  python -m flowshield_cp.cli export-schema F   write the snapshot JSON Schema
  python -m flowshield_cp.cli export-openapi F  write the OpenAPI document
"""

import json
import sys
import urllib.request

from sqlalchemy import select


def health() -> int:
    try:
        with urllib.request.urlopen("http://127.0.0.1:8090/healthz", timeout=3) as r:  # noqa: S310 - fixed local URL
            return 0 if r.status == 200 else 1
    except Exception:  # noqa: BLE001
        return 1


def bootstrap() -> int:
    """Create the first administrator and (optionally) a gateway credential from secrets. Never overwrites."""
    from . import audit
    from . import models as m
    from .db import _factory
    from .security import GATEWAY_PREFIX, hash_password, password_problems, token_hash
    from .settings import get_settings

    s = get_settings()
    with _factory()() as db:
        if s.bootstrap_admin_username and s.bootstrap_admin_password:
            exists = db.scalars(select(m.Administrator).where(m.Administrator.username == s.bootstrap_admin_username)).first()
            if exists is None:
                problems = password_problems(s.bootstrap_admin_password, s.bootstrap_admin_username, s.password_min_length)
                if problems:
                    print(f"bootstrap administrator password rejected: {problems}", file=sys.stderr)
                    return 2
                role = db.scalars(select(m.Role).where(m.Role.name == "admin")).one()
                a = m.Administrator(username=s.bootstrap_admin_username, password_hash=hash_password(s.bootstrap_admin_password),
                                    role_id=role.id)
                db.add(a)
                db.flush()
                audit.record(db, action="administrator.bootstrap", actor_type="system", actor_name="bootstrap",
                             target_type="administrator", target_id=a.id, details={"username": a.username})
                print(f"created administrator {a.username!r}")
        if s.bootstrap_gateway_name and s.bootstrap_gateway_token:
            if not s.bootstrap_gateway_token.startswith(GATEWAY_PREFIX) or len(s.bootstrap_gateway_token) < 36:
                print("bootstrap gateway token must start with 'fsg_' and be at least 36 characters", file=sys.stderr)
                return 2
            gw = db.scalars(select(m.Gateway).where(m.Gateway.name == s.bootstrap_gateway_name)).first()
            if gw is None:
                gw = m.Gateway(name=s.bootstrap_gateway_name, description="bootstrapped development gateway",
                               token_hash=token_hash(s.bootstrap_gateway_token), token_hint=s.bootstrap_gateway_token[:8])
                db.add(gw)
                db.flush()
                audit.record(db, action="gateway.bootstrap", actor_type="system", actor_name="bootstrap", target_type="gateway",
                             target_id=gw.name)
                print(f"created gateway {gw.name!r}")
        db.commit()
    return 0


def export_schema(path: str) -> int:
    from .snapshot.schema import Snapshot

    schema = Snapshot.model_json_schema()
    schema["$schema"] = "https://json-schema.org/draft/2020-12/schema"
    schema["$id"] = "https://flowshield.dev/schema/v1/gateway-snapshot.schema.json"
    schema["description"] = ("FlowShield gateway configuration snapshot, schema version 1. Generated from the control plane's "
                             "Pydantic models (control-plane/src/flowshield_cp/snapshot/schema.py); do not edit by hand. "
                             "Cross-field rules are enforced by both validators and covered by ./fixtures.")
    with open(path, "w", encoding="utf-8") as f:
        json.dump(schema, f, indent=2, sort_keys=True)
        f.write("\n")
    return 0


def export_openapi(path: str) -> int:
    from .main import create_app
    from .settings import Settings

    doc = create_app(Settings(database_url="postgresql+psycopg://unused/unused")).openapi()
    with open(path, "w", encoding="utf-8") as f:
        json.dump(doc, f, indent=2, sort_keys=True)
        f.write("\n")
    return 0


def main(argv: list[str]) -> int:
    cmd = argv[1] if len(argv) > 1 else ""
    if cmd == "health":
        return health()
    if cmd == "bootstrap":
        return bootstrap()
    if cmd == "export-schema" and len(argv) == 3:
        return export_schema(argv[2])
    if cmd == "export-openapi" and len(argv) == 3:
        return export_openapi(argv[2])
    print(__doc__, file=sys.stderr)
    return 2


if __name__ == "__main__":
    sys.exit(main(sys.argv))
