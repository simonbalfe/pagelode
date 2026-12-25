# Crawl and detect output is JSONL or Parquet files plus zstd HTML, not a database

Status: Accepted

Date: 2026-10-28.

## Context

* **The spec asks for files**: spec 2.5 wants Parquet per about 10k sites, HTML in object storage and a warehouse on top.
* **Detection re-runs**: rules and prompts change often, so detect must re-read a saved crawl without re-crawling.
* **PageLode had moved to Postgres**: its batch ran on a River queue with sqlc tables, built for a shared job queue, not for 30M rows of output.

## Decision

* **Each run writes tables to a directory**: `sites`, `crawl_pages`, `crawl_links`, `known_files`, then the attribute and evidence tables, as JSONL (default) or zstd Parquet (`--format parquet`), plus zstd HTML in `html/`.
* **Postgres holds only what people look at**: signals, audits and saved batches ([0015](0015-postgres-replaces-d1.md)); raw crawls go to R2 as Parquet.
* **DuckDB locally, BigQuery in the cloud**: both read the files in place.

## Consequences

* A crawl resumes from its own files; no database is needed to run.
* The 30M plan needs no Go changes: one Batch task writes one shard directory to Cloud Storage ([RESEARCH_CLOUD](../research/RESEARCH_CLOUD.md)).
* Queries across runs need a loader (`make load-duckdb`, `convert`).

## Options considered

* **PageLode's Postgres and River**: rejected for output; dropped in the fork.
* **Files** (chosen).

## Evidence

* `10d2a76` JSONL and zstd HTML storage with resume (2026-10-28).
* `da8cce6` Parquet output (2026-10-28); `3cbafcc`, `4137d93` DuckDB loader (2026-10-30, 2026-10-31).
* `5ed5b55` PageLode's move to Postgres and River (2026-10-21), not carried over.
