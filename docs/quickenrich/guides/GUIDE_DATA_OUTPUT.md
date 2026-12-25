# Data output

Where run output lives locally, how a batch is saved, and the output file formats. Commands: [GUIDE_REPO_COMMANDS](GUIDE_REPO_COMMANDS.md). Why files, not a database: [0007](../decisions/0007-crawl-output-is-files.md).

## Local data

`data/` (gitignored) holds every transient or downloaded artifact; nothing else in the repo does.

| Path | Contents |
|---|---|
| `data/samples/` | Input samples downloaded from R2 `quickenrich-data` by `make data` (`url_sample.csv`) |
| `data/runs/<name>/` | Ad-hoc `crawl`, `detect` and `run` output, plus `quickenrich.duckdb` from `scripts/load-duckdb.sh` |
| `data/batches/<id>/` | A saved batch pulled back from R2 by `scripts/batch-fetch.sh` for `scripts/batch-report.sh` |
| `data/audits/<run>/` | Audit run directories ([GUIDE_AUDIT](GUIDE_AUDIT.md#run-directory)) |
| `data/shards/<run>/shard-NNNNN/` | A shard in flight for `shards run`: `input.csv`, `state.json` (start, crawl seconds, restarts), `crawl/` as JSONL plus `html/`; deleted once its done marker is in R2 |

- `bin/` holds programs only: the built binaries and `bin/lightpanda` from `make setup`.
- `convert` turns a `data/batches/<id>/crawl` or `detect` directory into Parquet (or back to JSONL).

## Saving a batch

Automatic ([ADR 0021](../decisions/0021-runs-save-themselves-through-r2.md), code `internal/archive`, run by `serve`). Nothing to remember:

1. A batch that finishes `done` is uploaded to R2 by the API that ran it, then gets the marker `_uploaded.json`. A failed upload keeps the files and retries every `PAGELODE_ARCHIVE_INTERVAL` (default 5 minutes) and on restart.
2. The VPS API (the one with `DATABASE_URL`) loads each uploaded batch into Postgres in one transaction, replacing its rows, then writes `_loaded.json`.
3. The server that ran the batch deletes its local copy once `_loaded.json` exists. `failed`, `queued` and `running` batches, and directories without a `batch.json`, are left alone.

| Where | What |
|---|---|
| Postgres ([Database](GUIDE_DEPLOYMENT.md#database)) | `batches` (with `page_type_counts`); `sites` (one row per site, full row in `data`); `signal_values` (one row per site and signal: `value`, `confidence`, `method`, `null_reason`, `evidence` proofs) |
| R2 `quickenrich-data/batches/<id>/` | `batch.json`; crawl tables as Parquet (`sites/`, `crawl_pages/`, `crawl_links/`, `known_files/`); `html/html.tar.part-NNN` in 250 MB parts; `crawl/sites.jsonl.zst` and `detect/*.jsonl.zst`; the markers |

- Re-uploading a batch deletes its R2 prefix first; re-loading replaces its Postgres rows.
- Needs `PAGELODE_R2_ENDPOINT`, `PAGELODE_R2_ACCESS_KEY_ID`, `PAGELODE_R2_SECRET_ACCESS_KEY` on every API server, and `DATABASE_URL` on the VPS only (the crawler box cannot reach Postgres).
- Schema changes still go through `scripts/db-migrate.sh` before the code that reads them.

```sh
sec run -P quickenrich -- scripts/batch-fetch.sh 20261116T215728Z-243c9f1d
scripts/batch-report.sh data/batches/20261116T215728Z-243c9f1d
sec run -P quickenrich -p /postgres -- sh -c 'psql "$DATABASE_URL"'
SELECT signal, COUNT(*) FROM signal_values WHERE value = 'true' GROUP BY 1;
```

## Shard runs

`shards` commands ([GUIDE_REPO_COMMANDS](GUIDE_REPO_COMMANDS.md#shard-runs)) keep a run under one prefix in R2 `quickenrich-data`, such as `bench/1m-a/`. Crawl only: no detect tables. Not loaded into Postgres.

| Where | What |
|---|---|
| `<run>/shards/shard-NNNNN.csv` | Input: `company_id,website`, shuffled, 10k sites each |
| `<run>/out/shard=NNNNN/` | Crawl tables as Parquet (`sites/`, `crawl_pages/`, `crawl_links/`, `known_files/`), `html/html.tar.part-NNN` in 250 MB parts, and `hard_pool.csv` (`company_id,website,reason` for blocked, JS-needed, timed-out and errored sites); `shard=` is a hive partition for BigQuery or DuckDB |
| `<run>/out/shard=NNNNN/_done.json` | Written last: `started_at`, `crawled_at`, `uploaded_at`, `crawl_seconds`, `upload_seconds`, `sites_per_second`, `restarts`, `sites`, `pages_crawled`, `status` and `dead_reasons` counts, `render_skipped`, `site_timeout`, `hard_pool`, `local_bytes`, `html_bytes` |
| `<run>/_heartbeat.json` | Updated every 60 s while a shard crawls: current shard, pending count, restarts, elapsed seconds, `updated_at` |

- A shard without `_done.json` is not finished; a re-upload deletes its `out/` prefix first.

## Files

| File | Grain |
|---|---|
| `crawl/sites.jsonl` | Per site: status, phase 1 flags, counters, next crawl. Debug flags (`redirect_type`, `parked_vendor`, `has_js_rendering`, `has_cloudflare`, `has_antibot_software`, `antibot_vendor`) only here, evidence in `phase1_evidence`. `mail_dns`: MX, root TXT, `_dmarc` TXT (absent if the lookup failed). `registration`: domain, date, source (`rdap` or `wayback`), url (absent if both failed or the site was not live). `ad_libraries`: per library searched, the query, search url, time, result count, matching live ads (id, page name, start date, link, library url) and any error (absent if not searched). `site_timeout: true`: `PAGELODE_SITE_TIMEOUT` hit. `render_skipped: true`: `PAGELODE_RENDER=never` skipped a wanted render. `llm_cost_usd` (the detect copy only): the OpenRouter cost of the site's LLM calls, absent when zero or run through a local CLI |
| `crawl/crawl_pages.jsonl` | Per fetched page. The home row has `redirect_chain` |
| `crawl/crawl_links.jsonl` | Every link (internal, external, sitemap), deduped per site, with page-type matches. Sitemap links have `lastmod` |
| `crawl/known_files.jsonl` | robots.txt (saved, not obeyed), llms.txt, home RSS or Atom feed |
| `crawl/html/<crawl_id>/<company_id>/` | `<page>.html.zst` (rendered DOM if headless), `<page>.raw.html.zst` (plain HTTP, if both), `<page>.variant.N.<label>.html.zst` (pricing toggles) |
| `detect/crawled_company_attributes.jsonl` | One wide row per site, keys from `detect.Attributes` |
| `detect/crawled_company_attribute_evidence.jsonl` | Per site and attribute: confidence, method, proofs (`rule`, `matched`, `source_url`, `source_page_type`, `region`). `null` rows have `null_reason`. Fields: [GUIDE_SIGNALS](GUIDE_SIGNALS.md#evidence) |

- Booleans are tri-state: `false` only if a source page was fetched (`requiredPages`), else `null` ([GUIDE_SIGNALS](GUIDE_SIGNALS.md#true-false-and-null)).
- LLM attributes (`business_model`, `industries_of_customers`, `is_ai_native`, `is_ai_enabled`) are `null` without `--llm`, except `is_ai_native` and `is_ai_enabled`, which are `false` with zero AI keyword hits on Home and Products.
- `industry_labels` is an LLM hint, not a column.

## Parquet

`--format parquet` (or `PAGELODE_FORMAT=parquet`) on `crawl`, `detect` and `run` writes the same tables as zstd Parquet.

- One dir per table, one part per `PAGELODE_PARQUET_BATCH` sites (spec 2.5): `crawl/sites/part-00001.parquet`, then `crawl/crawl_pages/`, `crawl/crawl_links/`, `crawl/known_files/`, `detect/crawled_company_attributes/`, `detect/crawled_company_attribute_evidence/`, `detect/sites/`. Part N holds the same sites in every table.
- JSONL key names. Scalars and timestamps (UTC, microseconds) are typed; lists, maps and nested objects (`page_types`, `response_headers`, `phase1_evidence`, list attributes, `evidence`) are JSON strings.
- HTML stays in `html/`.
- Parts write to `part-N.parquet.tmp`, renamed on batch close or exit (including Ctrl-C). A kill loses only the open batch, which is re-crawled next run.
- `store.Resume` only reads which companies are done; `store.Compact` then compacts parts in place and applies retention; new sites go to the next part.
- `detect` reads either format and writes `--format`.
- One format per dir; mixing fails with the flag to use.

## Batch report

`scripts/batch-report.sh <batch-dir> [detect-dir]` writes three CSVs to `<batch-dir>/report/` from a saved batch (JSONL). Needs the `duckdb` CLI; free, no network.

- `status.csv`: sites per `crawl_status` and the `is_live` proof rule, such as `dead, live.dns_nxdomain`.
- `review.csv`: every site with `customer_names`, `awards`, `has_affiliate_referral_reseller_program` or `integration_names` set, with confidence, method, proof rules and source URL. This is the sheet Simon sends Tom.
- `cost.csv`: sites, live sites, total `llm_cost_usd` and the cost per 10k sites, read from `detect/sites.jsonl`.

## DuckDB

`scripts/load-duckdb.sh <out-dir> [db-file]` (or `make load-duckdb OUT=<out-dir>`) rebuilds a DuckDB file from a run or batch dir (JSONL or Parquet). Default `<out-dir>/quickenrich.duckdb`. Needs the `duckdb` CLI.

- Tables: `sites`, `crawl_pages`, `crawl_links`, `known_files`, `crawled_company_attributes`, `crawled_company_attribute_evidence`, `input` (batch `input.csv`), `crawl_html` (`html_path`, `html_zst`). Missing ones are skipped.
- Run files are the source of truth; rerun after each crawl or detect.

```sh
PAGELODE_FORMAT=parquet bin/pagelode-quickenrich run --input sites.csv --out data/runs/demo
scripts/load-duckdb.sh data/runs/demo
duckdb data/runs/demo/quickenrich.duckdb -c "SELECT website, crawl_status FROM sites"
```

