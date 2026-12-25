# 2b1 Shard runner and 1M crawl benchmark

Status: In progress. For: Phase 2. Parity: none yet (C13 and C14 land in 2b2 to 2d).

## Goal

Learn how fast one box crawls at prod settings, and what a 1M list looks like (live, dead, parked, blocked), before paying for the cloud. The runner built here is what each Cloud Batch task runs in 2b2.

## Scope

| Piece | What it does | Code |
| --- | --- | --- |
| Split | `shards split --input F --run P` shuffles a CSV (local path or `r2:<key>`) into 10k shards at `P/shards/shard-NNNNN.csv`; refuses a run that already has shards | `internal/shard/split.go` |
| Run | `shards run --run P` crawls each shard without a done marker, in order: crawl only, no detect, crawl settings from the environment. The next shard crawls while the last uploads; at most two on disk | `internal/shard/run.go` |
| Upload | Crawl tables as Parquet and HTML as 250 MB tar parts to `P/out/shard=NNNNN/`, then `_done.json` with timings and counts, then the local shard is deleted | `internal/shard/run.go`, `archive.UploadCrawl` |
| Resume | Done shards are skipped; a half-crawled shard resumes from its local JSONL; a crawled shard whose upload failed is re-uploaded; an upload retries 5 times | `internal/shard/run.go` |
| Summary | `shards summary --run P [--boxes N]`: sites, elapsed hours, sites per second, hours per 1M, 30M on 1 and N boxes, status and dead reason mix, disk per 10k | `internal/shard/summary.go` |
| Box service | `shards` in `compose.server.yaml`, profile `shards`, `restart: unless-stopped`, `--hold`; proxy and Meta ad library forced off, RDAP and Wayback on | `compose.server.yaml` |

## Decisions

- A Go subcommand, not a script: it reuses `pipeline.CrawlSites` with its resume, and `internal/archive`'s R2 client and upload, and it is the one binary already in the image that 2b2's Batch tasks will run.
- Shards crawl to JSONL locally and convert to Parquet on upload. Parquet holds a part in memory until `PAGELODE_PARQUET_BATCH` sites, so a kill mid-shard would lose the whole shard; JSONL is flushed per site. R2 still gets Parquet, one file per table per shard.
- Output prefix `shard=NNNNN` is a hive partition, the shape [cloud research](../../research/RESEARCH_CLOUD.md) plans for BigQuery external tables.

## Out of scope

- Detect and the LLM pass: a later run of `detect --in` per shard.
- Loading into Postgres or BigQuery; the cloud job (2b2).
- Starting the 1M run: it waits for QuickEnrich's `all_company_crawl` list; the master starts it.

## Operator surface

- CLI: `shards split`, `shards run`, `shards summary` ([GUIDE_REPO_COMMANDS](../../guides/GUIDE_REPO_COMMANDS.md#shard-runs)).
- Box: `PAGELODE_SHARD_RUN=<prefix>` in `.env`, then `docker compose -f compose.server.yaml --profile shards up -d shards` ([GUIDE_DEPLOYMENT](../../guides/GUIDE_DEPLOYMENT.md#shard-runner)).
- API and dashboard: none; the summary command is the report.

## Cost

- No LLM, no proxy, no new cloud resource: the crawler box already runs. R2 storage for a 1M run, about 0.2 to 0.4 TB of HTML at about $15 per TB a month.

## Invariants the tests hold

- Every input site lands in exactly one shard, shuffled; a second split into the same run fails (`TestSplitShufflesEverySiteIntoShards`).
- A shard with a done marker is never crawled again, and its local leftovers are removed (`TestPendingSkipsDoneShardsAndClearsTheirLocalFiles`).
- The done marker is written after the tables and HTML, stale objects under the shard prefix are removed, and local files go only after the marker (`TestUploadWritesTablesHTMLAndMarkerThenCleansUp`).

## Exit checklist

- [x] `shards split`, `run`, `summary` and the `shards` compose service
- [x] `make check` green, pushed to `main` (7c38844)
- [x] On the box: one 10k shard from `data/samples/url_sample.csv` (run `bench/sample-10k-20261130`, kept in R2) crawled, uploaded, marked and cleaned up: 7.0 sites per second while crawling, 24 minutes of crawl plus 93 s of upload, 1.3 GB in R2
- [x] On the box: SIGKILLed at 3,094 sites; Docker restarted it in 2 s and it resumed from 3,092 saved sites
- [x] Deploys leave the runner running: `up -d --remove-orphans browser api dozzle` keeps the `shards` container
- [x] Docs: GUIDE_REPO_COMMANDS, GUIDE_DEPLOYMENT, GUIDE_DATA_OUTPUT, the phase README
- [ ] The 1M run, started by the master once the list arrives

## Already shipped

- Torn-line crash resume and site-row-last writes (`internal/store/`); parallel Parquet decode and HTML upload (`internal/archive/`); single-column `"url"`/`"domain"` CSV header fix (`internal/pipeline/inputs.go`); unattempted target recording on `site_timeout` (`internal/crawl/pages.go`); per-shard `hard_pool.csv`, 60 s R2 heartbeat, 80% error-rate circuit breaker, Slack webhook alerts (`PAGELODE_SLACK_WEBHOOK_URL`), and Docker log rotation (`internal/shard/`, `compose.server.yaml`).

## Notes from the build

- The 10k shard was browser-bound: the browser service used about 11 of 16 cores, the runner about 4.
- 51% of the 10k sites hit `site_timeout` (90 s) at 480 sites in flight; worth a look before the 1M, since it may cap pages per site.
- A hard kill loses up to 30 s of the counted crawl time (state is saved every 30 s) and the sites in flight, which are crawled again.
