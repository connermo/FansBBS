#!/usr/bin/env bash
set -euo pipefail
script=$(realpath "$(dirname "$0")/check-scope.sh")
export RUNNER_TEMP
RUNNER_TEMP=$(mktemp -d)
trap 'rm -rf "$RUNNER_TEMP"' EXIT
cd "$RUNNER_TEMP"
git init -q
git config user.email ci@example.invalid
git config user.name CI
git commit -qm base --allow-empty
export BASE_SHA
check() {
  local expected=$1 actual
  shift
  BASE_SHA=$(git rev-parse HEAD)
  for file in "$@"; do
    mkdir -p "$(dirname "$file")"
    echo change >> "$file"
    git add -f "$file"
  done
  git commit -qm test
  actual=$(bash "$script")
  if [[ $actual != "$(printf 'backend=%s\nbrowser=%s\nweb=%s\nimage=%s' $expected)" ]]; then
    echo "Unexpected scope for $*: $actual" >&2
    exit 1
  fi
}
check 'true true false false' internal/api/music.go
check 'false false false false' README.en.md docs/api.md
check 'false true true false' web/src/App.svelte
check 'false true false false' e2e/walkthrough.mjs
check 'false false false true' Dockerfile
check 'true true false true' go.mod
check 'false true true true' web/scripts/build-dsd.sh
check 'false true true true' web/public/dsd/decoder.wasm
check 'true true true false' cmd/fansbbs/main.go web/src/player.js
check 'true true true true' .github/workflows/ci.yml
for base in '' missing; do
  [[ $(BASE_SHA=$base bash "$script" 2>/dev/null) == "$(printf 'backend=true\nbrowser=true\nweb=true\nimage=true')" ]]
done
