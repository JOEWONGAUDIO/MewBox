# The default build needs only the checked-in sources. "prepared" lets
# offline CI provide the exact same three binaries via scripts/stage.sh.
ARG ARTIFACTS=compile
ARG RUNTIME=alpine:3.23
FROM --platform=$BUILDPLATFORM node:24-alpine AS ui
WORKDIR /web
RUN npm install --global --no-audit --no-fund pnpm@11.25.0
COPY web/package.json web/pnpm-lock.yaml web/pnpm-workspace.yaml ./
RUN pnpm install --frozen-lockfile
COPY web/ ./
RUN pnpm run build && test -s dist/index.html

FROM --platform=$BUILDPLATFORM golang:1.27-alpine AS compile
WORKDIR /src
RUN apk add --no-cache curl ca-certificates
COPY go.mod go.sum ./
RUN go mod download
COPY scripts/fetch-cores.sh scripts/checksums.txt ./scripts/
ARG TARGETARCH
RUN sh scripts/fetch-cores.sh linux-${TARGETARCH} /out
COPY cmd ./cmd
COPY internal ./internal
COPY web/package.json web/version.go ./web/
COPY --from=ui /web/dist/index.html ./cmd/mewbox/ui/index.html
RUN CGO_ENABLED=0 GOOS=linux GOARCH=${TARGETARCH} go build -trimpath -ldflags="-s -w" -o /out/mewbox ./cmd/mewbox

FROM scratch AS prepared
ARG TARGETARCH
COPY dist/linux-${TARGETARCH}/ /out/

FROM ${ARTIFACTS} AS artifacts
FROM ${RUNTIME}
LABEL org.opencontainers.image.title="MewBox" org.opencontainers.image.version="0.1.5"
RUN if ! apk info -e ca-certificates libstdc++ libgcc >/dev/null; then \
        apk add --no-cache ca-certificates libstdc++ libgcc || exit 1; \
    fi && mkdir -p /data && chown 10001:10001 /data
COPY --from=artifacts /out/ /app/
ENV DATA_DIR=/data CORE_DIR=/app LISTEN_LAN=1 WEB_PORT=9090
USER 10001:10001
WORKDIR /app
EXPOSE 9090/tcp 7890/tcp
VOLUME ["/data"]
HEALTHCHECK --start-period=30s --interval=30s --timeout=4s CMD ["/app/mewbox","health"]
ENTRYPOINT ["/app/mewbox"]
CMD ["serve"]
