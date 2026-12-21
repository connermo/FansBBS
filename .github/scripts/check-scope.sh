#!/usr/bin/env bash
set -euo pipefail
backend=false
browser=false
web=false
image=false
full_suite() { backend=true; browser=true; web=true; image=true; }

# Compare both sides of renames. Missing history must never silently skip a job.
if [[ -n ${BASE_SHA:-} ]] && git diff --no-renames --name-only -z "$BASE_SHA" HEAD > "$RUNNER_TEMP/changes"; then
  while IFS= read -r -d '' file; do
    case "$file" in
      docs/*|AGENTS.md|README.md|README.en.md|CHANGELOG.md|CONTRIBUTING.md|CODE_OF_CONDUCT.md|SECURITY.md) ;;
      Dockerfile|.dockerignore) image=true ;;
      web/src/lib/emojipack.js|web/public/dsd/*) web=true; browser=true; image=true ;;
      web/src/*|web/public/*|web/index.html) web=true; browser=true ;;
      go.mod|go.sum|web/embed.go|internal/scriptrunner/third_party/*) backend=true; browser=true; image=true ;;
      internal/*|cmd/*|bench/*) backend=true; browser=true ;;
      web/*) web=true; browser=true; image=true ;;
      e2e/*) browser=true ;;
      *) full_suite ;;
    esac
  done < "$RUNNER_TEMP/changes"
else
  full_suite
fi
printf 'backend=%s\nbrowser=%s\nweb=%s\nimage=%s\n' "$backend" "$browser" "$web" "$image"
