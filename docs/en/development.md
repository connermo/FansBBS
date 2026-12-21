# Development and testing

[简体中文](../development.md) · **English** · [Documentation](README.md) · [Project home](../../README.en.md)

FansBBS uses Go 1.26, PostgreSQL with pgvector, and Svelte. The build embeds `web/dist` via `embed.go`. See the [product requirements](prd.md) for milestones M1–M10 and the [translation guide](i18n.md) for new interface strings.

## Local development

Install Go, PostgreSQL and Node.js 24 with pnpm. Start each command in a separate terminal at the repository root. Replace the database URL first.

```sh
DATABASE_URL=postgres://... go run ./cmd/fansbbs
cd web && pnpm install && pnpm dev
```

The API listens on port 8080. Without a web build the binary only serves the API. Docker builds both layers. Build the UI before compiling the standalone binary.

```sh
(cd web && pnpm install && pnpm build) && go build ./cmd/fansbbs
```


For DSF/DFF playback, use `make web`, `make dev-web` or `make e2e` with Docker Buildx. The first build compiles a dedicated [LibAV.js](https://github.com/Yahweasel/libav.js) variant using [pinned sources and checksums](../../web/scripts/build-dsd.sh). The generated modules in `web/public/dsd` are ignored by Git. To prepare them before running pnpm directly, run `docker buildx build --target dsd --output type=local,dest=web/public/dsd .` from the repository root. Docker images already include them.

### Fast UI iteration

Without local Node.js, use Docker.

```sh
make dev-web
```

Open <http://127.0.0.1:5173>. Vite reloads Svelte and CSS and proxies requests to the existing backend at `127.0.0.1:8080`. **Check which database that backend uses before signing in or writing data.** The server binds to loopback. Forward 5173 over SSH for remote work. Dependencies persist in a Docker volume.

Build and deploy after iteration. BuildKit reuses Go modules and compilation results across builds. Changes to embedded assets only rebuild affected packages. The cache adds no runtime memory overhead.

## Tests

```sh
make check       # gofmt and go vet
make test        # frontend and Go tests
make e2e         # browser walkthrough
make help        # available targets
```

- **Go integration tests** in `internal/**/_test.go` call HTTP handlers backed by real PostgreSQL. **These tests clear the target database’s public schema.** Only set `TEST_DATABASE_URL` to a disposable instance. Without it the database tests skip. `make test-go` creates `fansbbs-test-pg` on 55432. Run `make test-db-stop` afterward. Tests fake embeddings. Set `TEST_REDIS_URL` for Redis coverage, or `TEST_S3_ENDPOINT`, `TEST_S3_ACCESS_KEY` and `TEST_S3_SECRET_KEY` for storage tests such as SeaweedFS running `server -s3`.
- **Frontend tests** in `web/src/**/*.test.js` use Vitest and jsdom to cover Markdown sanitization, routing, the API client, login, feeds and controls. Run `make test-web`.
- **Browser tests** in `e2e/` use Playwright with a temporary site and database. Install Chromium once with `cd e2e && pnpm install && pnpm exec playwright-core install chromium`. From the root run `E2E_QUICK=1 make e2e`, `E2E_SMOKE=1 make e2e` or the full walkthrough. It checks console errors and cleans up unless you use `KEEP=1 make e2e`. Run one walkthrough at a time per Docker environment.

## Load testing

`bench/run.sh` seeds 2,000 users, 12 forums, 20,000 posts, 100,000 replies and 120,000 likes in a disposable database. It disables rate limiting and uses `bench/loadtest` to report throughput and latency percentiles for reads. The load generator shares the server host. Use the results for before-and-after comparisons.

```sh
./bench/run.sh
INSTANCES=3 REDIS=1 ./bench/run.sh
C=128 D=20s ./bench/run.sh
```

## Source map

| Path | Responsibility |
| --- | --- |
| `cmd/fansbbs` | Entry point and commands such as `set-role`, `verify-email`, `restore` and `move-uploads` |
| `internal/api` | HTTP resources, MCP, events, webhooks, audits, authentication, limits and static assets |
| `internal/mail` | SMTP queue |
| `internal/cache` | Redis or in-process rate limits, versions and caches |
| `internal/blob` | S3-compatible storage |
| `internal/kb` | Chunking, tokenization, embeddings, indexing and hybrid search |
| `internal/store` | PostgreSQL access by resource and embedded migrations |
| `web/src` | State and clients in `lib/`, Svelte UI in `components/` |
| `e2e`, `bench` | Browser walkthrough, SQL fixtures and benchmarks |

## Components and bundle size

Use native HTML and Svelte with shared theme tokens, interaction states and accessibility conventions inspired by Astryx. Import components directly.

- Use `.btn`, `.icon-btn` and `.input`. Give icon buttons accessible names and set `type="button"` for non-submit actions.
- `Tabs.svelte` uses a thin underline, one tab stop, arrows, Home/End and disabled states. Supply stable `value` and `label`, optional `count` and `panelId`. Associate retained panels with their tabs via `tabpanel`. Use links for routes.
- `Select.svelte` uses listbox/option for choices and menu/menuitem in `action` mode. It handles disabled items, arrows, Escape, focus restoration and global listeners while open.
- Spread the attributes from the `Field.svelte` children snippet onto the native control to preserve `id`, `aria-describedby` and `aria-invalid`.
- `Dialog.svelte` relies on native focus and Escape behavior, honors reduced motion and completes interrupted closes.
- Use `app.css` variables for spacing, height, disabled opacity, shadows and theme colors.

In `web/`, `pnpm build` creates a Vite manifest. `pnpm size` measures raw and gzip JS sizes. Compare builds with `node scripts/bundle-size.mjs /path/to/build` or set `MAX_ENTRY_GZIP_BYTES` in CI. Start clean or pass `--emptyOutDir` to exclude obsolete hashes.

Core includes shared utilities and entry icons. Page-specific icons go into icons-lazy. The rich editor, syntax highlighting and avatar assets load on demand. Check browser requests for route-specific transfers.

| Same-machine production build | Before | After |
| --- | ---: | ---: |
| Static entry JS | 187,539 B | 145,499 B |
| Entry gzip, level 9 | 63,888 B | 55,167 B |
| Entry chunks | 2 | 2 |
| All JS | 1,895,789 B | ~1,898,780 B |
| All chunks | 51 | 53 |

The component changes reduced compressed entry size by about 13.7% while adding about 3 KB (0.16%) across the site, with no new runtime dependencies.
