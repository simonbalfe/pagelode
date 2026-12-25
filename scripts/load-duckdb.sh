#!/usr/bin/env bash
set -euo pipefail

out=${1:?usage: load-duckdb.sh <out-dir> [db-file]}
out=$(cd "$out" && pwd)
db=${2:-$out/quickenrich.duckdb}

table() {
  local name=$1 path=$2
  if [ -f "$out/$path.jsonl" ]; then
    echo "CREATE TABLE $name AS SELECT * FROM read_json_auto('$out/$path.jsonl', format = 'newline_delimited', sample_size = -1, ignore_errors = true);"
  elif [ -d "$out/$path" ]; then
    echo "CREATE TABLE $name AS SELECT * FROM read_parquet('$out/$path/*.parquet');"
  fi
}

rm -f "$db" "$db.wal"

{
  table sites crawl/sites
  table crawl_pages crawl/crawl_pages
  table crawl_links crawl/crawl_links
  table known_files crawl/known_files
  table crawled_company_attributes detect/crawled_company_attributes
  table crawled_company_attribute_evidence detect/crawled_company_attribute_evidence
  if [ -f "$out/input.csv" ]; then
    echo "CREATE TABLE input AS SELECT * FROM read_csv('$out/input.csv', header = true, all_varchar = true);"
  fi
  if [ -d "$out/crawl/html" ]; then
    echo "CREATE TABLE crawl_html AS SELECT replace(filename, '$out/crawl/html/', '') AS html_path, content AS html_zst FROM read_blob('$out/crawl/html/**/*.zst');"
  fi
} | duckdb "$db"

duckdb "$db" -c "SELECT table_name, estimated_size AS rows FROM duckdb_tables() ORDER BY table_name"
