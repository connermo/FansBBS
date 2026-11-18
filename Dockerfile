# syntax=docker/dockerfile:1
FROM node:24-alpine AS web
WORKDIR /web
RUN corepack enable
COPY web/package.json web/pnpm-lock.yaml web/pnpm-workspace.yaml ./
COPY web/patches/ ./patches/
RUN pnpm install --frozen-lockfile
COPY web/ ./
RUN pnpm build

FROM golang:1.26.10 AS build
# Where modules are fetched from; FANSBBS_GOPROXY in .env sets it, as to
# https://goproxy.cn,direct where proxy.golang.org is out of reach.
ARG VERSION=dev
ARG REVISION
ARG GOPROXY=https://proxy.golang.org,direct
WORKDIR /src
COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod go mod download
COPY . .
COPY --from=web /web/dist ./web/dist
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build CGO_ENABLED=0 go build -trimpath -ldflags="-s -w -X main.releaseVersion=${VERSION} -X main.releaseRevision=${REVISION}" -o /fansbbs ./cmd/fansbbs && CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /github-updates ./cmd/github-updates

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /fansbbs /usr/local/bin/fansbbs
COPY --from=build /github-updates /usr/local/bin/github-updates
COPY --from=build /src/internal/scriptrunner/third_party/ /usr/share/licenses/fansbbs/scripts/
EXPOSE 8080
ENTRYPOINT ["fansbbs"]
