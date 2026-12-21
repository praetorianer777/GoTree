# syntax=docker/dockerfile:1

# Base images are pinned by digest so a build is reproducible; Dependabot
# bumps the digests.

# BuildKit sets BUILDPLATFORM itself; the default only keeps the legacy
# builder (docker without buildx) working, which leaves it empty.
ARG BUILDPLATFORM=linux/amd64

FROM --platform=$BUILDPLATFORM node:lts-alpine@sha256:86e5f875d14818ce8131f24a3e8936c20694140045b8f03b645e60534852424e AS web
WORKDIR /src/web
COPY web/package.json web/package-lock.json ./
RUN npm ci --no-audit --no-fund
COPY web/ ./
RUN npm run build

# The Go stage cross-compiles on the build platform; CGO is off, so no
# emulation is needed for the arm64 image.
FROM --platform=$BUILDPLATFORM golang:1-alpine@sha256:8a75a689dd0c842764e6df05ff6d8a06fd2c2824f3668352f747bef28e6b39fa AS go
ARG TARGETOS TARGETARCH
ARG VERSION=dev
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
COPY --from=web /src/web/dist ./web/dist
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH \
    go build -trimpath -ldflags "-s -w -X main.version=${VERSION#v}" -o /out/gotree ./cmd/gotree \
 && mkdir -p /out/root && mkdir -m 0700 /out/root/data

FROM gcr.io/distroless/static-debian12:nonroot@sha256:afa5c872c891853ca7fcf1f12c3edb23f7eeef36189728842dd51042ff57f7ab
LABEL org.opencontainers.image.licenses="AGPL-3.0-only AND CC-BY-4.0"
COPY --from=go /out/gotree /gotree
# The logo's CC BY 4.0 attribution travels with the image.
COPY LICENSE NOTICE /usr/share/doc/gotree/
# Created here so the volume starts out owned by the nonroot user and closed
# to everyone else: it holds the database with password hashes and API keys.
# Its parent is copied because COPY of a directory creates the target with
# mode 0755 and only keeps the modes of what is inside.
COPY --from=go --chown=nonroot:nonroot /out/root/ /
ENV GOTREE_DATA_DIR=/data GOTREE_LISTEN_ADDR=:8080
VOLUME /data
EXPOSE 8080
USER nonroot
# There is no shell or curl in the image; the binary probes /api/health itself.
HEALTHCHECK --interval=30s --timeout=5s --start-period=15s --retries=3 CMD ["/gotree", "healthcheck"]
ENTRYPOINT ["/gotree"]
