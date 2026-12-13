#!/usr/bin/env bash
set -euo pipefail
# Only accept a successful push run of this repository's master workflow.
[[ "$GITHUB_REF_NAME" =~ ^v[0-9]+\.[0-9]+\.[0-9]+([.-][A-Za-z0-9.-]+)?$ ]]
git merge-base --is-ancestor "$GITHUB_SHA" origin/master
runs=$(gh api "repos/$GITHUB_REPOSITORY/actions/workflows/candidate.yml/runs?branch=master&event=push&head_sha=$GITHUB_SHA&per_page=1")
id=$(jq -r '.workflow_runs[0].id // empty' <<< "$runs")
[[ -n "$id" ]] || exit 0
# A tag often follows the changelog merge by seconds.
for attempt in {1..40}; do
  run=$(gh api "repos/$GITHUB_REPOSITORY/actions/runs/$id")
  [[ $(jq -r .status <<< "$run") != completed ]] || break
  sleep 15
done
jq -e '.conclusion == "success" and .event == "push" and .head_branch == "master"
  and .head_sha == env.GITHUB_SHA and .path == ".github/workflows/candidate.yml"' <<< "$run" >/dev/null || exit 0
dir=$(mktemp -d)
if ! gh run download "$id" --name verified-candidate --dir "$dir"; then
  echo "Candidate record unavailable, building from the release tag."
  exit 0
fi
digest=$(jq -er 'select(.sha == env.GITHUB_SHA and .version == env.GITHUB_REF_NAME) | .digest' "$dir/candidate.json") || exit 0
[[ "$digest" =~ ^sha256:[0-9a-f]{64}$ ]]
echo "digest=$digest" >> "$GITHUB_OUTPUT"
