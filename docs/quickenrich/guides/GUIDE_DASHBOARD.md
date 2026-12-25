# Dashboard

`dashboard/` is a Vite + React app (`src/`) plus the key-protected Cloudflare Worker that serves it and its data (`worker/`), deployed as the Worker `quickenrich-signals` ([why one Worker](../decisions/0014-dashboard-is-one-worker.md)).

- Live: https://quickenrich-signals.sbmain17.workers.dev (personal Cloudflare account `ac4542261404facc325b2e023535b26a`).
- Access key: Infisical project `quickenrich`, environment `prod`, path `/signals-site`, secret `SIGNALS_SITE_KEY`. The Worker reads it as the secret `SITE_KEY`.
- Batch API key: Infisical project `quickenrich`, environment `prod`, path `/cli`, secret `PAGELODE_API_KEY`. The Worker reads it as the secret `QE_API_KEY`.

## Views

Two top-level tabs (`Scrapes`, default, and `Accuracy`), keeping old `?section=` links working:

- **Scrapes → Live Shards (1M+)** (`?section=scrapes&view=shards`, default): live progress of R2 shard runs (`runs/` and `bench/`), auto-refreshing every 15 s directly from `DATA_BUCKET` (`_heartbeat.json` with live `sites_done` and `_done.json` markers): progress bar, crawl speed, ETA, live vs hard-pool counts, and completed shard rows.
- **Scrapes → Test Batches & Site Inspector** (`?section=scrapes&view=batches`): status counts, phase 1 flags, pages per type, attributes with evidence, pages with markdown, links, and saved Postgres batches.
- **Accuracy → By Signal** (`?section=accuracy&view=signals`): the collecting signals with method type, F1, precision and recall from the latest audit run, plus per-signal detail pages (`?section=accuracy&view=signals&signal=NAME`).
- **Accuracy → Audit Provenance** (`?section=accuracy&view=runs`): provenance of each saved audit run (detector version, commit, judges, sample, seed, cost) and its scorecard.

## Layout

Every file and what it does: [`dashboard/README.md`](../../dashboard/README.md).

## How the Worker works

- `worker/index.ts` runs before every asset (`run_worker_first`) and serves the built `dist/`.
  - `POST /login` compares the submitted key with `SITE_KEY` in constant time. On a match it sets a 30-day `HttpOnly` cookie holding an HMAC of a fixed label under the key.
  - Every other path needs that cookie, otherwise it gets the login form with status 401.
  - `/logout` clears the cookie.
  - Without `SITE_KEY` the Worker answers 503.
- Data routes open one `pg` client per request on `env.HYPERDRIVE.connectionString` and close it after the response.
- `GET /api/signals` returns the `signals` and `facts` tables (`facts` in `id` order).
- `worker/audits.ts` serves three routes from the audit tables:
  - `GET /api/audits` lists the runs.
  - `/api/scores` returns every scorecard and rule score.
  - `/api/audits/{run}/results?attribute=` returns the per-site results.
- `worker/batches.ts` proxies `GET /v1/batches` and everything under it to `QE_API_URL` with `QE_API_KEY`. Other methods get 405, so the dashboard cannot submit batches.
- Postgres is edited directly with `psql`; the page reads it on every load, so data edits need no redeploy.
- The Signals section warns when the `collecting` rows differ from `internal/detect/attributes.go`.
- Rotating the key in Infisical and pushing it again logs everyone out.

## Bun commands

Run from `dashboard/`.

```sh
bun install --ignore-scripts
bun run dev             # Vite on :5180, proxies /api, /v1, /login, /logout to QE_WORKER (default http://localhost:8787)
bun run dev:worker      # build, then wrangler dev; needs .dev.vars and a local Postgres (Local Worker below)
QE_OUT=../data/runs/demo bun run dev   # Batches reads one local run dir instead of the Worker
bun run check           # tsc on the app and the Worker
bun run build           # dist/
bun run deploy          # build, then wrangler deploy
bun run types           # regenerate worker/worker-configuration.d.ts
../scripts/db-migrate.sh   # schema changes
```

Push or rotate a key:

```sh
sec get SIGNALS_SITE_KEY -P quickenrich -p /signals-site | tr -d '\n' | bunx wrangler secret put SITE_KEY
sec get PAGELODE_API_KEY -P quickenrich -p /cli | tr -d '\n' | bunx wrangler secret put QE_API_KEY
```

- Run `wrangler` with `CLOUDFLARE_API_TOKEN` unset so it uses the OAuth login.
- `QE_OUT=<dir>` is local mode: Batches reads one run dir's `crawl/` and `detect/` JSONL. JSONL only; for Parquet runs, `detect` to JSONL first or use DuckDB.

## Local Worker

`wrangler dev` refuses to start until Hyperdrive has a local Postgres connection string, and `.dev.vars` (gitignored) is not created for you.

1. Start a local Postgres and apply the schema:

```sh
docker run -d --name quickenrich-pg -e POSTGRES_PASSWORD=postgres -e POSTGRES_DB=quickenrich -p 5432:5432 postgres:17.11
DATABASE_URL=postgres://postgres:postgres@127.0.0.1:5432/quickenrich scripts/db-migrate.sh
```

2. Write `dashboard/.dev.vars` with placeholder keys:

```sh
SITE_KEY=local-dev-key
QE_API_KEY=local-dev-key
```

3. Run the Worker with the connection string in the environment (wrangler does not read it from `.dev.vars`):

```sh
CLOUDFLARE_HYPERDRIVE_LOCAL_CONNECTION_STRING_HYPERDRIVE=postgres://postgres:postgres@127.0.0.1:5432/quickenrich bun run dev:worker
```

- Signals and Runs then read the local database; Batches returns 502 unless `QE_API_KEY` is the real key.

## Signal tracker

The `signals` table in Postgres ([Database](GUIDE_DEPLOYMENT.md#database)) is the master record of all signals (collected, debug, proposed, considered, archived). Edit it there; there is no local copy. Schema: `dashboard/migrations/`.

`signals`, one row per signal:

| Column | Values |
|---|---|
| `status` | `collecting` (in `detect.Attributes`), `review` (awaiting a client decision), `debug` (site row only), `proposed` (has a plan), `thinking` (idea), `archived` (dropped) |
| `description` | One-line summary shown under the signal name |
| `method_type`, `method` | `rules` (no AI), `vendor_match` (vendor scripts, links, Wappalyzer), `dns` (no fetch), `rules_then_ai` (AI if rules find nothing), `ai_prefilter` (rules only say no), `ai` (LLM, quoting), `outside_lookup` (third party). `method` is the plain rule, prefixed "Planned:" if unbuilt. Shown as "How we get it" |
| `reason` | Why it is useful, debug-only, dropped or considered |
| `client_note`, `next_step` | The client's note and our next step (build, discuss, done, no change) |

`facts`: extra notes per signal (`name`, `section`, `field`, `value`), shown under Notes on the signal page in `id` (insert) order.

- Accuracy is not stored in `signals`; the dashboard reads it from the audit `scorecards` table in the same database.
- Update `status` when a signal enters or leaves `detect.Attributes`.
- Data edits need no deploy:

```sh
sec run -P quickenrich -p /postgres -- sh -c 'psql "$DATABASE_URL"'
SELECT name, method_type, reason FROM signals WHERE status = 'collecting';
UPDATE signals SET status = 'archived', reason = 'Dropped: consumer checkout only.' WHERE name = 'offers_bnpl';
```
