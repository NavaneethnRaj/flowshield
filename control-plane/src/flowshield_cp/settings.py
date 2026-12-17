"""Control-plane settings from the environment (CP_*). Secrets come from files."""

import ipaddress
import os
from dataclasses import dataclass, field
from functools import lru_cache
from urllib.parse import quote


def _read_secret(name: str) -> str | None:
    """CP_<NAME> or the content of the file named by CP_<NAME>_FILE (preferred)."""
    path = os.environ.get(f"CP_{name}_FILE")
    if path:
        with open(path, encoding="utf-8") as f:
            return f.read().strip()
    return os.environ.get(f"CP_{name}") or None


def _list(name: str, default: str = "") -> list[str]:
    return [x.strip() for x in os.environ.get(name, default).split(",") if x.strip()]


DEFAULT_ALLOWED_CIDRS = "127.0.0.0/8,10.0.0.0/8,172.16.0.0/12,192.168.0.0/16,::1/128,fc00::/7"


@dataclass(frozen=True)
class Settings:
    env: str = "production"
    database_url: str = ""
    session_ttl_minutes: int = 480
    max_sessions_per_admin: int = 10
    login_max_failures: int = 5
    lockout_minutes: int = 15
    password_min_length: int = 12
    allowed_client_cidrs: list[ipaddress.IPv4Network | ipaddress.IPv6Network] = field(default_factory=list)
    trusted_proxies: list[ipaddress.IPv4Network | ipaddress.IPv6Network] = field(default_factory=list)
    allowed_upstream_hosts: list[str] = field(default_factory=list)
    api_rate_per_sec: float = 20.0
    api_burst: int = 60
    login_rate_per_min: float = 10.0
    gateway_rate_per_sec: float = 5.0
    gateway_burst: int = 30
    gateway_offline_after_seconds: int = 60
    bootstrap_admin_username: str | None = None
    bootstrap_admin_password: str | None = None
    bootstrap_gateway_name: str | None = None
    bootstrap_gateway_token: str | None = None
    docs_enabled: bool = True


def _networks(entries: list[str]):
    return [ipaddress.ip_network(e, strict=False) for e in entries]


def database_url() -> str:
    url = os.environ.get("CP_DATABASE_URL")
    if url:
        return url
    password = _read_secret("DB_PASSWORD") or ""
    return "postgresql+psycopg://{user}:{pw}@{host}:{port}/{db}".format(
        user=quote(os.environ.get("CP_DB_USER", "flowshield_cp"), safe=""), pw=quote(password, safe=""),
        host=os.environ.get("CP_DB_HOST", "control-plane-db"), port=os.environ.get("CP_DB_PORT", "5432"),
        db=os.environ.get("CP_DB_NAME", "flowshield_cp"))


@lru_cache
def get_settings() -> Settings:
    e = os.environ.get
    return Settings(
        env=e("CP_ENV", "production"),
        database_url=database_url(),
        session_ttl_minutes=int(e("CP_SESSION_TTL_MINUTES", "480")),
        max_sessions_per_admin=int(e("CP_MAX_SESSIONS_PER_ADMIN", "10")),
        login_max_failures=int(e("CP_LOGIN_MAX_FAILURES", "5")),
        lockout_minutes=int(e("CP_LOCKOUT_MINUTES", "15")),
        password_min_length=int(e("CP_PASSWORD_MIN_LENGTH", "12")),
        allowed_client_cidrs=_networks(_list("CP_ALLOWED_CLIENT_CIDRS", DEFAULT_ALLOWED_CIDRS)),
        trusted_proxies=_networks(_list("CP_TRUSTED_PROXIES")),
        allowed_upstream_hosts=_list("CP_ALLOWED_UPSTREAM_HOSTS"),
        api_rate_per_sec=float(e("CP_API_RATE_PER_SEC", "20")),
        api_burst=int(e("CP_API_BURST", "60")),
        login_rate_per_min=float(e("CP_LOGIN_RATE_PER_MIN", "10")),
        gateway_rate_per_sec=float(e("CP_GATEWAY_RATE_PER_SEC", "5")),
        gateway_burst=int(e("CP_GATEWAY_BURST", "30")),
        gateway_offline_after_seconds=int(e("CP_GATEWAY_OFFLINE_AFTER_SECONDS", "60")),
        bootstrap_admin_username=e("CP_BOOTSTRAP_ADMIN_USERNAME") or None,
        bootstrap_admin_password=_read_secret("BOOTSTRAP_ADMIN_PASSWORD"),
        bootstrap_gateway_name=e("CP_BOOTSTRAP_GATEWAY_NAME") or None,
        bootstrap_gateway_token=_read_secret("BOOTSTRAP_GATEWAY_TOKEN"),
        docs_enabled=e("CP_DOCS_ENABLED", "true").lower() == "true",
    )
