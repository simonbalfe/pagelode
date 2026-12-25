# Handoff: 2b1 — 1M Scrape Complete & Offline Rule Detection

## Where we are

- **Pass 1 (1,000,000 URLs) is 100 / 100 shards complete** in R2 (`s3://quickenrich-data/runs/1m-20261216/out/shard=00001..00100/`).
  - **642,827 live sites (64.3%)**, **2,286,547 subpages** (~2.9M total pages of markdown + zstd HTML), **281,902 dead (28.2%)**, **36,678 blocked (3.7%)**, **228,500 `render_skipped` (22.9%)**, **28,702 `site_timeout` (2.9%)**, **241,083 in `hard_pool.csv` (24.1%)**.
  - Total Hetzner compute cost for the entire 1M crawl: **~$1.50** ($0 egress to R2). All crawl workers deleted cleanly; `pagelode-quickenrich-shards-1` on `quickenrich-crawler` is stopped.
- **Offline deterministic detection (`shards detect`, 53/65 attributes, $0 LLM)** is actively running on 7 Hetzner EU ARM64 workers (`qe-det-01, 02, 03, 05, 07, 08, 10`, auto-delete on exit) covering 70 of the 100 shards; **7 / 100 shards done** at handoff time and streaming live every 5s to the dashboard (`https://quickenrich-signals.sbmain17.workers.dev/?section=scrapes&view=shards`).
  - **30 shards still need a detect worker** (`31–40`, `51–60`, `81–90`) because Hetzner EU ARM64 temporarily hit stock limits when spawning those 3.

## What shipped today

- **Durable sharded runner & hard-pool** (`9128e1c`, `9cf2078`, `38a64b5`, `ac6beee`, `ba4d9eb`):
  - Crash-safe torn-line resume, parallel Parquet decode + R2 upload (~15s/shard), per-shard `hard_pool.csv`, circuit breakers (`blocked+error >= 80%`, `site_timeout >= 25%`, `dead >= 60%`), `--from`/`--to` range flags, and per-shard R2 done-marker re-check before starting.
  - `#scrape-alerts` (`C0CSZ566CDU`) Slack notifications via `@ohm_bot`.
- **Crawl & detect speedups** (`c7ca37a`, `947288f`, `ba4d9eb`, all 384/384 golden cases pass):
  - Plain direct HTTP switched to Go's standard pooled `net/http.Transport` (HTTP/2 keep-alive); `tls-client` kept for proxied/session fetches only.
  - Detect ~10x faster: cached `assets(page)`, switched `matchSignatures` to `textmatch` multi-literal gating, matched review vendor needles before running `reviewInvite` regex, removed head-of-line blocking in `detect_sites.go`, and capped Wappalyzer to the home page (256 KB body cap).
- **Offline `shards detect` subcommand** (`112b87e`, `c54de4d`, `ba4d9eb`):
  - Downloads each crawled shard's Parquet + split `html/html.tar.part-*` streams, runs `detect.Run` (`--llm=false` by default), streams 5s progress to `ShardLive`, and uploads `attributes/*.parquet`, `evidence/*.parquet`, and `_detect_done.json`.
- **Dashboard (`quickenrich-signals`)** (`14908ee`..`ba4d9eb`):
  - Simplified to 2 tabs (`Scrapes` default + `Accuracy`).
  - Added `ShardLive` Cloudflare Durable Object (`POST /api/shards/ping`, `GET /api/shards/live`), monotonic in-flight site counter, and green **Attributes detected** live progress bar.
- **Reusable Hetzner fleet CLI** (`scripts/hetzner-fleet.sh`):
  - `build`, `crawl`, `detect`, `status`, `stop` with `--without-ipv6` (1 Primary IP per box), ARM64 type fallback (`cax31 -> cax41 -> cax21`), Slack alerts, 5s telemetry, and `trap cleanup EXIT` auto-delete.

## Key learnings to keep

- **Never pool a single `bogdanfinn/tls-client` across hundreds of goroutines** — it deadlocks on `awaiting headers`. Standard Go `net/http.Transport` is fast and safe for plain direct fetches.
- **Always use Hetzner EU ARM64 (`cax31`/`cax41`) with `--without-ipv6`** for multi-VM fan-out ($0 egress to R2 vs ~$0.085/GB on GCP, 6x–10x cheaper compute, and `--without-ipv6` halves Primary IP quota usage).
- **Hetzner quota:** currently `160` Shared vCPUs / `30` Primary IPs (`500` vCPUs / `80` IPs request is in review).
- **Primary store is R2 Parquet + DuckDB**; Postgres on `simon-vps` is only for small dashboard test batches and 200-site accuracy audits (leave Postgres untouched unless retiring `simon-vps`).

## How to redo a 1M / 30M crawl + detect run

```sh
sec run -P quickenrich -e prod -- scripts/hetzner-fleet.sh build
sec run -P quickenrich -e prod -- scripts/hetzner-fleet.sh crawl  --run runs/<name> --workers 10 --from 1 --to 100
sec run -P quickenrich -e prod -- scripts/hetzner-fleet.sh detect --run runs/<name> --workers 10 --from 1 --to 100
scripts/hetzner-fleet.sh status
```

Set `PAGELODE_TELEMETRY_KEY` in the shell (or Infisical) before `crawl`/`detect` so workers stream 5s progress to the dashboard.

## Query the 1M R2 dataset directly in DuckDB

```sh
sec run -P quickenrich -e prod -- sh -c '
duckdb -light-mode -c "
SET enable_progress_bar = false; LOAD httpfs;
CREATE SECRET r2 (TYPE S3, KEY_ID '\''${PAGELODE_R2_ACCESS_KEY_ID}'\'', SECRET '\''${PAGELODE_R2_SECRET_ACCESS_KEY}'\'', ENDPOINT '\''${PAGELODE_R2_ENDPOINT#https://}'\'', REGION '\''auto'\'', URL_STYLE '\''path'\'');
SELECT count(*) AS sites, count(*) FILTER (WHERE is_shopify) AS shopify, count(*) FILTER (WHERE is_saas) AS saas
FROM read_parquet('\''s3://quickenrich-data/runs/1m-20261216/out/shard=*/attributes/*.parquet'\'');
"'
```

## Next steps

1. **Finish the remaining 30 detect shards (`31–40`, `51–60`, `81–90`):** once EU ARM capacity opens (or using `quickenrich-crawler`), run `scripts/hetzner-fleet.sh detect --run runs/1m-20261216 --workers 3 --from 31 --to 90` (auto-skips already-detected shards), and confirm `scripts/hetzner-fleet.sh status` shows 0 leftover boxes.
2. **Tighten 3 small rule edge cases spotted in the 20-site audit:** GoDaddy/Afternic parked pages slipping into `pages_crawled`, `certs.text` matching third-party GDPR mentions (`hitchell.com`), and filtering directory URLs (`connect.data.com/...`) from inputs.
3. **Pass 2 (Hard Pool):** run headless browser (no proxy) on `needs_js` minus `is_placeholder` (~80% of `hard_pool.csv`), and proxy + stealth only on `blocked:*` (~14%).
4. **Cheap batch LLM pass:** run only on live, non-parked sites with usable markdown for the 10 judgment attributes (`business_model`, `company_type`, `icp_*`, `industries_of_customers`, `has_testimonials`).
5. **Optional:** set up Cloudflare Access (email OTP) on `quickenrich-signals.sbmain17.workers.dev` so Simon doesn't need to paste the access key.
