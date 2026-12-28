# syntax=docker/dockerfile:1
# Standalone Linear ERP backend image (independent scope deployment).
# Build from the parent workspace root containing linear-bits/ and linear-erp/:
#   docker build -f linear-erp/backend/Dockerfile -t linear-erp-backend .

FROM golang:1.26.11-bookworm AS build
ENV GOWORK=off CGO_ENABLED=1
RUN apt-get update \
 && apt-get install -y --no-install-recommends python3 \
 && rm -rf /var/lib/apt/lists/*

WORKDIR /src/linear-erp/backend
COPY linear-bits/backend/shared/go.* /src/linear-bits/backend/shared/
COPY linear-erp/backend/go.* ./
COPY linear-bits/backend/scripts/prepare-zen-native.py /src/linear-bits/backend/scripts/prepare-zen-native.py
COPY linear-bits/backend/shared/ /src/linear-bits/backend/shared/
COPY linear-erp/backend/ ./
RUN --mount=type=cache,target=/go/pkg/mod \
    rm -rf bin/zen-go bin/zen-native \
 && python3 /src/linear-bits/backend/scripts/prepare-zen-native.py /src/linear-erp/backend \
 && go mod download
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    mkdir -p /out/bin \
 && go build -ldflags="-s -w" -o /out/bin/erp-server ./cmd/server \
 && go build -ldflags="-s -w" -o /out/bin/erp-migrate ./cmd/migrate

FROM debian:bookworm-slim AS runtime
RUN apt-get update \
 && apt-get install -y --no-install-recommends ca-certificates \
 && rm -rf /var/lib/apt/lists/* \
 && groupadd --system --gid 10001 linear \
 && useradd --system --uid 10001 --gid linear --home /home/linear --create-home linear \
 && mkdir -p /app/uploads \
 && chown -R 10001:10001 /app

WORKDIR /app
COPY --from=build /out/bin/erp-server /out/bin/erp-migrate /usr/local/bin/
COPY --from=build /src/linear-erp/backend/db/migrations /app/migrations

ENV MIGRATIONS_DIR=/app/migrations

USER 10001:10001
EXPOSE 8081
HEALTHCHECK --interval=15s --timeout=5s --retries=5 --start-period=10s \
  CMD ["bash", "-c", "exec 3<>/dev/tcp/127.0.0.1/${HTTP_PORT:-${PORT:-8081}} && printf 'GET /healthz HTTP/1.0\\r\\nHost: localhost\\r\\n\\r\\n' >&3 && head -n1 <&3 | grep -q ' 200 '"]

CMD ["erp-server"]
