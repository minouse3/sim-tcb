# syntax=docker/dockerfile:1

ARG GO_VERSION=1.25.1
ARG TAILWIND_VERSION=v4.1.13
ARG TEMPL_VERSION=v0.3.943
ARG SQLC_VERSION=v1.30.0
ARG AIR_VERSION=v1.62.0

# ------------------------------------------------------------------------------
# Stage 1: Development target (Go + templ + sqlc + air + Tailwind CLI)
# ------------------------------------------------------------------------------
FROM golang:${GO_VERSION}-alpine AS dev

ARG TARGETARCH
ARG TAILWIND_VERSION
ARG TEMPL_VERSION
ARG SQLC_VERSION
ARG AIR_VERSION

RUN apk add --no-cache ca-certificates curl git tzdata gcc musl-dev libstdc++ libgcc

ENV TZ=Asia/Jakarta

RUN case "${TARGETARCH}" in \
      "amd64") TW_ARCH="x64" ;; \
      "arm64") TW_ARCH="arm64" ;; \
      *) echo "Unsupported arch: ${TARGETARCH}" && exit 1 ;; \
    esac && \
    curl -fsSL "https://github.com/tailwindlabs/tailwindcss/releases/download/${TAILWIND_VERSION}/tailwindcss-linux-${TW_ARCH}-musl" \
      -o /usr/local/bin/tailwindcss && \
    chmod +x /usr/local/bin/tailwindcss

RUN go install github.com/a-h/templ/cmd/templ@${TEMPL_VERSION} && \
    go install github.com/sqlc-dev/sqlc/cmd/sqlc@${SQLC_VERSION} && \
    go install github.com/air-verse/air@${AIR_VERSION}

WORKDIR /workspace

COPY go.mod go.sum* ./
RUN go mod download || true

EXPOSE 8080

CMD ["air", "-c", ".air.toml"]

# ------------------------------------------------------------------------------
# Stage 2: Production builder (codegen + CSS compile + static Go binary)
# ------------------------------------------------------------------------------
FROM dev AS builder

WORKDIR /src

COPY . .

RUN templ generate && \
    sqlc generate && \
    tailwindcss -i web/src/input.css -o web/static/css/app.css --minify && \
    go mod tidy && \
    CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/server ./cmd/server

# ------------------------------------------------------------------------------
# Stage 3: Minimal production runtime (default target)
# ------------------------------------------------------------------------------
FROM alpine:3.21 AS prod

RUN apk add --no-cache ca-certificates tzdata wget && \
    addgroup -S appgroup && adduser -S appuser -G appgroup

ENV TZ=Asia/Jakarta

WORKDIR /app

COPY --from=builder /out/server /app/server

USER appuser

EXPOSE 8080

HEALTHCHECK --interval=30s --timeout=5s --start-period=15s --retries=3 \
  CMD wget -qO- http://127.0.0.1:8080/healthz >/dev/null || exit 1

ENTRYPOINT ["/app/server"]
