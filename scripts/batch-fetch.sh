#!/usr/bin/env bash
set -euo pipefail

id="${1:?usage: scripts/batch-fetch.sh BATCH_ID}"
[[ "$id" =~ ^[0-9A-Za-z-]+$ ]] || { echo "bad batch id $id" >&2; exit 1; }
: "${PAGELODE_R2_ENDPOINT:?run with sec run -P quickenrich}"
root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
dir="$root/data/batches/$id"
bucket="s3://${PAGELODE_R2_BUCKET:-quickenrich-data}/batches/$id"
export AWS_ACCESS_KEY_ID="$PAGELODE_R2_ACCESS_KEY_ID" AWS_SECRET_ACCESS_KEY="$PAGELODE_R2_SECRET_ACCESS_KEY"
s3=(aws s3 cp --endpoint-url "$PAGELODE_R2_ENDPOINT" --region auto --only-show-errors)

mkdir -p "$dir/crawl" "$dir/detect"
"${s3[@]}" "$bucket/batch.json" "$dir/batch.json"
"${s3[@]}" "$bucket/crawl/sites.jsonl.zst" - | zstd -q -d > "$dir/crawl/sites.jsonl"
for table in sites crawled_company_attributes crawled_company_attribute_evidence; do
  "${s3[@]}" "$bucket/detect/$table.jsonl.zst" - | zstd -q -d > "$dir/detect/$table.jsonl"
done
echo "fetched $dir"
