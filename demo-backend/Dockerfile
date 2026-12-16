# syntax=docker/dockerfile:1
# FlowShield demo backend: simulated upstream with configurable capacity.
# Stages: deps (hash-locked venv) → test (pytest, ruff) → runtime (non-root).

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
COPY pyproject.toml ./
COPY src ./src
COPY tests ./tests
ENV PATH=/opt/venv/bin:$PATH PYTHONPATH=/app/src PYTHONDONTWRITEBYTECODE=1
CMD ["sh", "-c", "ruff check src tests && pytest -q"]

FROM ${PYTHON_IMAGE} AS runtime
ARG UID=10001
RUN groupadd --system --gid ${UID} app \
 && useradd --system --uid ${UID} --gid app --no-create-home --shell /usr/sbin/nologin app
COPY --from=deps /opt/venv /opt/venv
COPY src /app/src
ENV PATH=/opt/venv/bin:$PATH \
    PYTHONPATH=/app/src \
    PYTHONDONTWRITEBYTECODE=1 \
    PYTHONUNBUFFERED=1
WORKDIR /app
USER app:app
EXPOSE 8000
HEALTHCHECK --interval=5s --timeout=3s --start-period=10s --retries=3 \
  CMD ["python", "-m", "demo_backend.cli", "health"]
# Single process on purpose: the capacity model and fault state live in this
# process (ADR-0012). Graceful shutdown on SIGTERM drains for up to 10 s.
CMD ["uvicorn", "demo_backend.main:app", "--host", "0.0.0.0", "--port", "8000", \
     "--workers", "1", "--loop", "uvloop", "--http", "httptools", \
     "--timeout-keep-alive", "5", "--timeout-graceful-shutdown", "10", \
     "--backlog", "4096", "--no-server-header", "--no-access-log"]
