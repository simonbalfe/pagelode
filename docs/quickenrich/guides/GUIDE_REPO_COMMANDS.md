# Repo commands

Every command, the HTTP API and every setting. Output files: [GUIDE_DATA_OUTPUT](GUIDE_DATA_OUTPUT.md). Deploy: [GUIDE_DEPLOYMENT](GUIDE_DEPLOYMENT.md). How the code works: [GUIDE_PIPELINE](GUIDE_PIPELINE.md).

## Commands

Two binaries, both built by `make build` into `bin/`.

- `bin/pagelode-quickenrich` (`cmd/pagelode-quickenrich`): the crawler and API, the only binary in the production image.
- `bin/quickenrich-audit` (`cmd/quickenrich-audit`): the accuracy audit, never shipped to servers.

```sh
bin/pagelode-quickenrich crawl   --input sites.csv --out data/runs/demo/crawl [--recrawl LIST] [--shuffle] [--seed N] [--format F]
bin/pagelode-quickenrich detect  --in data/runs/demo/crawl --out data/runs/demo/detect [--llm] [--format F]
bin/pagelode-quickenrich convert --in DIR --out DIR [--format parquet|jsonl]
bin/pagelode-quickenrich run     --input sites.csv --out data/runs/demo [--llm] [--recrawl LIST] [--shuffle] [--seed N] [--format F]
bin/pagelode-quickenrich site    [--llm] <domain>
bin/pagelode-quickenrich serve
bin/pagelode-quickenrich batch   submit --input sites.csv [--llm] | list | status ID | results [--table T] ID
bin/pagelode-quickenrich shards  split --input CSV|r2:KEY --run PREFIX [--size N] [--seed N]
bin/pagelode-quickenrich shards  run --run PREFIX [--work DIR] [--shard N] [--hold]
bin/pagelode-quickenrich shards  summary --run PREFIX [--boxes N]
bin/pagelode-quickenrich version

bin/quickenrich-audit run    --crawl DIR --detect DIR --out DIR [--random N] [--flagged N] [--state N] [--max-cost USD] [--keep]
bin/quickenrich-audit verify --crawl DIR [--sample N] [--only SIGNAL] [--rules] [--examples N] [--strict]
bin/quickenrich-audit verify --golden-only
bin/quickenrich-audit score  --run DIR
bin/quickenrich-audit check  --run DIR --detect DIR [--max-drop F] [--strict]
bin/quickenrich-audit save   --run DIR [--keep]
bin/quickenrich-audit restore --run DIR
```

