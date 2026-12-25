#!/usr/bin/env bash
set -euo pipefail

target="${BACKUP_TARGET:?set BACKUP_TARGET}"
keep_days="${BACKUP_KEEP_DAYS:-30}"
hour="${BACKUP_HOUR_UTC:-3}"

backup() {
  local dump key
  dump="$(mktemp)"
  key="$target/$(date -u +%F).dump"
  pg_dump --format=custom --file="$dump"
  rclone copyto "$dump" "$key"
  rm -f "$dump"
  rclone delete --min-age "${keep_days}d" "$target"
  echo "saved $key"
}

seconds_until_next_run() {
  local now next
  now="$(date -u +%s)"
  next="$(date -u -d "today $(printf '%02d' "$hour"):00" +%s)"
  [ "$next" -gt "$now" ] || next=$((next + 86400))
  echo $((next - now))
}

case "${1:-once}" in
  once)
    backup
    ;;
  schedule)
    while true; do
      sleep "$(seconds_until_next_run)"
      bash "$0" once || echo "backup failed" >&2
    done
    ;;
  *)
    echo "usage: scripts/db-backup.sh once|schedule" >&2
    exit 1
    ;;
esac
