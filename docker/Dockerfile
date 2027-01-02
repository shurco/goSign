# syntax=docker/dockerfile:1
# Firmisto in one image: `firmisto server` (the API and the web app), `firmisto worker`, `firmisto migrate`
# and the commands of the operator.

### Web app: static files, the same for every platform
FROM --platform=$BUILDPLATFORM oven/bun:1.3-alpine AS web

WORKDIR /app/web/private

COPY web/private/package.json web/private/bun.lock ./
RUN --mount=type=cache,target=/root/.bun/install/cache \
    bun install --frozen-lockfile

COPY web/private ./
RUN bun run build

### Build stage: Go compiles for the target platform by itself, with no emulation
FROM --platform=$BUILDPLATFORM golang:1.27-alpine AS builder

ARG TARGETOS
ARG TARGETARCH
ARG VERSION=dev
ARG GIT_COMMIT=unknown
ARG BUILD_DATE

WORKDIR /src

COPY go.mod go.sum ./
COPY third_party ./third_party
RUN --mount=type=cache,target=/root/.cache/go-build \
    --mount=type=cache,target=/go/pkg/mod \
    go mod download

COPY cmd ./cmd
COPY internal ./internal
COPY migrations ./migrations
COPY pkg ./pkg
COPY --from=web /app/web/private/dist ./internal/web/dist

RUN --mount=type=cache,target=/root/.cache/go-build \
    --mount=type=cache,target=/go/pkg/mod \
    CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath \
    -ldflags="-s -w -X main.version=$VERSION -X main.gitCommit=$GIT_COMMIT -X main.buildDate=${BUILD_DATE:-$(date -u +%F)}" \
    -o /out/firmisto ./cmd/server

### Runtime stage
FROM alpine:3.25

# Volume mount points must exist here: Docker copies their owner into a new named volume, and a
# missing path becomes a root-owned volume. lc_files holds the files of people. The ids are fixed,
# so that a folder of the host can be given to the same user.
RUN apk add --no-cache ca-certificates tzdata && \
    addgroup -S -g 10001 firmisto && adduser -S -u 10001 -G firmisto firmisto && \
    mkdir -p /data/base && mkdir -m 700 /data/lc_files && \
    chown -R firmisto:firmisto /data

LABEL org.opencontainers.image.licenses="AGPL-3.0-only" \
    org.opencontainers.image.source="https://github.com/shurco/firmisto"

COPY --from=builder /out/firmisto /usr/local/bin/firmisto
COPY LICENSE THIRD_PARTY_NOTICES.md internal/assets/fonts/LICENSE-LiberationSans.txt internal/assets/fonts/OFL-*.txt web/private/src/lib/assets/fonts/OFL-MarckScript.txt /usr/share/licenses/firmisto/
COPY licenses /usr/share/licenses/firmisto/third-party

# Firmisto writes to FIRMISTO_DATA_DIR and to /tmp only, so the image runs with a read-only file
# system. GOMEMLIMIT is for a container of 1 GB: PDFium takes up to 512 MB outside of the memory
# that Go counts here.
ENV FIRMISTO_DATA_DIR=/data \
    GOMEMLIMIT=350MiB

WORKDIR /data
USER 10001:10001

EXPOSE 8088

ENTRYPOINT ["firmisto"]
CMD ["server"]
