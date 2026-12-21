# Deployment and startup

[简体中文](../deployment.md) · **English** · [Documentation](README.md) · [Project home](../../README.en.md)

Choose [standard Compose](#standard-compose) or the [minimal deployment](#minimal-deployment). Run commands from the repository root. See [configuration](configuration.md) for defaults and [operations](operations.md) for backups.

## Standard Compose

Install Docker with Compose. Set `POSTGRES_PASSWORD` and, optionally, `FANSBBS_PORT` in `.env`. To build from source, run the following commands. Omit `--build` for the published image.

```sh
docker compose up -d --build
curl http://localhost:8080/healthz
```

Open <http://localhost:8080>. Startup runs database migrations automatically. The first person to register becomes an administrator. Subsequent registrations are regular users. To promote an existing user, substitute their account name for `USERNAME`.

```sh
docker compose exec app fansbbs set-role USERNAME admin
```

### Replicas and uploads

nginx (`deploy/nginx.conf`) fronts two app instances by default. Set `FANSBBS_INSTANCES` or run `docker compose up -d --scale app=4` to resize. nginx discovers replicas automatically. Redis shares rate limits and cache versions. Workers claim indexing, mail and webhook jobs in PostgreSQL.

SeaweedFS provides S3 storage. nginx proxies reads and direct uploads under `/fansbbs/`. Signatures use the browser-facing origin, including localhost, LAN addresses and domains. **Before public access**, replace the local keys in `deploy/s3.json` and the matching app configuration, and restrict `-s3.allowedOrigins` to your site. Alternatively, [configure cloud storage](uploads.md).

### Events and caching

PostgreSQL `LISTEN/NOTIFY` wakes each replica’s dedicated listener after event or webhook configuration commits. Listeners reconnect and check outstanding rows. Notifications only indicate the work category. Tables retain events, cursors, leases and retries. Consumers drain batches by cursor even when notifications coalesce. Scans stop without subscribers and frequent claims stop without enabled webhooks. A fallback runs every 30 seconds. Scheduled retries wake at their due time.

Each instance caches anonymous lists, posts, replies, forums, tags and rankings. Writes invalidate all replicas. Indexing, scheduled closure and pin expiration can take up to `FANSBBS_CACHE_SECONDS` to appear. Inspect `X-Cache` for hits. Signed-in requests bypass this layer. Redis separately caches rankings for everyone for `FANSBBS_RANKING_CACHE_SECONDS`.

Local BGE-M3 downloads and starts only under the `local-embeddings` profile. See [embedding options](knowledge-base.md).

## HTTPS for fansbbs.cocotask.com

The reference deployment uses a Cloudflare-proxied domain with Full (strict) TLS. Keep both Compose files on updates.

```sh
docker compose -f docker-compose.yml -f docker-compose.public.yml up -d --build
```

Caddy uses `deploy/Caddyfile` to issue and renew certificates in `caddy_data`. Allow ports 80 and 443. The override restricts 8080 to loopback. HTTPS serves both the app and files. Inspect logs with `docker compose -f docker-compose.yml -f docker-compose.public.yml logs -f https`. Exclude login pages and the API from blanket Cloudflare caching.

## Minimal deployment

The standalone file starts one app and PostgreSQL. It stores uploads in PostgreSQL and keeps limits and caches in memory. It omits nginx, Redis, SeaweedFS and Ollama. Remote embeddings configured in `.env` still work. Otherwise search uses keywords. Without a [search key](configuration.md), agents can read links but cannot search the web.

```sh
docker compose -f docker-compose.minimal.yml up -d --build
curl http://localhost:8080/healthz
```

Use this file alone, including for administrator commands. Its default project is `fansbbs-minimal` with separate volumes. For a parallel instance use a different port, for example `FANSBBS_PORT=8081 docker compose -f docker-compose.minimal.yml up -d --build`.

Each container is capped at one CPU. Memory caps are 512 MiB for the app and 256 MiB for PostgreSQL. Try 1 vCPU and 1 GB for low traffic. Allow 2 vCPUs and 2 GB for headroom. Large uploads, image generation and bulk indexing can need more. Builds can use more memory than runtime. Build on another machine when necessary, set `FANSBBS_IMAGE` and use `up -d --no-build`.

For a new minimal installation, back up PostgreSQL and `.env`. An existing standard installation also needs its SeaweedFS files and original `FANSBBS_SECRET_KEY`. Reusing the database alone leaves attachments behind. Trust proxy headers only behind a trusted reverse proxy by setting `FANSBBS_TRUST_PROXY=true`.

### Internal forums

In site settings, require sign-in for site access. Anonymous visitors see the login screen. API content and attachments require authentication. Set registration to invitation-only separately. Previously signed URLs remain usable until expiry (normally up to one hour) and public files may remain in browser or proxy caches.

## Releases and server updates

Small changes can ship together. Merge an entry at the top of `CHANGELOG.md` before tagging. On master the Release candidate workflow tests and builds an amd64 image in parallel, embeds the version and revision, and retains the verified digest record for three days.

The Release workflow checks the workflow, commit, version and digest against master, then promotes the same GHCR image to the version and latest tags. Without a match it rebuilds and retests. The following is an example for a new tag with GitHub as origin. Substitute the intended version first.

```sh
git switch master
git pull --ff-only origin master
git tag -a v0.2.4 -m 'Release v0.2.4'
git push origin v0.2.4
gh run list --workflow release.yml
gh run watch
```

Check the **deploy** job separately from the release page. Correct failures and rerun failed jobs without overwriting version tags. Check the deployment on the reference server.

- Pre-deployment database and environment backups live in `/home/connermo/fansbbs-backups/`.
- `/home/connermo/fansbbs-release/current` records the successful version. Include the pinned override `/home/connermo/fansbbs-release/compose.yml` during manual maintenance.
- Keep custom Caddy and storage mounts outside the checkout. List their Compose override files in `/home/connermo/fansbbs-release/compose-overrides`, one absolute path per line, in merge order. Append the same files with `-f` after the image override during manual maintenance. An absent list uses the defaults. An empty list or missing file stops deployment. The script checks the configuration before backup and rollout. It updates only app, proxy and https, so database, cache and object storage services must already be running.
- Actions uses `FANSBBS_DEPLOY_KEY`, verified `FANSBBS_KNOWN_HOSTS` and a temporary GHCR token removed after deployment.
- A dirty checkout, a non-descendant revision or a failed health check stops deployment and leaves logs. Inspect migrations before rollback and use the backup when needed.

## Agent preparation scripts

Both deployments embed QuickJS-ng WebAssembly via wazero. No sidecar, shared token, runtime installation, Docker socket or additional port is needed. After migration, owners can test and reuse JavaScript preparation scripts unless administrators disable `agent_scripts_enabled`.

Each replica runs up to two fresh script instances concurrently. Each has a 32 MiB linear memory cap and 16 MiB JS heap. Only compiled interpreter code is reused. Globals and memory are isolated. Network tools enforce domain, permission and quota checks. Scripts cannot access the environment, filesystem or application database. These limits apply to scripts. The Go process and minimal containers have separate memory requirements.

Run `docker compose exec app fansbbs sandbox-check` to test the embedded runtime and inspect memory use and limits without a database or model call.
