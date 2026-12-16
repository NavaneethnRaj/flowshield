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
# -race needs cgo; the trixie image ships gcc.
ENV CGO_ENABLED=1
CMD ["sh", "-c", "gofmt -l . | (! grep .) && go vet ./... && go test -race -count=1 ./..."]

FROM deps AS build
ARG VERSION=dev
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -X main.version=${VERSION}" \
      -o /out/flowshield-gateway ./cmd/flowshield-gateway

FROM ${RUNTIME_IMAGE} AS runtime
COPY --from=build /out/flowshield-gateway /usr/local/bin/flowshield-gateway
# distroless :nonroot runs as uid 65532; includes CA certificates for HTTPS upstreams.
USER 65532:65532
EXPOSE 8080 8081
HEALTHCHECK --interval=5s --timeout=3s --start-period=5s --retries=3 \
  CMD ["/usr/local/bin/flowshield-gateway", "healthcheck"]
ENTRYPOINT ["/usr/local/bin/flowshield-gateway"]
