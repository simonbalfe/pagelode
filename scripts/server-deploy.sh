#!/usr/bin/env bash
set -euo pipefail

app_dir=${PAGELODE_DEPLOY_DIR:-/opt/pagelode-quickenrich}
compose_file=compose.server.yaml
tag=${SSH_ORIGINAL_COMMAND:-${1:-}}

if [[ ! $tag =~ ^[0-9a-f]{40}$ ]]; then
  echo "usage: server-deploy.sh <commit sha>; stdin: registry token line, then $compose_file" >&2
  exit 2
fi

cd "$app_dir"

read -r registry_token
cat >"$compose_file.new"
docker compose -f "$compose_file.new" config --quiet
mv "$compose_file.new" "$compose_file"

grep -v '^IMAGE_TAG=' .env >.env.new || true
echo "IMAGE_TAG=$tag" >>.env.new
chmod 600 .env.new
mv .env.new .env

docker_config=$(mktemp -d)
trap 'rm -rf "$docker_config"' EXIT
export DOCKER_CONFIG=$docker_config
echo "$registry_token" | docker login ghcr.io -u deploy --password-stdin >/dev/null

docker compose -f "$compose_file" pull browser api
docker compose -f "$compose_file" up -d --remove-orphans browser api dozzle
docker image prune -af --filter label=org.opencontainers.image.source=https://github.com/simonbalfe/pagelode-quickenrich >/dev/null

bind_address=$(grep -E '^BIND_ADDRESS=' .env | tail -1 | cut -d= -f2- | tr -d "'\"")
for _ in $(seq 1 30); do
  if curl -fsS "http://${bind_address:-127.0.0.1}:8095/healthz"; then
    echo
    exit 0
  fi
  sleep 2
done
echo "api did not become healthy" >&2
docker compose -f "$compose_file" logs --tail 50 api >&2
exit 1
