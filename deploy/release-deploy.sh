#!/usr/bin/env bash
set -euo pipefail
release_tag=${1:?release tag required}
image_digest=${2:?image digest required}
[[ "$release_tag" =~ ^v[0-9]+\.[0-9]+\.[0-9]+([.-][A-Za-z0-9.-]+)?$ ]] || exit 2
[[ "$image_digest" =~ ^sha256:[0-9a-f]{64}$ ]] || exit 2
cd -P /home/connermo/work/fansbbs
exec 9>/home/connermo/fansbbs-release.lock
flock -n 9
registry_config=/home/connermo/.config/fansbbs-release-docker
trap 'rm -f "$registry_config/config.json"; rmdir "$registry_config" 2>/dev/null || true' EXIT
[[ -z $(git status --porcelain) ]] || { echo 'Deployment checkout has local changes; refusing to overwrite them.'; exit 1; }
release_state=/home/connermo/fansbbs-release
overrides=()
manifest=$release_state/compose-overrides
if [[ -e "$manifest" || -L "$manifest" ]]; then
  [[ -f "$manifest" && -s "$manifest" ]] || { echo 'Invalid Compose override list.'; exit 1; }
  while IFS= read -r file || [[ -n "$file" ]]; do
    [[ "$file" == /* && -f "$file" && -r "$file" ]] || { echo 'Invalid or missing Compose override.'; exit 1; }
    overrides+=(-f "$file")
  done < "$manifest"
fi
configure_compose() {
  compose=(docker compose -f docker-compose.yml -f docker-compose.public.yml)
  if [[ -f "$release_state/compose.yml" ]]; then compose+=(-f "$release_state/compose.yml"); fi
  compose+=("${overrides[@]}")
  "${compose[@]}" config -q
}
configure_compose
git fetch /home/connermo/fansbbs-release/source.bundle "refs/tags/$release_tag:refs/tags/$release_tag"
release_commit=$(git rev-parse "$release_tag^{commit}")
git merge-base --is-ancestor HEAD "$release_commit" || { echo 'Release must descend from the deployed source.'; exit 1; }
image="ghcr.io/connermo/fansbbs@$image_digest"
docker --config "$registry_config" pull "$image"
mkdir -p "$release_state" /home/connermo/fansbbs-backups
umask 077
backup_stamp=$(date -u +%Y%m%dT%H%M%SZ)
"${compose[@]}" exec -T db pg_dump -U fansbbs -d fansbbs -Fc </dev/null > "/home/connermo/fansbbs-backups/$backup_stamp-before-$release_tag.dump"
if [[ -f .env ]]; then cp .env "/home/connermo/fansbbs-backups/$backup_stamp.env"; fi
if [[ -f "$release_state/compose.yml" ]]; then cp "$release_state/compose.yml" "$release_state/previous-compose.yml"; fi
git merge --ff-only "$release_commit"
printf 'services:\n  app:\n    image: %s\n' "$image" > "$release_state/compose.yml"
configure_compose
"${compose[@]}" up -d --no-deps --no-build --pull never app proxy https
for attempt in $(seq 1 60); do
  healthy=true
  for container in $("${compose[@]}" ps -q app); do
    [[ $(docker inspect --format '{{.Config.Image}}' "$container") == "$image" ]] || healthy=false
    [[ $(docker inspect --format '{{index .Config.Labels "org.opencontainers.image.revision"}}' "$container") == "$release_commit" ]] || healthy=false
    [[ $(docker inspect --format '{{index .Config.Labels "org.opencontainers.image.version"}}' "$container") == "$release_tag" ]] || healthy=false
    address=$(docker inspect --format '{{range .NetworkSettings.Networks}}{{.IPAddress}}{{end}}' "$container")
    curl -fsS --max-time 3 "http://$address:8080/healthz" >/dev/null 2>&1 || healthy=false
  done
  if [[ $("${compose[@]}" ps -q app | wc -l) -gt 0 ]] && $healthy &&
    curl -fsS --max-time 3 http://127.0.0.1:8080/healthz >/dev/null &&
    curl -fsS --max-time 3 http://127.0.0.1:8080/api/v1/site >/dev/null &&
    curl -fsS --max-time 3 http://127.0.0.1:8080/ >/dev/null; then
    printf '%s %s %s\n' "$release_tag" "$release_commit" "$image" > "$release_state/current"
    echo "Deployed $release_tag ($release_commit)"
    exit 0
  fi
  sleep 2
done
"${compose[@]}" logs --tail=40 app
exit 1
