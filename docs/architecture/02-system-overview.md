# 02 — System Overview, Boundaries and Container Architecture

Status: **Baseline (Phase 0)** · Last reviewed: 2026-12-16

## 1. System context

FlowShield sits between clients (or an existing load balancer / TLS terminator)
and one or more upstream HTTP applications. Everything to the right of the
gateway belongs to the customer and is treated as a black box.

```mermaid
flowchart LR
    C[Clients<br/>browsers, mobile apps, API consumers]
    LB[Optional edge LB / TLS terminator<br/>customer-owned]
    subgraph FS[FlowShield]
        GW[Gateway<br/>data plane]
        CP[Control plane]
        UI[Dashboard]
        OBS[Prometheus + Grafana]
    end
    UP[(Upstream application<br/>customer-owned, unmodified)]
    OP[Operators / SREs]

    C --> LB --> GW
    C -. direct, if no LB .-> GW
    GW -->|proxied requests| UP
    GW -. pull config .-> CP
    OBS -. scrape metrics .-> GW
    OP --> UI --> CP
    OP --> OBS
```

## 2. System boundaries

| Boundary | Inside FlowShield | Outside FlowShield |
|---|---|---|
| Traffic | Admission, queueing, rate limiting, circuit breaking, proxying, header hygiene | Business logic, authentication of end users, transaction semantics |
| Capacity | Estimating capacity from observed latency/outcome signals | Knowing actual CPU/DB/thread-pool sizes of the upstream |
| Data | Request metadata (method, route, sizes, status, timings) | Request/response bodies (passed through, never stored or logged) |
| Identity | Admin users of the control plane; gateway-to-control-plane credentials | End-user identity (opaque headers passed through) |
| Load generation | Against FlowShield's own demo backend | Against customer applications (never without explicit authorisation) |

FlowShield **does not** inspect, cache or change request or response bodies,
other than enforcing size limits.

## 3. Logical components and responsibilities

```mermaid
flowchart TB
    subgraph DP[Data plane — Go gateway]
        L[Listener & limits] --> H[Header sanitizer]
        H --> CL[Request classifier]
        CL --> CB[Circuit breaker]
        CB --> RL[Rate limiter]
        RL --> AC[Admission controller]
        AC --> QM[Queue manager]
        AC --> CC[Concurrency controller]
        CC --- CE[Capacity estimator]
        AC --> RP[Reverse proxy]
        RP --> TC[Telemetry collector]
        CFG[Configuration provider<br/>immutable snapshots] -.-> CL & CB & RL & AC & RP
    end
    subgraph CPL[Control plane — FastAPI]
        API[Admin API] --> SVC[Config & policy service]
        SVC --> DB[(PostgreSQL)]
        SVC --> AUD[Audit log]
        DIST[Config distribution endpoint] --> SVC
    end
    subgraph PL[Presentation]
        DASH[React dashboard]
    end
    subgraph OL[Observability]
        PROM[Prometheus] --> GRAF[Grafana]
    end
    CFG -. authenticated pull .-> DIST
    DASH --> API
    PROM -. scrape admin listener .-> TC
```

| Component | Layer | Responsibility | Must not |
|---|---|---|---|
| Listener & limits | Data | Accept connections, enforce connection/header/body/timeout limits | Buffer unbounded request bodies |
| Header sanitizer | Data | Strip hop-by-hop and untrusted forwarding headers, set trusted `X-Forwarded-*` | Trust client-supplied forwarding headers by default |
| Request classifier | Data | Map request → endpoint class (route, idempotency, priority, cost weight) | Perform I/O |
| Circuit breaker | Data | Fail fast when upstream is persistently failing; probe recovery | Open on client-caused errors (4xx) |
| Rate limiter | Data | Per-key token buckets with bounded key set | Grow keys without bound |
| Admission controller | Data | Combine limit, queue and budget decisions into admit/queue/reject with reason | Block without a deadline |
| Concurrency controller | Data | Hold current limit per scope; adjust via fixed/AIMD/gradient algorithm | Change limits without recording why |
| Capacity estimator | Data | Derive concurrency/throughput estimates from samples | Claim knowledge of backend internals |
| Queue manager | Data | Bounded per-class wait queues with max wait and cancellation | Hold requests past their deadline |
| Reverse proxy | Data | Forward to the configured upstream only; stream bodies; map errors | Allow the client to choose the destination |
| Telemetry collector | Data | Non-blocking metrics, decision events, structured logs | Block the request path |
| Configuration provider | Data | Load, validate, swap immutable config snapshots; last-known-good | Apply partially valid config |
| Admin API / config service | Control | Applications, policies, versions, rollback, distribution | Sit in the request path |
| Audit log | Control | Append-only record of admin actions | Record secrets |
| Dashboard | Presentation | Visualise metrics and limits; manage apps/policies | Talk to gateways directly |
| Prometheus/Grafana | Observability | Storage and visualisation of metrics | Be required for gateway operation |
| Demo backend / k6 | Simulation | Known-capacity upstream, workload generation, fault injection | Run against customer systems |

## 4. Container architecture

Containers (each created only in its owning phase). Phase 1 implementation details are in
[09 — Simulation environment](09-simulation-environment.md).


