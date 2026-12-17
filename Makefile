# FlowShield: root Makefile
#
# All targets run tools inside pinned containers, so no host language runtime is
# required. Component targets are added by the phase that creates the component.

SHELL := /usr/bin/env bash
.SHELLFLAGS := -eu -o pipefail -c
.DEFAULT_GOAL := help

BASH_IMAGE        ?= bash:5.2.37
MERMAID_CLI_IMAGE ?= minlag/mermaid-cli:11.4.2
PYTHON_IMAGE      ?= python:3.14.11-slim-trixie
export MERMAID_CLI_IMAGE

COMPOSE  := docker compose
SERVICE  ?=
SCENARIO ?= overload
RUNS     ?= 3
HOST_UID := $(shell id -u)
HOST_GID := $(shell id -g)
export HOST_UID HOST_GID

# ---- environment ---------------------------------------------------------------

.env:
	@scripts/init-env.sh

.PHONY: dev
dev: .env ## Build and start the development environment (waits until healthy)
	@scripts/init-env.sh >/dev/null
	$(COMPOSE) up --build -d --wait
	@echo "Gateway:    http://127.0.0.1:$$(grep -E '^GATEWAY_HOST_PORT=' .env | cut -d= -f2 || echo 8080)  → demo-backend"
	@echo "Grafana:    http://127.0.0.1:$$(grep -E '^GRAFANA_HOST_PORT=' .env | cut -d= -f2 || echo 3001)  (user: admin, password: GRAFANA_ADMIN_PASSWORD in .env)"
	@echo "Prometheus: http://127.0.0.1:$$(grep -E '^PROMETHEUS_HOST_PORT=' .env | cut -d= -f2 || echo 9090)"

.PHONY: dev-db
dev-db: .env ## Start the environment with PostgreSQL and the backend in postgres mode
	DEMO_DB_MODE=postgres $(COMPOSE) --profile db up --build -d --wait

.PHONY: stop
stop: ## Stop all containers (keeps containers, volumes and data)
	$(COMPOSE) --profile db --profile loadtest stop

.PHONY: down
down: ## Remove containers and networks (keeps named volumes)
	$(COMPOSE) --profile db --profile loadtest down --remove-orphans

.PHONY: clean
clean: ## Remove containers, networks AND named volumes (Prometheus/Grafana/PostgreSQL data)
	$(COMPOSE) --profile db --profile loadtest down --remove-orphans --volumes

.PHONY: logs
logs: ## Follow logs (all services, or SERVICE=demo-backend)
	$(COMPOSE) logs -f --tail=100 $(SERVICE)

.PHONY: ps
ps: ## Show service status
	$(COMPOSE) ps

# ---- tests -------------------------------------------------------------------

.PHONY: test
test: test-gateway test-unit test-config docs-check ## Gateway (race) + backend tests, lint, compose validation, docs check

.PHONY: test-gateway
test-gateway: ## Gateway: gofmt, go vet, go test -race (in the Go build image)
	docker build -q --target test -t flowshield-gateway:test gateway >/dev/null
	docker run --rm flowshield-gateway:test

.PHONY: bench-gateway
bench-gateway: ## Gateway in-process microbenchmarks (direct vs through gateway, classifier), 4 CPUs
	docker build -q --target test -t flowshield-gateway:test gateway >/dev/null
	docker run --rm --cpus 4 -e GOMAXPROCS=4 -e CGO_ENABLED=0 flowshield-gateway:test \
	  go test -run '^$$' -bench . -benchmem -count 5 -benchtime 3s ./internal/gateway/

.PHONY: test-unit
test-unit: ## Demo backend unit/API tests and ruff lint in the test image
	docker build -q --target test -t flowshield-demo-backend:test demo-backend >/dev/null
	docker run --rm flowshield-demo-backend:test

.PHONY: test-config
test-config: .env ## Validate compose configuration (all profiles)
	$(COMPOSE) --profile db --profile loadtest config -q && echo "compose config: OK"

.PHONY: test-integration
test-integration: ## Start the stack and run integration checks (gateway, backend, faults, metrics, k6, postgres)
	scripts/smoke-test.sh

.PHONY: test-standalone
test-standalone: ## Verify the documented standalone `docker run` gateway deployment
	scripts/standalone-test.sh

