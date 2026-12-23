#!/usr/bin/env bash
set -euo pipefail

BIN_KEY="${PAGELODE_FLEET_BIN_KEY:-bin/pagelode-linux-arm64}"
HCLOUD_CONFIG="${HOME}/.config/hcloud/cli.toml"
WORKER_LABEL="${PAGELODE_FLEET_LABEL:-role=pagelode-worker}"
SSH_KEY_NAME="${PAGELODE_FLEET_SSH_KEY:-default}"

usage() {
  cat >&2 <<'EOF'
Usage:
  scripts/hetzner-fleet.sh build
  scripts/hetzner-fleet.sh launch --workers <N> [--prefix pagelode-arm] [--http-workers 500] [--browser-workers 0] [--page-timeout 15s]
  scripts/hetzner-fleet.sh status
  scripts/hetzner-fleet.sh stop
EOF
  exit 2
}

require_env() {
  for var in "$@"; do
    if [ -z "${!var:-}" ]; then
      echo "missing required env: $var" >&2
      exit 1
    fi
  done
}

hetzner_token() {
  if [ -n "${HCLOUD_TOKEN:-}" ]; then
    printf "%s" "$HCLOUD_TOKEN"
    return
  fi
  if [ -f "$HCLOUD_CONFIG" ]; then
    awk -F'"' '/token = / {print $2; exit}' "$HCLOUD_CONFIG"
  fi
}

fleet_s3() {
  AWS_DEFAULT_REGION="${PAGELODE_FLEET_S3_REGION:-auto}" \
  AWS_ACCESS_KEY_ID="$PAGELODE_FLEET_S3_ACCESS_KEY_ID" \
  AWS_SECRET_ACCESS_KEY="$PAGELODE_FLEET_S3_SECRET_ACCESS_KEY" \
  aws --endpoint-url "$PAGELODE_FLEET_S3_ENDPOINT" "$@"
}

cmd_build() {
  require_env PAGELODE_FLEET_S3_ENDPOINT PAGELODE_FLEET_S3_BUCKET PAGELODE_FLEET_S3_ACCESS_KEY_ID PAGELODE_FLEET_S3_SECRET_ACCESS_KEY
  local tmp
  tmp=$(mktemp)
  trap 'rm -f "${tmp:-}"' EXIT
  GOOS=linux GOARCH=arm64 CGO_ENABLED=0 go build -trimpath -ldflags='-s -w' -o "$tmp" ./cmd/pagelode
  fleet_s3 s3 cp "$tmp" "s3://${PAGELODE_FLEET_S3_BUCKET}/${BIN_KEY}"
  echo "uploaded s3://${PAGELODE_FLEET_S3_BUCKET}/${BIN_KEY}"
}

cmd_status() {
  hcloud server list -l "$WORKER_LABEL" -o columns=name,type,status,location,ipv4,age
}

cmd_stop() {
  for name in $(hcloud server list -l "$WORKER_LABEL" -o noheader -o columns=name); do
    hcloud server delete "$name" >/dev/null &
    echo "deleting $name ($WORKER_LABEL)"
  done
  wait
}

spawn_worker() {
  local name="$1" userdata="$2"
  shift 2
  for spec in "$@"; do
    local stype="${spec%%:*}"
    local loc="${spec##*:}"
    if hcloud server create \
      --name "$name" \
      --type "$stype" \
      --image ubuntu-24.04 \
      --location "$loc" \
      --without-ipv6 \
      --ssh-key "$SSH_KEY_NAME" \
      --label "$WORKER_LABEL" \
      --user-data-from-file "$userdata" >/dev/null 2>&1; then
      echo "created $name ($stype, $loc)"
      return 0
    fi
  done
  echo "failed $name (no ARM64 capacity)" >&2
  return 1
}

cmd_launch() {
  local workers=4 prefix="pagelode-arm" http_workers=500 browser_workers=0 page_timeout="15s"
  while [ $# -gt 0 ]; do
    case "$1" in
      --workers) workers="$2"; shift 2 ;;
      --prefix) prefix="$2"; shift 2 ;;
      --http-workers) http_workers="$2"; shift 2 ;;
      --browser-workers) browser_workers="$2"; shift 2 ;;
      --page-timeout) page_timeout="$2"; shift 2 ;;
      *) usage ;;
    esac
  done
  require_env PAGELODE_DATABASE_URL PAGELODE_FLEET_S3_ENDPOINT PAGELODE_FLEET_S3_BUCKET PAGELODE_FLEET_S3_ACCESS_KEY_ID PAGELODE_FLEET_S3_SECRET_ACCESS_KEY

  local htoken
  htoken=$(hetzner_token)
  if [ -z "$htoken" ]; then
    echo "missing Hetzner token in HCLOUD_TOKEN or $HCLOUD_CONFIG" >&2
    exit 1
  fi
  local bin_url
  bin_url=$(fleet_s3 s3 presign "s3://${PAGELODE_FLEET_S3_BUCKET}/${BIN_KEY}" --expires-in 10800)

  local tmp
  tmp=$(mktemp -d)
  trap 'rm -rf "${tmp:-}"' EXIT

  local i=0
  while [ "$i" -lt "$workers" ]; do
    i=$((i + 1))
    local name
    name=$(printf "%s-%02d" "$prefix" "$i")
    cat > "$tmp/${name}.sh" <<EOF
#!/bin/bash
set -u
cleanup() {
  ID=\$(curl -s http://169.254.169.254/hetzner/v1/metadata/instance-id)
  if [ -n "\$ID" ]; then
    curl -s -X DELETE -H "Authorization: Bearer ${htoken}" "https://api.hetzner.cloud/v1/servers/\${ID}" || true
  fi
}
trap cleanup EXIT
ulimit -n 65536
curl -fsSL "${bin_url}" -o /usr/local/bin/pagelode
chmod +x /usr/local/bin/pagelode
export GOGC="${PAGELODE_GOGC:-50}"
export GOMEMLIMIT="${PAGELODE_GOMEMLIMIT:-10GiB}"
export PAGELODE_DATABASE_URL="${PAGELODE_DATABASE_URL}"
export PAGELODE_PROXY_URL="${PAGELODE_PROXY_URL:-}"
export PAGELODE_BROWSER_URL="${PAGELODE_BROWSER_URL:-http://127.0.0.1:8090}"
export PAGELODE_BROWSER_TOKEN="${PAGELODE_BROWSER_TOKEN:-}"
export PAGELODE_DNS_CONCURRENCY="${PAGELODE_DNS_CONCURRENCY:-128}"
/usr/local/bin/pagelode extract batch run \
  --until-empty \
  --circuit-breaker \
  --http-workers "${http_workers}" \
  --browser-workers "${browser_workers}" \
  --page-timeout "${page_timeout}" \
  --out /tmp/pagelode-pages \
  --hard-pool /tmp/pagelode-hard-pool.jsonl >/var/log/pagelode-worker.log 2>&1
EOF
    spawn_worker "$name" "$tmp/${name}.sh" \
      cax31:hel1 cax31:nbg1 cax31:fsn1 \
      cax41:hel1 cax41:nbg1 cax41:fsn1 \
      cax21:hel1 cax21:nbg1 cax21:fsn1 &
  done
  wait
  cmd_status
}

[ $# -ge 1 ] || usage
cmd="$1"
shift
case "$cmd" in
  build) cmd_build ;;
  launch) cmd_launch "$@" ;;
  status) cmd_status ;;
  stop) cmd_stop ;;
  *) usage ;;
esac
