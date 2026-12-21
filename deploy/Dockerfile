# syntax=docker/dockerfile:1.7
# Unsigned image: server, ctl, the built web app and reader assets, and pinned native ffprobe/FFmpeg per ADR-0028.
# Nothing is downloaded at run time. Build context is the repository root.
# Platforms: linux/amd64 (default) and linux/arm64. CI builds and smoke-tests each natively (ADR-0127).

ARG GO_VERSION=1.26
ARG NODE_VERSION=25.2.1
ARG DEBIAN_RELEASE=bookworm

# ---- pinned FFmpeg (BtbN autobuild, LGPL static) -----------------------------
# BtbN deletes autobuilds after a few weeks; when this URL starts returning 404, move all three pins (and the copy in
# .github/workflows/backend.yml) to a current autobuild. The SHA-256 values are the release assets' published digests.
FROM debian:${DEBIAN_RELEASE}-slim AS ffmpeg
ARG TARGETARCH
ARG FFMPEG_TAG=autobuild-2026-12-19-13-21
ARG FFMPEG_VERSION=n8.1.4-43-gfc652537fd
ARG FFMPEG_SHA256_AMD64=1ffe1afc182908682c9ae5cfc3333afd856868ec03f9d9d75914a3a5cac3895a
ARG FFMPEG_SHA256_ARM64=c21d2d1f27dcdccebac026f907798bc95e9b476a0b4210de80a02357038a0187
RUN apt-get update && apt-get install -y --no-install-recommends ca-certificates curl xz-utils \
 && rm -rf /var/lib/apt/lists/*
WORKDIR /tmp/ffmpeg
RUN case "${TARGETARCH:-amd64}" in \
      amd64) arch=linux64; sum="${FFMPEG_SHA256_AMD64}" ;; \
      arm64) arch=linuxarm64; sum="${FFMPEG_SHA256_ARM64}" ;; \
      *) echo "unsupported TARGETARCH ${TARGETARCH}" >&2; exit 1 ;; \
    esac \
 && archive="ffmpeg-${FFMPEG_VERSION}-${arch}-lgpl-8.1" \
 && curl -fsSL -o ff.tar.xz \
      "https://github.com/FFmpeg-Builds/FFmpeg-Builds/releases/download/${FFMPEG_TAG}/${archive}.tar.xz" \
 && echo "${sum}  ff.tar.xz" | sha256sum -c - \
 && tar -xJf ff.tar.xz --strip-components=1 \
 && mkdir -p /out/bin /out/licenses \
 && cp bin/ffmpeg bin/ffprobe /out/bin/ \
 && test -s LICENSE.txt \
 && cp LICENSE.txt /out/licenses/ \
 && { echo "source: https://github.com/FFmpeg-Builds/FFmpeg-Builds/releases/tag/${FFMPEG_TAG}"; \
      echo "archive: ${archive}.tar.xz"; echo "sha256: ${sum}"; \
      /out/bin/ffmpeg -hide_banner -version; } > /out/BUILDINFO.txt \
 && /out/bin/ffprobe -hide_banner -version | head -1

# ---- web app and reader assets (lockfile install, no network at run time) ----
FROM node:${NODE_VERSION}-${DEBIAN_RELEASE}-slim AS web
WORKDIR /w
COPY apps/web/package.json apps/web/package-lock.json ./
RUN npm ci
COPY apps/web/ ./
RUN npm run build  && test -s dist/index.html && test -d dist/reader

# ---- Go build ---------------------------------------------------------------
FROM golang:${GO_VERSION}-${DEBIAN_RELEASE} AS build
WORKDIR /src
COPY apps/server/go.mod apps/server/go.sum ./
RUN go mod download
COPY apps/server/ .
# Empty for release builds; CI sets it to "edge.<commit>" for main builds (ADR-0147).
ARG LITARA_BUILD=""
RUN CGO_ENABLED=0 go build -trimpath -ldflags "-X main.build=${LITARA_BUILD}" -o /out/server ./cmd/server \
 && CGO_ENABLED=0 go build -trimpath -o /out/ctl ./cmd/ctl

# ---- runtime ----------------------------------------------------------------
FROM debian:${DEBIAN_RELEASE}-slim
RUN apt-get update && apt-get install -y --no-install-recommends ca-certificates \
 && rm -rf /var/lib/apt/lists/* \
 && groupadd --system --gid 10001 litara \
 && useradd --system --uid 10001 --gid 10001 --no-create-home litara
COPY --from=ffmpeg /out/bin/ffmpeg /out/bin/ffprobe /opt/litara/bin/
COPY --from=ffmpeg /out/BUILDINFO.txt /opt/litara/ffmpeg-BUILDINFO.txt
COPY --from=ffmpeg /out/licenses/ /usr/share/doc/litara/ffmpeg/
COPY --from=build /out/server /out/ctl /usr/local/bin/
COPY --from=web /w/dist /opt/litara/web
COPY apps/server/THIRD_PARTY_NOTICES.md /usr/share/doc/litara/THIRD_PARTY_NOTICES.md
COPY apps/web/THIRD_PARTY_NOTICES.md /usr/share/doc/litara/web-THIRD_PARTY_NOTICES.md
COPY apps/server/third_party/licenses/ /usr/share/doc/litara/licenses/
COPY LICENSE /usr/share/doc/litara/LICENSE
# Writable managed-library and book drop (ADR-0140) mount points; index libraries mount media read-only elsewhere.
RUN mkdir -p /library /bookdrop /cache && chown litara:litara /library /bookdrop /cache
# Starts as root only to give the writable folders to PUID:PGID, then drops to that user (ADR-0159). The defaults keep
# the image's own litara user (10001). `docker run --user` skips the switch and runs as the given user.
COPY --chmod=0755 deploy/docker/entrypoint.sh /usr/local/bin/litara-entrypoint
ENV LITARA_FFPROBE_PATH=/opt/litara/bin/ffprobe \
    LITARA_FFMPEG_PATH=/opt/litara/bin/ffmpeg \
    LITARA_HTTP_ADDR=0.0.0.0:8080 \
    PUID=10001 \
    PGID=10001
# Web assets are present in the image; the compose file (or the operator) enables them with LITARA_WEB_DIR=/opt/litara/web
# and LITARA_PUBLIC_ORIGIN. The web reader is served by the same listener under /reader/ (ADR-0131).
EXPOSE 8080
ENTRYPOINT ["litara-entrypoint"]
CMD ["server"]
