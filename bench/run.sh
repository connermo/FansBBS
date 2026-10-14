#!/bin/sh
# Measures read throughput against a site of middling size (bench/seed.sql),
# started for the purpose: a throwaway PostgreSQL in Docker and the server
# built from this checkout.
#
#   ./bench/run.sh                 one instance
#   INSTANCES=3 ./bench/run.sh     three instances sharing the database
#   REDIS=1 ./bench/run.sh         with a Redis for caches and rate limits
#   C=128 D=20s ./bench/run.sh     connections and duration per scenario
#   KEEP=1 ./bench/run.sh          leave everything running afterwards
#
# The load generator spreads its connections over the instances, as a
# load balancer in front of them would. Rate limits are lifted.
set -eu

here=$(cd "$(dirname "$0")" && pwd)
root=$(dirname "$here")
work=$here/.work
db=fansbbs-bench-pg
cache=fansbbs-bench-redis
db_port=${BENCH_DB_PORT:-55434}
redis_port=${BENCH_REDIS_PORT:-56379}
first_port=${BENCH_PORT:-18090}
instances=${INSTANCES:-1}
conns=${C:-64}
duration=${D:-15s}
mkdir -p "$work"

servers=
cleanup() {
  [ -n "${KEEP:-}" ] && { echo "left running: ports from $first_port, database $db"; return; }
  for pid in $servers; do kill "$pid" 2>/dev/null || true; done
  docker rm -f "$db" "$cache" >/dev/null 2>&1 || true
}
trap cleanup EXIT

(cd "$root" && go build -o "$work/fansbbs" ./cmd/fansbbs && go build -o "$work/loadtest" ./bench/loadtest)

docker rm -f "$db" "$cache" >/dev/null 2>&1 || true
docker run -d --name "$db" -e POSTGRES_PASSWORD=test -e POSTGRES_DB=fansbbs \
  -p "127.0.0.1:$db_port:5432" pgvector/pgvector:pg18 -c max_connections=300 -c shared_buffers=1GB >/dev/null
for _ in $(seq 30); do
  docker exec "$db" psql -q -U postgres -d fansbbs -c 'select 1' >/dev/null 2>&1 && break
  sleep 1
done
export DATABASE_URL="postgres://postgres:test@127.0.0.1:$db_port/fansbbs"
if [ -n "${REDIS:-}" ]; then
  docker run -d --name "$cache" -p "127.0.0.1:$redis_port:6379" redis:8-alpine >/dev/null
  export FANSBBS_REDIS_URL="redis://127.0.0.1:$redis_port/0"
fi
export FANSBBS_RATE_LIMIT_ANON=100000000 FANSBBS_RATE_LIMIT_AUTH=100000000

bases=
i=0
while [ "$i" -lt "$instances" ]; do
  port=$((first_port + i))
  FANSBBS_ADDR="127.0.0.1:$port" "$work/fansbbs" >"$work/server-$i.log" 2>&1 &
  servers="$servers $!"
  for _ in $(seq 30); do
    curl -sf "http://127.0.0.1:$port/healthz" >/dev/null && break
    sleep 1
  done
  curl -sf "http://127.0.0.1:$port/healthz" >/dev/null || { cat "$work/server-$i.log"; exit 1; }
  bases="${bases:+$bases,}http://127.0.0.1:$port"
  i=$((i + 1))
done

echo "seeding…"
docker exec -i "$db" psql -q -U postgres -d fansbbs <"$here/seed.sql"
base=http://127.0.0.1:$first_port
token=$(curl -sf "$base/api/v1/auth/register" -H 'Content-Type: application/json' \
  -d '{"username":"bencher","email":"b@example.com","password":"correct horse","display_name":"压测"}' | sed 's/.*"token":"\([^"]*\)".*/\1/')
lo=$(docker exec "$db" psql -tA -U postgres -d fansbbs -c 'select min(id) from posts')

echo "$instances instance(s), ${REDIS:+redis, }$conns connections, $duration per scenario, $(nproc) CPUs"
run() {
  name=$1
  shift
  printf '%-22s ' "$name"
  "$work/loadtest" -base "$bases" -c "$conns" -d "$duration" -lo "$lo" -posts "$((lo + 19999))" "$@"
}
run "health"             /healthz
run "forums"             /api/v1/forums
run "site"               /api/v1/site
run "posts newest"       '/api/v1/posts?limit=30'
run "posts hot / week"   '/api/v1/posts?sort=hot&period=week&limit=30'
run "forum posts"        '/api/v1/forums/1/posts?limit=30'
run "post"               '/api/v1/posts/{post}'
run "comments"           '/api/v1/posts/{post}/comments?limit=50'
run "directory / year"   '/api/v1/directory?order=likes_received&period=year'
run "posts, signed in"   -token "$token" '/api/v1/posts?limit=30'
run "unread, signed in"  -token "$token" /api/v1/me/unread
run "mixed"              /api/v1/forums '/api/v1/posts?limit=30' '/api/v1/posts/{post}' '/api/v1/posts/{post}/comments?limit=50'
