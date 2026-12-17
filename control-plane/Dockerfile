# syntax=docker/dockerfile:1
# FlowShield control plane. Stages: deps (hash-locked venv) → test (ruff, pytest) → runtime (non-root).
ARG PYTHON_IMAGE=python:3.14.11-slim-trixie

FROM ${PYTHON_IMAGE} AS deps
ENV PIP_DISABLE_PIP_VERSION_CHECK=1 PIP_NO_CACHE_DIR=1
RUN python -m venv /opt/venv
COPY requirements.txt /tmp/requirements.txt
RUN /opt/venv/bin/pip install --require-hashes --no-deps -r /tmp/requirements.txt

FROM deps AS test
COPY requirements-dev.txt /tmp/requirements-dev.txt
RUN /opt/venv/bin/pip install --require-hashes --no-deps -r /tmp/requirements-dev.txt
WORKDIR /app
COPY pyproject.toml alembic.ini ./
COPY src ./src
COPY migrations ./migrations
COPY tests ./tests
# Shared snapshot schema + fixtures (cross-validation with the gateway):
#   docker build --build-context schema=../configs/schema --target test
COPY --from=schema v1 /schema/v1
ENV PATH=/opt/venv/bin:$PATH PYTHONPATH=/app/src PYTHONDONTWRITEBYTECODE=1 CP_SCHEMA_DIR=/schema/v1
# The suite needs PostgreSQL: CP_TEST_DATABASE_URL (see `make test-control-plane`).
CMD ["sh", "-c", "ruff check src tests migrations && pytest -q"]

FROM ${PYTHON_IMAGE} AS runtime
ARG UID=10002
RUN groupadd --system --gid ${UID} app \
 && useradd --system --uid ${UID} --gid app --no-create-home --shell /usr/sbin/nologin app
COPY --from=deps /opt/venv /opt/venv
COPY alembic.ini /app/alembic.ini
COPY migrations /app/migrations
COPY src /app/src
ENV PATH=/opt/venv/bin:$PATH \
    PYTHONPATH=/app/src \
    PYTHONDONTWRITEBYTECODE=1 \
    PYTHONUNBUFFERED=1
WORKDIR /app
USER app:app
EXPOSE 8090
HEALTHCHECK --interval=10s --timeout=3s --start-period=10s --retries=3 \
  CMD ["python", "-m", "flowshield_cp.cli", "health"]
# Migrations are NOT run here: the one-shot `control-plane-migrate` service runs
# `alembic upgrade head` explicitly before this container starts.
CMD ["uvicorn", "flowshield_cp.main:app_factory", "--factory", "--host", "0.0.0.0", "--port", "8090", \
     "--workers", "2", "--no-proxy-headers", "--timeout-graceful-shutdown", "10", \
     "--no-server-header", "--no-access-log"]
