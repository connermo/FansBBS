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
ARG GOPROXY=https://proxy.golang.org,direct
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
COPY --from=web /web/dist ./web/dist
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /fansbbs ./cmd/fansbbs

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /fansbbs /usr/local/bin/fansbbs
EXPOSE 8080
ENTRYPOINT ["fansbbs"]
