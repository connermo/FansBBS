# syntax=docker/dockerfile:1
FROM emscripten/emsdk:4.0.22@sha256:a08b927777707813e64af195db105f935bd554f5825606b2048031151a9635f5 AS dsd-build
COPY web/scripts/build-dsd.sh /build-dsd.sh
RUN sh /build-dsd.sh

FROM scratch AS dsd
COPY --from=dsd-build /out/ /

FROM node:24-alpine AS web
WORKDIR /web
RUN corepack enable
COPY web/package.json web/pnpm-lock.yaml ./
RUN --mount=type=cache,target=/root/.local/share/pnpm/store pnpm install --frozen-lockfile
COPY web/scripts/ ./scripts/
COPY web/src/lib/emojipack.js ./src/lib/emojipack.js
RUN node scripts/icons.mjs && node scripts/emoji.mjs
COPY web/index.html web/vite.config.js web/svelte.config.js ./
COPY web/public/ ./public/
COPY --from=dsd / /web/public/dsd/
COPY web/src/ ./src/
RUN pnpm exec vite build

FROM golang:1.27.4 AS build
# Where modules are fetched from; FANSBBS_GOPROXY in .env sets it, as to
# https://goproxy.cn,direct where proxy.golang.org is out of reach.
ARG GOPROXY=https://proxy.golang.org,direct
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd/github-updates/ ./cmd/github-updates/
COPY internal/githubupdates/ ./internal/githubupdates/
RUN --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /github-updates ./cmd/github-updates
COPY cmd/fansbbs/ ./cmd/fansbbs/
COPY internal/ ./internal/
COPY web/embed.go ./web/embed.go
COPY --from=web /web/dist ./web/dist
ARG VERSION=dev
ARG REVISION
RUN --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 go build -trimpath -ldflags="-s -w -X main.releaseVersion=${VERSION} -X main.releaseRevision=${REVISION}" -o /fansbbs ./cmd/fansbbs

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /fansbbs /usr/local/bin/fansbbs
COPY --from=build /github-updates /usr/local/bin/github-updates
COPY --from=build /src/internal/scriptrunner/third_party/ /usr/share/licenses/fansbbs/scripts/
EXPOSE 8080
ENTRYPOINT ["fansbbs"]
