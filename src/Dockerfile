# syntax=docker/dockerfile:1

FROM golang:1.27.0-alpine AS builder

WORKDIR /src
ENV CGO_ENABLED=0 \
    GOOS=linux \
    GOFLAGS=-mod=readonly

# Download dependencies separately so source-only changes reuse this layer.
COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod \
    go mod download

COPY . .
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    mkdir -p /out && go build -trimpath -buildvcs=false -ldflags="-s -w" -o /out/server .

FROM alpine:latest AS runtime

# Keep runtime dependencies small while supporting outbound TLS and local time zones.
RUN apk add --no-cache ca-certificates tzdata && \
    update-ca-certificates

WORKDIR /app
COPY --from=builder --chown=10001:10001 /out/server /app/server
COPY --from=builder /src/internal/adapters/inbound/http/pages/css/ /app/static/css/

USER 10001:10001
EXPOSE 3000
ENTRYPOINT ["/app/server"]