# ---- benchmarks --------------------------------------------------------------

.PHONY: benchmark
benchmark: .env ## Run all baseline k6 scenarios (~17 min) → docs/benchmarks/results/<ts>-baseline/
	scripts/benchmark.sh

.PHONY: benchmark-quick
benchmark-quick: .env ## All scenarios at 20 % duration (~4 min), label "quick"
	BENCH_DURATION_SCALE_OVERRIDE=0.2 LABEL=quick scripts/benchmark.sh

.PHONY: compare
compare: .env ## Phase 2 comparison: direct vs proxy vs fixed concurrency vs rate limit (~25 min)
	scripts/compare.sh

.PHONY: compare-adaptive
compare-adaptive: .env ## Phase 3: direct, rate limit, fixed 16/256, AIMD, gradient, observe × 4 scenarios (~75 min)
	CONFIGS="direct ratelimit fixed fixed256 aimd gradient observe" \
	SCENARIOS="overload degradation recovery capacity-shift" scripts/compare.sh

.PHONY: compare-traffic
compare-traffic: .env ## Phase 4: gradient vs gradient+queue vs workloads (priority) × priority, burst, overload (~35 min)
	CONFIGS="gradient queue workloads" SCENARIOS="priority burst overload" scripts/compare.sh

.PHONY: benchmark-repeat
benchmark-repeat: .env ## Repeat one scenario: make benchmark-repeat SCENARIO=overload RUNS=3
	SCENARIOS="$(SCENARIO)" RUNS=$(RUNS) LABEL=repeat-$(SCENARIO) scripts/benchmark.sh

# ---- demo backend fault injection (development only) -------------------------

BACKEND_CLI := $(COMPOSE) exec -T demo-backend python -m demo_backend.cli

.PHONY: backend-status
backend-status: ## Show demo backend capacity, resources and faults
	@$(BACKEND_CLI) status

.PHONY: fault
fault: ## Inject faults: make fault SPEC='{"error_rate":0.2,"duration_s":60}'
	@$(BACKEND_CLI) faults set '$(SPEC)'

.PHONY: fault-clear
fault-clear: ## Clear all injected faults
	@$(BACKEND_CLI) faults clear

.PHONY: backend-reset
backend-reset: ## Clear faults and reset booking inventory
	@$(BACKEND_CLI) reset

.PHONY: lock
lock: ## Re-generate hash-pinned demo backend requirements
	docker run --rm -u "$(HOST_UID):$(HOST_GID)" -e HOME=/tmp -v "$(CURDIR)/demo-backend:/w" -w /w $(PYTHON_IMAGE) sh -c '\
	  python -m venv /tmp/v && /tmp/v/bin/pip -q install pip-tools && \
	  /tmp/v/bin/pip-compile -q --generate-hashes --allow-unsafe --strip-extras -o requirements.txt requirements.in && \
	  /tmp/v/bin/pip-compile -q --generate-hashes --allow-unsafe --strip-extras -o requirements-dev.txt requirements-dev.in'

# ---- documentation -----------------------------------------------------------

.PHONY: help
help: ## Show available targets
	@grep -hE '^[a-zA-Z0-9_.-]+:.*## ' $(MAKEFILE_LIST) | \
	  awk 'BEGIN {FS = ":.*## "}; {printf "  \033[36m%-18s\033[0m %s\n", $$1, $$2}'

.PHONY: docs-check
docs-check: ## Validate required docs, relative links and code fences (in container)
	docker run --rm -v "$(CURDIR):/repo:ro" -w /repo $(BASH_IMAGE) bash scripts/check-docs.sh

.PHONY: docs-check-local
docs-check-local: ## Same as docs-check using host bash
	bash scripts/check-docs.sh

.PHONY: diagrams-check
diagrams-check: ## Render every Mermaid diagram with pinned mermaid-cli (fails on syntax errors)
	bash scripts/check-diagrams.sh

.PHONY: check
check: test diagrams-check ## Run all non-stack checks (tests, compose config, docs, diagrams)

.PHONY: status
status: ## Print current phase and next step from PROJECT_STATUS.md
	@sed -n '/^## Current phase/,/^## Completed phases/p' PROJECT_STATUS.md | sed '$$d'
