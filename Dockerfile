# syntax=docker/dockerfile:1

ARG NODE_IMAGE=node:24.22.2-bookworm
ARG GO_IMAGE=golang:1.26.6
ARG RUNTIME_IMAGE=debian:trixie-slim

FROM --platform=$BUILDPLATFORM ${NODE_IMAGE} AS webui-builder
ARG NPM_REGISTRY=https://registry.npmjs.org/
ENV npm_config_registry=${NPM_REGISTRY}
RUN npm install --global npm@12.2.1
WORKDIR /build
COPY scripts/webui.sh scripts/webui.sh
COPY webui/react/package.json webui/react/package-lock.json webui/react/.nvmrc webui/react/.npmrc webui/react/
COPY webui/react/vendor/ webui/react/vendor/
RUN ./scripts/webui.sh deps
COPY webui/react/ webui/react/
RUN ./scripts/webui.sh build

FROM --platform=$BUILDPLATFORM ${GO_IMAGE} AS builder
ARG GOPROXY=https://proxy.golang.org,direct
ENV GOPROXY=${GOPROXY}
ARG TARGETOS
ARG TARGETARCH
ARG VERSION=dev
ARG COMMIT=unknown
ARG BRANCH=unknown
ARG BUILD_TIME=unknown
WORKDIR /build
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN go install github.com/swaggo/swag/cmd/swag@v1.16.6 && \
    swag init -pd -g cmd/komga/main.go --exclude webui/react
COPY --from=webui-builder /build/webui/dist webui/dist
RUN CGO_ENABLED=0 GOOS=${TARGETOS} GOARCH=${TARGETARCH} \
    go build -trimpath -tags='go_json,embed_ui' \
    -ldflags="-w -s \
    -X 'github.com/ha1baraOnly/komga-next/internal/interfaces/api/handler.Version=${VERSION}' \
    -X 'github.com/ha1baraOnly/komga-next/internal/interfaces/api/handler.GitCommit=${COMMIT}' \
    -X 'github.com/ha1baraOnly/komga-next/internal/interfaces/api/handler.GitBranch=${BRANCH}' \
    -X 'github.com/ha1baraOnly/komga-next/internal/interfaces/api/handler.BuildTime=${BUILD_TIME}'" \
    -o komga-next ./cmd/komga

FROM ${RUNTIME_IMAGE}
ARG VERSION=dev
LABEL org.opencontainers.image.title="Komga Next" \
    org.opencontainers.image.description="A media server for comics/mangas/BDs/magazines/eBooks with an OPDS catalog" \
    org.opencontainers.image.version="${VERSION}" \
    org.opencontainers.image.source="https://github.com/ha1baraOnly/komga-next" \
    org.opencontainers.image.licenses="MIT"
RUN apt-get update && \
    apt-get install -y --no-install-recommends ca-certificates tzdata mailcap wget poppler-utils && \
    rm -rf /var/lib/apt/lists/* && \
    groupadd -g 1000 komga && \
    useradd -u 1000 -g komga -d /app -s /usr/sbin/nologin komga && \
    mkdir -p /app /data /config /cache && \
    chown -R komga:komga /app /data /config /cache
ENV TZ=UTC \
    GIN_MODE=release \
    DATA_DIR=/data \
    CONFIG_DIR=/config \
    CACHE_DIR=/cache \
    SERVER_PORT=8080
WORKDIR /app
COPY --chown=komga:komga --from=builder /build/komga-next /app/komga-next
COPY --chown=komga:komga LICENSE THIRD_PARTY_NOTICES.md /app/licenses/
COPY --chown=komga:komga licenses/go /app/licenses/licenses/go
COPY --chown=komga:komga webui/react/licenses /app/licenses/webui/react/licenses
COPY --chmod=755 scripts/healthcheck.sh /usr/local/bin/healthcheck.sh
USER komga
EXPOSE 8080
HEALTHCHECK --interval=30s --timeout=10s --start-period=5s --retries=3 \
    CMD /usr/local/bin/healthcheck.sh
ENTRYPOINT ["/app/komga-next"]
