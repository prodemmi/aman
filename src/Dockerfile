# syntax=docker/dockerfile:1

FROM golang:1.27.0-alpine AS builder

WORKDIR /src
ENV CGO_ENABLED=0 \
    GOOS=linux \
    GOPROXY=https://go.iranserver.com/repository/go/ \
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
RUN APK_VER="$(cut -d. -f1-2 /etc/alpine-release)" && \
    printf '%s\n' \
      "http://mirror-linux.runflare.com/alpine/v${APK_VER}/main" \
      "http://mirror-linux.runflare.com/alpine/v${APK_VER}/community" \
      > /etc/apk/repositories && \
    apk add --no-cache ca-certificates tzdata && \
    update-ca-certificates

WORKDIR /app
COPY --from=builder --chown=10001:10001 /out/server /app/server
COPY --from=builder /src/internal/adapters/inbound/http/pages/css/ /app/static/css/

USER 10001:10001
EXPOSE 9090
ENTRYPOINT ["/app/server"]
