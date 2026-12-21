# Everyday commands. `make help` lists them.

TEST_DB      ?= fansbbs-test-pg
TEST_DB_PORT ?= 55432
TEST_DATABASE_URL ?= postgres://postgres:test@127.0.0.1:$(TEST_DB_PORT)/fansbbs_test

.PHONY: help build web check test test-go test-web test-db test-db-stop e2e

help: ## List the commands
	@grep -E '^[a-z0-9-]+:.*## ' $(MAKEFILE_LIST) | awk -F ':.*## ' '{printf "  %-14s %s\n", $$1, $$2}'

build: web ## Build the server with the web UI inside
	go build ./cmd/fansbbs

web/public/dsd/libav-6.11.9.0.2-dsd.wasm.wasm: web/scripts/build-dsd.sh Dockerfile
	docker buildx build --target dsd --output type=local,dest=web/public/dsd .

web: web/public/dsd/libav-6.11.9.0.2-dsd.wasm.wasm ## Build the web UI into web/dist
	cd web && pnpm install --frozen-lockfile && pnpm build

check: ## Formatting and static checks
	@test -z "$$(gofmt -l .)" || { echo "not gofmt'd:"; gofmt -l .; exit 1; }
	go vet ./...

test: test-web test-go ## All unit and API tests

test-web: ## Web unit tests
	cd web && pnpm install --frozen-lockfile && pnpm test

test-go: test-db ## Go tests, against a throwaway database that they wipe
	TEST_DATABASE_URL=$(TEST_DATABASE_URL) go test ./... -count=1 -p 1

test-db: ## Start the throwaway test database, if it is not running
	@docker inspect $(TEST_DB) >/dev/null 2>&1 || docker run -d --rm --name $(TEST_DB) \
		-e POSTGRES_PASSWORD=test -e POSTGRES_DB=fansbbs_test \
		-p 127.0.0.1:$(TEST_DB_PORT):5432 pgvector/pgvector:pg18 >/dev/null
	@for i in $$(seq 30); do \
		docker exec $(TEST_DB) psql -q -U postgres -d fansbbs_test -c 'select 1' >/dev/null 2>&1 && exit 0; sleep 1; \
	done; echo "test database did not start"; exit 1

test-db-stop: ## Remove the test database
	-docker rm -f $(TEST_DB)

e2e: web/public/dsd/libav-6.11.9.0.2-dsd.wasm.wasm ## Browser walkthrough of the whole site, on its own database
	./e2e/run.sh

.PHONY: dev-web
dev-web: web/public/dsd/libav-6.11.9.0.2-dsd.wasm.wasm ## Frontend hot reload on localhost:5173, API proxied to localhost:8080
	docker run --rm -it --network host -v "$(CURDIR)/web:/web" \
		-v fansbbs_dev_node_modules:/web/node_modules -v fansbbs_dev_pnpm:/root/.local/share/pnpm \
		-w /web node:24-alpine sh -c 'corepack enable && pnpm install --frozen-lockfile && pnpm dev --host 127.0.0.1'
