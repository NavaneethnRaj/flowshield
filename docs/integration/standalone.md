# Protecting an Existing Application with the FlowShield Gateway

FlowShield runs in front of any HTTP application. Your application needs **no code
changes**: you place the gateway between clients and the application and point it at
the application's URL.

> The image `flowshield-gateway:dev` is built locally (see below). It is not published to a registry.

## 1. Build the image

```bash
docker build -t flowshield-gateway:dev --target runtime gateway/
```

## 2. Run next to an existing container

If your application runs in a Docker network (here `application-network`) as `backend:8000`:

```bash
docker run -d \
  --name flowshield \
  -p 8080:8080 \
  --network application-network \
  --read-only --cap-drop ALL --security-opt no-new-privileges:true \
  -e FLOWSHIELD_UPSTREAM_URL=http://backend:8000 \
  -e FLOWSHIELD_MAX_CONCURRENCY=64 \
  flowshield-gateway:dev
```

Then send client traffic to port 8080 instead of the application (change your DNS record,
load-balancer target or published port). Stop publishing the application's own port, so
that clients cannot bypass the gateway.

Port 8081 (metrics, health, status) is deliberately **not** published. Scrape it from
inside the network, or set `FLOWSHIELD_ADMIN_TOKEN` and require it.

## 3. Docker Compose

```yaml
services:
  app:
    image: your-app:latest          # unchanged; no published ports
    networks: [internal]
  flowshield:
    image: flowshield-gateway:dev
    environment:
      FLOWSHIELD_UPSTREAM_URL: http://app:8000
      FLOWSHIELD_MAX_CONCURRENCY: "64"
      FLOWSHIELD_ALLOWED_UPSTREAM_HOSTS: app
    ports: ["8080:8080"]
    read_only: true
    cap_drop: [ALL]
    security_opt: ["no-new-privileges:true"]
    networks: [internal, public]
networks:
  internal: {internal: true}
  public: {}
```

## 4. Behind an existing load balancer or TLS terminator

Tell the gateway which peers may set `X-Forwarded-*` headers, or it will replace them with
its own view of the connection:

```bash
-e FLOWSHIELD_TRUSTED_PROXIES=10.0.0.0/8
```

Make sure the front load balancer also uses strict HTTP parsing (request-smuggling risk
when the two disagree; see the threat model T-07).

## 5. HTTPS upstreams

```bash
-e FLOWSHIELD_UPSTREAM_URL=https://api.internal:8443 \
-e FLOWSHIELD_UPSTREAM_CA_FILE=/certs/internal-ca.pem -v $PWD/certs:/certs:ro
```

Certificates are always verified in production mode.

## 6. Choosing the first limits

There is no adaptive control yet (Phase 3). Choose a fixed `FLOWSHIELD_MAX_CONCURRENCY` close
to the number of requests your application can process **in parallel** without latency
rising: for example, worker threads × instances, or the concurrency at which your own load
tests show latency starting to climb. Requests beyond the limit receive an immediate
`503` with `Retry-After: 1` and `X-FlowShield-Reject-Reason: concurrency_limit`. Watch
`flowshield_rejections_total` and `flowshield_upstream_duration_seconds` to adjust.

Endpoints with very different costs (uploads, payments, searches) should get their own
`routes` entries with their own `max_concurrency` (YAML config; see
[`configs/gateway.example.yaml`](../../configs/gateway.example.yaml)).

## 7. Verify

```bash
curl -i http://localhost:8080/                      # proxied; response carries X-Request-Id
docker exec flowshield /usr/local/bin/flowshield-gateway healthcheck && echo healthy
docker run --rm --network application-network curlimages/curl:8.11.1 -s http://flowshield:8081/metrics | grep flowshield_requests
```

What FlowShield does not handle yet (WebSockets off by default, SSE limits, no gRPC) is
listed in [10 — Gateway §2](../architecture/10-gateway.md#2-protocol-support).
