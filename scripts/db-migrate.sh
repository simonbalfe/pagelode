#!/usr/bin/env bash
set -euo pipefail

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
database_url="${DATABASE_URL:-$(sec get DATABASE_URL -P quickenrich -p /postgres)}"
psql=(psql "$database_url" --no-psqlrc --quiet -v ON_ERROR_STOP=1)

"${psql[@]}" -c "SET client_min_messages = warning; CREATE TABLE IF NOT EXISTS schema_migrations (name TEXT PRIMARY KEY, applied_at TIMESTAMPTZ NOT NULL DEFAULT now())"
for file in "$root"/dashboard/migrations/*.sql; do
  name="$(basename "$file")"
  applied="$("${psql[@]}" -Atc "SELECT 1 FROM schema_migrations WHERE name = '$name'")"
  [ -z "$applied" ] || continue
  "${psql[@]}" --single-transaction -f "$file" -c "INSERT INTO schema_migrations (name) VALUES ('$name')"
  echo "applied $name"
done