- `convert` copies a crawl or detect directory (JSONL or Parquet) to the other format row for row, copies `html/` unchanged, and refuses a non-empty `--out`. `--format` defaults to `parquet`.
- Audit method and flags: [GUIDE_AUDIT](GUIDE_AUDIT.md).
- Batches and audit runs save themselves to R2 and Postgres when they finish ([GUIDE_DATA_OUTPUT](GUIDE_DATA_OUTPUT.md#saving-a-batch)); `save` is only for a run made before that, or whose upload failed; `restore` pulls a cleaned-up audit run back from R2. `scripts/batch-fetch.sh` needs the AWS CLI and `zstd`. `scripts/batch-fetch.sh ID` pulls a saved batch's tables back from R2 for `scripts/batch-report.sh`.

| Input or flag | Meaning |
|---|---|
| Input file | CSV `company_id,website`, or one website per line |
| `--shuffle` | Random order, spreads shared-host sites |
| `--seed N` | Repeatable `--shuffle` |
| `--recrawl LIST` | Re-crawl sites whose latest row is any of `blocked`, `dead`, `error`, `redirected_unrelated`, `parked`, `render_skipped`, `thin` (live, home only). Replaces earlier rows |
| `--format parquet` | Parquet instead of JSONL ([Parquet](GUIDE_DATA_OUTPUT.md#parquet)) |
| `--llm` | LLM step ([GUIDE_PIPELINE](GUIDE_PIPELINE.md#llm-step)) |

### Shard runs

A crawl-only run of a big list through R2, one 10k shard at a time; used for the 1M benchmark ([2b1 spec](../phases/phase-2/SPEC_PHASE_2B1_SHARD_RUNNER.md)). Needs the `PAGELODE_R2_*` keys. Layout in R2: [GUIDE_DATA_OUTPUT](GUIDE_DATA_OUTPUT.md#shard-runs).

| Command or flag | Meaning |
|---|---|
| `shards split --input F --run P` | Shuffle the CSV (a local path, or `r2:<key>` in `PAGELODE_R2_BUCKET`) and write `P/shards/shard-NNNNN.csv`; refuses a run that already has shards |
| `--size N` | Sites per shard, default `10000` |
| `shards run --run P` | Crawl every shard without a done marker, in order: no detect, crawl settings from the environment. Each shard crawls to JSONL in `--work` (default `data/shards`), uploads as Parquet plus HTML tar parts, writes `_done.json`, then deletes its local files. The next shard crawls while the last uploads, so at most two are on disk |
| `--shard N` | Run only shard N and exit (one Cloud Batch task in 2b2) |
| `--hold` | Stay up after the last shard instead of exiting, so `restart: unless-stopped` does not loop |
| `shards summary --run P` | Totals from every done marker: sites, elapsed hours, sites per second, hours per 1M, 30M on 1 and `--boxes N` (default 10) boxes, status and dead reason mix, disk per 10k |

- Resume: a restart skips shards with a done marker, resumes a half-crawled shard from its local JSONL, and re-uploads a crawled shard whose upload failed. An upload retries 5 times with backoff, then the runner exits and its container restarts.
- Rate: `sites_per_second` in a marker is sites over crawl time summed across restarts; the summary's wall rate is sites over first start to last upload.

### Resume

- The same `--out` resumes `crawl` and `run`; sites with a terminal latest row are skipped.
- Partial-crawl rows are dropped with their HTML.
- `PAGELODE_KEEP_CRAWLS=N` keeps each re-run site's newest N crawl HTML dirs (`html/<crawl_id>/<company_id>/`, by mtime, including the upcoming one). Rows are still dropped.
- Detect output is rewritten every run.

### HTTP API

`serve` runs the API with a batch queue. Compose service `api` listens on `127.0.0.1:8095`; deployed at `https://quickenrich.simonbalfe.com`.

| Route | Purpose |
|---|---|
| `GET /healthz` | Liveness and version, no key |
| `POST /v1/sites` | One site: `{"website": "acme.com", "llm": false}` |
| `POST /v1/batches` | Queue: `{"sites": [{"company_id": "1", "website": "acme.com"}], "llm": false}` |
| `GET /v1/batches`, `GET /v1/batches/{id}` | List; one batch's status |
| `GET /v1/batches/{id}/results?table=T` | `attributes` (default), `evidence` or `sites` |
| `GET /v1/batches/{id}/data`, `/sites/{company}`, `/sites/{company}/links`, `/pages/{page}/markdown` | Dashboard data via the Worker |

- Auth: `/v1` needs `Authorization: Bearer <key>` from `PAGELODE_API_KEYS`.
- Batches run one at a time; sites are detected as they are crawled.
- Storage: `PAGELODE_API_DIR/<id>/` with `batch.json`, `input.csv`, `crawl/`, `detect/`.
- `batch` and `site` use the API when `PAGELODE_API_URL` and `PAGELODE_API_KEY` are set.

## Configuration

Env vars, all read in `internal/config/config.go` (parsers in `env.go`). Durations use Go syntax (`500ms`, `15s`), positive only.

### Crawl pacing

| Variable | Default | Purpose |
|---|---|---|
| `PAGELODE_SITE_CONCURRENCY` | `50` | Parallel sites |
| `PAGELODE_HOST_LIMIT` | `20` | Concurrent requests per resolved IP |
| `PAGELODE_DOMAIN_DELAY_MIN` | `1s` | Min random gap between requests to one site |
| `PAGELODE_DOMAIN_DELAY_MAX` | `2s` | Max gap, at least the min |
| `PAGELODE_PAGE_TIMEOUT` | `60s` | Per-page cap |
| `PAGELODE_HTTP_TIMEOUT` | `15s` | Plain HTTP timeout |
| `PAGELODE_SITE_TIMEOUT` | `90s` | Per-site cap; keeps fetched pages, sets `site_timeout: true` |
| `PAGELODE_RETRY_WAIT_MAX` | `5s` | Max wait before a 429 or 5xx retry of home or selected pages; caps Retry-After and the 5 s / 30 s backoff |
| `PAGELODE_MAX_ATTEMPTS` | `3` | Attempts before status `error` |

### Crawl modes

| Variable | Default | Purpose |
|---|---|---|
| `PAGELODE_RENDER` | `auto` | `never`: no headless renders anywhere; sites that wanted one get `render_skipped: true` |
| `PAGELODE_PRICING_RENDER` | `always` | `auto`: plain-fetch Pricing, render only on a monthly or annual toggle, empty mount node, under 100 words, or no price-like text |
| `PAGELODE_SITEMAP` | `always` | `fallback`: sitemaps only when home links leave a page type unmatched |
| `PAGELODE_SITEMAP_MAX_URLS` | `5000` | Sitemap URLs per site |
| `PAGELODE_SITEMAP_MAX_FILES` | `10` | Sitemap files per site |
| `PAGELODE_SITEMAP_BUDGET` | `15s` | No new sitemap file after this |
| `PAGELODE_PROBES` | `on` | `off`: no common-path probes |
| `PAGELODE_LINKS` | `all` | `relevant`: only internal, mailto and tel, page-type-matched sitemap links, and links a rule uses (`detect.RelevantLink`) |
| `PAGELODE_SHUFFLE` | `false` | `true` is `--shuffle` |

### Output

| Variable | Default | Purpose |
|---|---|---|
| `PAGELODE_FORMAT` | `jsonl` | `parquet` is `--format parquet` |
| `PAGELODE_PARQUET_BATCH` | `10000` | Sites per Parquet part |
| `PAGELODE_KEEP_CRAWLS` | `0` | Keep HTML of each re-crawled site's newest N crawls; `0` deletes old HTML |

### Browser service

| Variable | Default | Purpose |
|---|---|---|
| `PAGELODE_BROWSER_URL` | `http://127.0.0.1:8090` | Service URL, comma-separated for several |
| `PAGELODE_BROWSER_TOKEN` | none | Auth token |
| `PAGELODE_BROWSER_SETTLE_MS` | `10000` | Network-idle cap after navigation (0 to 10000) |
| `PAGELODE_BROWSER_IDENTITIES` | `4` | Identities (proxy sessions) to rotate |
| `PAGELODE_BROWSER_NODE_SLOTS` | `16` | Patchright renders per node |
| `PAGELODE_LIGHTPANDA_NODE_SLOTS` | `16` | Lightpanda renders per node; Lightpanda runs before Patchright ([browser order](GUIDE_PIPELINE.md#browser-order)) |
| `PAGELODE_LIGHTPANDA_TIMEOUT_MS` | `10000` | Per-render cap; `0` skips Lightpanda so every render uses Patchright, else 1000 to 120000 |
| `PAGELODE_BROWSER_BLOCK_ASSETS` | `false` | `true`: skip images, fonts, media, video hosts |

### Network, proxies, anti-bot

| Variable | Default | Purpose |
|---|---|---|
| `PAGELODE_PROXY_URL` | none | Fallback proxy for company sites (http, https, socks4, socks5): a host goes through it only after a direct fetch or render is blocked ([ADR 0020](../decisions/0020-proxy-only-after-a-block.md)) |
| `PAGELODE_R2_ENDPOINT` | none | R2 S3 endpoint; set, finished batches and audit runs upload themselves ([GUIDE_DATA_OUTPUT](GUIDE_DATA_OUTPUT.md#saving-a-batch)) |
| `PAGELODE_R2_ACCESS_KEY_ID`, `PAGELODE_R2_SECRET_ACCESS_KEY` | none | R2 keys, required with `PAGELODE_R2_ENDPOINT` |
| `PAGELODE_R2_BUCKET` | `quickenrich-data` | Bucket for saved batches and audit runs (passed to servers by `compose.server.yaml`) |
| `DATABASE_URL` | none | Postgres; set, `serve` loads uploaded runs into it and `quickenrich-audit run` loads its run right away. Of the servers, the VPS only (the crawler box cannot reach it) |
| `PAGELODE_ARCHIVE_INTERVAL` | `5m` | How often `serve` retries uploads, loads and cleanup |
| `PAGELODE_DNS_SERVER` | system | Resolver `host:53` |
| `PAGELODE_DNS_CONCURRENCY` | `64` | Concurrent lookups |
| `PAGELODE_DNS_TIMEOUT` | `5s` | Lookup timeout |
| `PAGELODE_DNS_CACHE_TTL` | `10m` | Cache lifetime |
| `PAGELODE_REGISTRY_CONCURRENCY` | `8` | Concurrent RDAP and Wayback requests for `domain_age`; `0` turns the lookup off |
| `PAGELODE_REGISTRY_TIMEOUT` | `10s` | Timeout per RDAP or Wayback request |
| `PAGELODE_AD_LIBRARY_PROXY` | none | Proxy URL for Meta ad library searches (`ad_library_ads`); empty turns the lookup off. Used by `crawl` and by `quickenrich-audit run` for the judges' fresh search |
| `PAGELODE_AD_LIBRARY_CONCURRENCY` | `4` | Concurrent ad library searches; `0` turns the lookup off |
| `PAGELODE_AD_LIBRARY_TIMEOUT` | `30s` | Timeout per ad library request |
| `PAGELODE_ROUTE_TTL` | `30m` | Reuse of learned fetch route and clearance per domain |
| `PAGELODE_PROTECTED_DOMAINS` | none | Comma-separated domains (and subdomains) always fetched with Patchright |
| `CAPSOLVER_API_KEY` | none | Enables CapSolver |
| `PAGELODE_CAPSOLVER_URL` | `https://api.capsolver.com` | CapSolver endpoint |
| `PAGELODE_CAPSOLVER_PROXY_URL` | `PAGELODE_PROXY_URL` | Proxy for CapSolver; sticky proxies get a fresh session |
| `PAGELODE_DEBUG` | `false` | `true`: CapSolver debug logs |

### LLM

| Variable | Default | Purpose |
|---|---|---|
| `OPENROUTER_API_KEY` | none | Required for `--llm` and for `quickenrich-audit run` unless every model is `claude-code/<model>` or `pi/<provider>/<model>`. Not used: no OpenRouter spend |
| `PAGELODE_LLM_MODEL` | `openai/gpt-4.1-mini` | OpenRouter model; `claude-code/<model>` or `pi/<provider>/<model>` runs `--llm` through the local CLI without an API key; use `claude-code/<model>` |
| `PAGELODE_DETECT_CONCURRENCY` | CPU count | Sites detected in parallel by `detect` and `run`; rows are still written in input order |
| `PAGELODE_AUDIT_MODELS` | `claude-code/opus,pi/deepseek/deepseek-chat` | `quickenrich-audit run` judges; `claude-code/<model>` uses the local `claude` CLI, `pi/<provider>/<model>` uses the local `pi` CLI |
| `PAGELODE_LLM_BASE_URL` | `https://openrouter.ai/api/v1` | Endpoint |
| `PAGELODE_LLM_MAX_INPUT_TOKENS` | `3000` | Input budget per site (min 500) |
| `PAGELODE_LLM_TIMEOUT` | `60s` | Per-call timeout |
| `PAGELODE_LLM_NO_THINKING` | `false` | `true` turns off the model's thinking before it answers (OpenRouter models only): far fewer output tokens and faster calls. Only for models that can think; a model that can't, such as `openai/gpt-4.1-mini`, rejects every call |
| `PAGELODE_LLM_PROVIDER_SORT` | `price` | Which of a model's OpenRouter providers is tried first: `price` (cheapest), `throughput`, `latency`, or `none` for OpenRouter's own balancing. Others stay as fallbacks |

### API

| Variable | Default | Purpose |
|---|---|---|
| `PAGELODE_API_KEYS` | none | Required for `serve`: comma-separated `name:key`, keys 32+ chars |
| `PAGELODE_API_ADDR` | `:8095` | `serve` listen address |
| `PAGELODE_API_DIR` | `batches` | Batch storage |
| `PAGELODE_PPROF_ADDR` | unset | `pprof` listener (`/debug/pprof/`). Servers use `127.0.0.1:6060`, inside the `api` container only |
| `PAGELODE_API_URL` | none | API URL for client `batch` and `site` |
| `PAGELODE_API_KEY` | none | Client key |

### Cheap and fast runs

Plain HTTP first, renders only on the gaps:

```sh
PAGELODE_RENDER=never bin/pagelode-quickenrich crawl --input sites.csv --out data/runs/demo/crawl --shuffle
PAGELODE_PROXY_URL=http://user:pass@proxy:8000 \
  bin/pagelode-quickenrich crawl --input sites.csv --out data/runs/demo/crawl --recrawl render_skipped,blocked,thin
bin/pagelode-quickenrich detect --in data/runs/demo/crawl --out data/runs/demo/detect
```

The proxy is optional. Under `PAGELODE_RENDER=never`, `render_skipped` is set only when:

- Home: empty mount node, noscript warning, bot challenge, or under 100 words (the spec's 300-word trigger is ignored).
- Other pages: browser-only or under 30 words. Pages of 30 to 99 words are kept as fetched.
- Pricing: it fails the `PAGELODE_PRICING_RENDER=auto` test.

#### Fast settings

```sh
PAGELODE_SITE_CONCURRENCY=400 \
PAGELODE_HOST_LIMIT=200 \
PAGELODE_DNS_CONCURRENCY=512 \
PAGELODE_DOMAIN_DELAY_MIN=1ms PAGELODE_DOMAIN_DELAY_MAX=1ms \
PAGELODE_HTTP_TIMEOUT=8s \
PAGELODE_PAGE_TIMEOUT=20s \
PAGELODE_MAX_ATTEMPTS=1 \
PAGELODE_RENDER=never \
PAGELODE_SITEMAP=fallback \
PAGELODE_PROBES=off \
PAGELODE_LINKS=relevant \
  bin/pagelode-quickenrich crawl --input sites.csv --out data/runs/demo/crawl --shuffle
```

- `1ms` disables the delay; `0` is rejected, and `internal/crawl` would use the 1 to 2 s default anyway.
- Trade-offs: [optional modes](GUIDE_SIGNALS.md#optional-modes-off-by-default).

