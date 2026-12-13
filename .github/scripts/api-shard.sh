#!/usr/bin/env bash
set -euo pipefail
shard=$1
total=$2
: "${TEST_DATABASE_URL:?requires an isolated test database}"
# Enumerate the compiled test binary so new tests automatically enter one shard.
binary="$RUNNER_TEMP/api.test"
go test -c -o "$binary" ./internal/api
pattern=$("$binary" -test.list '^(Test|Example|Fuzz)' |
  LC_ALL=C sort | awk -v shard="$shard" -v total="$total" '
    (NR-1) % total == shard { print }
  ' | paste -sd '|')
[[ -n "$pattern" ]] || exit 1
cd internal/api
"$binary" -test.run "^($pattern)$" -test.timeout 10m
