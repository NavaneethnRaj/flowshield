# syntax=docker/dockerfile:1
# FlowShield gateway (data plane). Stages: deps → test (race) → build → runtime.
ARG GO_IMAGE=golang:1.27.5-trixie
ARG RUNTIME_IMAGE=gcr.io/distroless/static-debian13:nonroot

FROM ${GO_IMAGE} AS deps
WORKDIR /src
ENV GOTOOLCHAIN=local GOFLAGS=-mod=readonly
COPY go.mod go.sum ./
RUN go mod download && go mod verify

FROM deps AS test
COPY . .
# Shared configuration schema and fixtures (cross-validation with the control
# plane): docker build --build-context schema=../configs/schema --target test
COPY --from=schema v1 /schema/v1
ENV FLOWSHIELD_SCHEMA_DIR=/schema/v1 FLOWSHIELD_REQUIRE_SCHEMA=1
# -race needs cgo; the trixie image ships gcc.
ENV CGO_ENABLED=1
CMD ["sh", "-c", "gofmt -l . | (! grep .) && go vet ./... && go test -race -count=1 ./..."]

FROM deps AS build
ARG VERSION=dev
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -X main.version=${VERSION}" \
      -o /out/flowshield-gateway ./cmd/flowshield-gateway \
 && mkdir -p /out/state

FROM ${RUNTIME_IMAGE} AS runtime
COPY --from=build /out/flowshield-gateway /usr/local/bin/flowshield-gateway
# Last-known-good configuration cache (FLOWSHIELD_CONFIG_CACHE_FILE); a named
# volume mounted here inherits this ownership on creation.
COPY --from=build --chown=65532:65532 /out/state /var/lib/flowshield
# distroless :nonroot runs as uid 65532; includes CA certificates for HTTPS upstreams.
USER 65532:65532
EXPOSE 8080 8081
HEALTHCHECK --interval=5s --timeout=3s --start-period=5s --retries=3 \
  CMD ["/usr/local/bin/flowshield-gateway", "healthcheck"]
ENTRYPOINT ["/usr/local/bin/flowshield-gateway"]