| Container | Image basis (planned) | Phase | Compose profile | Published ports (dev) |
|---|---|---|---|---|
| `gateway` | Go `golang:1.27.5-trixie` multi-stage → `distroless/static-debian13:nonroot` (13 MB) | 2 ✅ | default | `127.0.0.1:8080` (proxy; bind configurable); admin `8081` never published |
| `demo-backend` | Python/FastAPI multi-stage → `python:3.14.11-slim-trixie`, non-root (ADR-0012) | 1 ✅ | default | none |
| `control-plane` | Python slim multi-stage, non-root | 5 | default | none (via dashboard) |
| `postgres` | `postgres:17.12-alpine3.25` | 1 ✅ (`db` profile, demo workloads); control-plane use in 5 | `db` (Phase 1) | none |
| `dashboard` | Node build → static files served by unprivileged nginx | 6 | default | `127.0.0.1:3000` |
| `prometheus` | `prom/prometheus:v3.17.0` | 1 ✅ | default (ADR-0012) | `127.0.0.1:9090` |
| `grafana` | `grafana/grafana:12.4.17` | 1 ✅ | default (ADR-0012) | `127.0.0.1:3001` |
| `k6` | `grafana/k6:1.8.3` | 1 ✅ | `loadtest` | none |
| `redis` | Official pinned | 8 | `distributed` | none |

Gateway listeners:

| Listener | Default bind | Purpose | Exposure |
|---|---|---|---|
| Proxy | `:8080` | Customer traffic | Published |
| Admin | `:8081` | `/metrics`, `/livez`, `/readyz`, `/status` | Internal network only; never published by default |

### 4.1 Deployment diagram (development compose, full profile)

```mermaid
flowchart LR
    subgraph HOST[Docker host]
        direction LR
        subgraph EDGE[network: edge]
            GW[gateway<br/>:8080 proxy<br/>:8081 admin]
        end
        subgraph APP[network: app-internal — internal: true]
            BE[demo-backend<br/>:8000]
        end
        subgraph MGMT[network: mgmt — internal: true]
            CPS[control-plane<br/>:8000]
            PG[(postgres<br/>volume: pgdata)]
            DSH[dashboard<br/>:8080]
        end
        subgraph OBSN[network: observability — internal: true]
            PR[prometheus<br/>volume: promdata]
            GF[grafana<br/>volume: grafanadata]
        end
        K6[k6 — profile loadtest]
    end
    U((Client / k6)) -->|host :8080| GW
    K6 --> GW
    GW --> BE
    GW -->|config pull| CPS
    CPS --> PG
    DSH --> CPS
    PR -->|scrape :8081| GW
    GF --> PR
    ADM((Operator)) -->|127.0.0.1:3000| DSH
    ADM -->|127.0.0.1:3001| GF
```

The gateway is attached to `edge`, `app-internal`, `mgmt` (client side only) and
`observability`. Only `edge` allows host port publishing; the others are
declared `internal: true`.

Phase 2 added `edge` (gateway proxy port). Phase 1 implemented `app-internal`, `observability`, `data` (backend ↔ PostgreSQL)
and `dev-access` (a non-internal network used only to publish the Prometheus and Grafana
ports on `127.0.0.1`). `mgmt` will arrive with the control plane.

### 4.2 Standalone deployment

```mermaid
flowchart LR
    U((Clients)) -->|:8080| GW[flowshield gateway<br/>FLOWSHIELD_UPSTREAM_URL]
    GW --> APP[Existing application container]
    subgraph N[customer network: application-network]
        GW
        APP
    end
```

No database, control plane or dashboard. Configuration comes from environment
variables or a mounted file; metrics remain on the internal admin listener.

## 5. Security boundaries (trust zones)

```mermaid
flowchart LR
    subgraph Z0[Zone 0 — Untrusted]
        CL[Clients / Internet]
    end
    subgraph Z1[Zone 1 — Gateway edge]
        PX[Proxy listener]
    end
    subgraph Z2[Zone 2 — Customer upstream]
        UP[Upstream app]
    end
    subgraph Z3[Zone 3 — Management, restricted]
        AD[Admin listener]
        CP[Control plane]
        DB[(PostgreSQL)]
        DS[Dashboard]
    end
    subgraph Z4[Zone 4 — Observability, restricted]
        PM[Prometheus/Grafana]
    end
    CL -->|TB1: all input hostile| PX
    PX -->|TB2: only to allowlisted upstream| UP
    PX -.->|TB3: authenticated pull, TLS in prod| CP
    PM -->|TB4: internal network only| AD
    DS -->|TB5: admin auth + RBAC| CP
    CP --> DB
```

The threats at each boundary (TB1–TB5) are analysed in
[`../security/threat-model.md`](../security/threat-model.md).

## 6. Related documents

- [03 — Data plane and request lifecycle](03-data-plane.md)
- [04 — Control plane and configuration lifecycle](04-control-plane.md)
- [05 — Telemetry lifecycle](05-telemetry.md)
- [06 — Failure scenarios](06-failure-scenarios.md)
- [07 — Core interface contracts](07-core-interfaces.md)
