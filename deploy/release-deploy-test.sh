#!/usr/bin/env bash
# Exercise the deployment entry point in a disposable checkout without a daemon.
set -euo pipefail
root=$(mktemp -d)
trap 'rm -rf "$root"' EXIT
mkdir -p "$root"/{work/fansbbs,fansbbs-release,bin}
sed "s|/home/connermo|$root|g" "$(dirname "$0")/release-deploy.sh" > "$root/deploy.sh"
export PATH="$root/bin:$PATH" LOG="$root/calls"
cat > "$root/bin/docker" <<'MOCK'
#!/usr/bin/env bash
echo "$*" >> "$LOG"
if [[ " $* " == *" up -d "* ]]; then exit 42; fi
MOCK
chmod +x "$root/bin/docker"
cd "$root/work/fansbbs"
git init -q
git -c user.name=test -c user.email=test@example.invalid commit --allow-empty -qm base
git tag v1.0.0
state=$root/fansbbs-release
git bundle create "$state/source.bundle" refs/tags/v1.0.0
run() {
  : > "$LOG"
  local status=0
  bash "$root/deploy.sh" v1.0.0 "sha256:$(printf %064d 1)" || status=$?
  [[ $status == "$1" ]]
}
run 42
grep -q 'compose .* up -d' "$LOG"
touch "$root/proxy override.yml" "$root/storage.yml"
printf '%s\n' "$root/proxy override.yml" "$root/storage.yml" > "$state/compose-overrides"
run 42
for operation in 'exec -T db' 'up -d'; do
  grep -F -- "-f $root/proxy override.yml -f $root/storage.yml $operation" "$LOG" >/dev/null
done
touch local-change
run 1
[[ ! -s $LOG ]]
mv local-change "$root/"
echo "$root/missing.yml" > "$state/compose-overrides"
run 1
[[ ! -s $LOG ]]
