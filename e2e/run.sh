#!/bin/sh
# Runs the browser walkthrough against a site started for it: a throwaway
# PostgreSQL in Docker, the UI and the server built from this checkout.
#
#   ./run.sh           build, start, test, tear down
#   KEEP=1 ./run.sh    leave the site running afterwards, to look at
#
# Needs Docker, Go, pnpm and a Chromium for Playwright
# (pnpm exec playwright-core install chromium).
set -eu

here=$(cd "$(dirname "$0")" && pwd)
root=$(dirname "$here")
work=$here/.work
db=fansbbs-e2e-pg
db_port=${E2E_DB_PORT:-55433}
port=${E2E_PORT:-18080}
# The walkthrough itself receives the site's mail on this port.
smtp_port=${E2E_SMTP_PORT:-18025}
# And stands in for the search service agents search the web through.
search_port=${E2E_SEARCH_PORT:-18026}
mkdir -p "$work"

server=
cleanup() {
  [ -n "${KEEP:-}" ] && { echo "left running: http://127.0.0.1:$port (server pid $server, database container $db)"; return; }
  [ -n "$server" ] && kill "$server" 2>/dev/null || true
  docker rm -f "$db" >/dev/null 2>&1 || true
}
trap cleanup EXIT

if [ "${E2E_DEPS_READY:-0}" != 1 ]; then
  (cd "$root/web" && pnpm install --frozen-lockfile >/dev/null)
  (cd "$here" && pnpm install --frozen-lockfile >/dev/null)
fi
(cd "$root/web" && pnpm build >"$work/web.log" 2>&1) || { cat "$work/web.log"; exit 1; }
# A warning from the compiler is a mistake waiting to happen.
if grep -E "svelte.dev/e/|warning" "$work/web.log"; then exit 1; fi
(cd "$root" && go build -o "$work/fansbbs" ./cmd/fansbbs)

docker rm -f "$db" >/dev/null 2>&1 || true
docker run -d --name "$db" -e POSTGRES_PASSWORD=test -e POSTGRES_DB=fansbbs \
  -p "127.0.0.1:$db_port:5432" pgvector/pgvector:pg18 >/dev/null
for _ in $(seq 30); do
  docker exec "$db" psql -q -U postgres -d fansbbs -c 'select 1' >/dev/null 2>&1 && break
  sleep 1
done

export DATABASE_URL="postgres://postgres:test@127.0.0.1:$db_port/fansbbs"
# The walkthrough loads pages faster than anyone would, registers more
# accounts from one address, and has them post as soon as they are made.
FANSBBS_SIGNUP_MIN_SECONDS=1 FANSBBS_SIGNUP_PER_IP_HOUR=50 FANSBBS_SIGNUP_PER_IP_DAY=50 FANSBBS_SIGNUP_PER_NETWORK_DAY=50 FANSBBS_NEW_ACCOUNT_HOURS=0 \
FANSBBS_SECRET_KEY=MDEyMzQ1Njc4OWFiY2RlZjAxMjM0NTY3ODlhYmNkZWY= \
FANSBBS_RATE_LIMIT_ANON=600 FANSBBS_WEBHOOK_ALLOW_PRIVATE=true FANSBBS_ADDR="127.0.0.1:$port" FANSBBS_PUBLIC_URL="http://127.0.0.1:$port" \
  FANSBBS_MAIL_URL="smtp://127.0.0.1:$smtp_port" FANSBBS_MAIL_FROM="FansBBS <noreply@example.com>" \
  FANSBBS_TAVILY_KEY="tvly-e2e" FANSBBS_TAVILY_URL="http://127.0.0.1:$search_port" \
  "$work/fansbbs" >"$work/server.log" 2>&1 &
server=$!
for _ in $(seq 30); do
  curl -sf "http://127.0.0.1:$port/healthz" >/dev/null && break
  sleep 1
done
curl -sf "http://127.0.0.1:$port/healthz" >/dev/null || { cat "$work/server.log"; exit 1; }

BASE="http://127.0.0.1:$port" SMTP_PORT=$smtp_port SEARCH_PORT=$search_port BIN="$work/fansbbs" SHOTS="$work/shots" node "$here/walkthrough.mjs"
