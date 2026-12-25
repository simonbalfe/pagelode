#!/usr/bin/env bash
set -euo pipefail

dir="${1:?usage: scripts/batch-report.sh BATCH_DIR [DETECT_DIR]}"
detect="${2:-$dir/detect}"
out="$dir/report"
[ -f "$dir/crawl/sites.jsonl" ] || { echo "no $dir/crawl/sites.jsonl" >&2; exit 1; }
[ -f "$detect/crawled_company_attributes.jsonl" ] || { echo "no $detect/crawled_company_attributes.jsonl" >&2; exit 1; }
mkdir -p "$out"

detect_sites="$detect/sites.jsonl"
cost_source="SELECT NULL::VARCHAR AS company_id, 0.0 AS llm_cost_usd WHERE false"
if [ -s "$detect_sites" ]; then
  cost_source="SELECT json->>'company_id' AS company_id, coalesce((json->>'llm_cost_usd')::DOUBLE, 0) AS llm_cost_usd FROM read_json_objects('$detect_sites')"
fi

duckdb -c "
CREATE TEMP VIEW sites AS
  SELECT * FROM read_json_auto('$dir/crawl/sites.jsonl', union_by_name=true, maximum_object_size=67108864);
CREATE TEMP VIEW proofs AS
  SELECT company_id, attribute AS signal, confidence, method, unnest(evidence) AS proof
  FROM read_json_auto('$detect/crawled_company_attribute_evidence.jsonl', union_by_name=true, maximum_object_size=67108864);
CREATE TEMP VIEW costs AS $cost_source;

COPY (
  WITH reasons AS (
    SELECT crawl_status,
      coalesce((SELECT max(p.rule) FROM (SELECT unnest(e.evidence) AS p FROM (SELECT unnest(phase1_evidence) AS e) WHERE e.attribute = 'is_live')), '') AS reason
    FROM sites
  )
  SELECT crawl_status, reason, count(*) AS sites, round(100.0 * count(*) / sum(count(*)) OVER (), 1) AS percent
  FROM reasons GROUP BY ALL ORDER BY sites DESC
) TO '$out/status.csv' (HEADER);

COPY (
  WITH values AS (
    SELECT json->>'company_id' AS company_id, signal, json->signal AS found
    FROM read_json_objects('$detect/crawled_company_attributes.jsonl'),
      unnest(['customer_names', 'awards', 'has_affiliate_referral_reseller_program', 'integration_names']) AS t(signal)
  )
  SELECT s.website, v.signal, v.found::VARCHAR AS found, p.confidence, p.method,
    string_agg(p.proof.rule || ': ' || p.proof.matched, ' | ') AS proofs,
    min(coalesce(nullif(p.proof.source_url, ''), p.proof.url)) AS source_url
  FROM values v JOIN sites s USING (company_id) LEFT JOIN proofs p USING (company_id, signal)
  WHERE json_type(v.found) <> 'NULL' AND v.found::VARCHAR NOT IN ('false', '[]')
  GROUP BY ALL ORDER BY v.signal, s.website
) TO '$out/review.csv' (HEADER);

COPY (
  SELECT count(*) AS sites,
    count(*) FILTER (WHERE s.is_live) AS live_sites,
    count(c.company_id) FILTER (WHERE c.llm_cost_usd > 0) AS sites_with_llm_cost,
    round(coalesce(sum(c.llm_cost_usd), 0), 4) AS llm_cost_usd,
    round(coalesce(sum(c.llm_cost_usd), 0) * 10000 / count(*), 2) AS llm_cost_per_10k_sites
  FROM sites s LEFT JOIN costs c USING (company_id)
) TO '$out/cost.csv' (HEADER);
"

echo "wrote $out/status.csv, $out/review.csv, $out/cost.csv"
