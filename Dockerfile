# syntax=docker/dockerfile:1.7

# ============================================================================
# Stage 1: Builder (static, stripped Linux binaries)
# ============================================================================
FROM golang:1.26-alpine AS builder

WORKDIR /src

RUN apk add --no-cache git ca-certificates tzdata

COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod \
    go mod download

COPY . .

ARG VERSION=1.0.0
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 GOOS=linux GOARCH=amd64 \
      go build -trimpath -ldflags="-s -w -X main.version=${VERSION}" -o /out/core-api ./cmd/api \
    && CGO_ENABLED=0 GOOS=linux GOARCH=amd64 \
      go build -trimpath -ldflags="-s -w" -o /out/migrate ./cmd/migrate

# ============================================================================
# Stage 2: Minimal Hardened Production Runtime
# ============================================================================
FROM alpine:3.21

LABEL org.opencontainers.image.title="AduragbemeeSings Core API" \
      org.opencontainers.image.description="Production Go backend for AduragbemeeSings" \
      org.opencontainers.image.vendor="AduragbemeeSings"

RUN apk add --no-cache ca-certificates tzdata wget \
    && addgroup -S appgroup \
    && adduser -S -G appgroup -h /app -s /sbin/nologin appuser

WORKDIR /app

COPY --from=builder --chown=appuser:appgroup /out/core-api /app/core-api
COPY --from=builder --chown=appuser:appgroup /out/migrate /app/migrate

USER appuser:appgroup

EXPOSE 8080

HEALTHCHECK --interval=30s --timeout=3s --start-period=10s --retries=3 \
  CMD wget -qO- http://127.0.0.1:8080/healthz || exit 1

ENTRYPOINT ["/app/core-api"]
