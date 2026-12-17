"""Alembic environment: runs migrations online against the configured database."""

from alembic import context
from sqlalchemy import create_engine, pool

from flowshield_cp.models import Base
from flowshield_cp.settings import database_url

target_metadata = Base.metadata


def run_migrations_online() -> None:
    url = context.config.attributes.get("database_url") or database_url()
    engine = create_engine(url, poolclass=pool.NullPool, connect_args={"connect_timeout": 10})
    with engine.connect() as connection:
        context.configure(connection=connection, target_metadata=target_metadata, compare_type=True,
                          transaction_per_migration=True)
        with context.begin_transaction():
            # One migrator at a time (several control-plane replicas may start together).
            connection.exec_driver_sql("SELECT pg_advisory_xact_lock(7262021)")
            context.run_migrations()


if context.is_offline_mode():
    raise SystemExit("offline migrations are not supported; run against a database")
run_migrations_online()
