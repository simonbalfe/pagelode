# Architecture

How pagelode-quickenrich's runtimes connect and what each owns. How a site is crawled and detected: [pipeline](GUIDE_PIPELINE.md). Servers and deploys in detail: [deployment](GUIDE_DEPLOYMENT.md).

## Overview

- **Crawler and API:** one Go binary, `pagelode-quickenrich`. Locally it runs `crawl`, `detect`, `run` and `site` against files in `data/`; on a server it runs `serve`, the HTTP API with a batch queue. Why a PageLode fork: [0004](../decisions/0004-fork-pagelode-for-the-spec.md).
- **Browser service:** a Node service the Go fetch orchestrator calls only when a plain fetch is not enough (Lightpanda first, then Patchright Chrome). Why: [0005](../decisions/0005-one-node-browser-service.md), [0006](../decisions/0006-lightpanda-before-patchright.md).
- **Dashboard:** a Cloudflare Worker serving the React app, reading Postgres through Hyperdrive and proxying batch reads to the VPS API. Why one Worker: [0014](../decisions/0014-dashboard-is-one-worker.md).
- **Postgres:** self-hosted on the VPS. The master record of signals, plus saved audit runs and saved batches, loaded from R2 by the VPS API ([0021](../decisions/0021-runs-save-themselves-through-r2.md)). Why not D1: [0015](../decisions/0015-postgres-replaces-d1.md).
- **R2 `quickenrich-data`:** samples, raw scrapes of saved batches, audit archives and Postgres backups.
- **Audit CLI:** `quickenrich-audit`, run on Simon's Mac only, never deployed.

## Runtime map

```mermaid
flowchart LR
    Simon[Simon: CLI on the Mac] -->|batch, site| API
    Simon -->|audit run, make data| R2[(R2 quickenrich-data)]
    API -->|finished batches| R2
    R2 -->|VPS loader| PG
    Browser[Dashboard user] --> Worker[Dashboard Worker]
    Worker -->|Hyperdrive, tunnel| PG[(Postgres on the VPS)]
    Worker -->|GET /v1/batches| API[Go API: VPS and crawler box]
    API -->|render| BS[Browser service]
    API -->|fetch| Sites[Company websites]
    BS --> Sites
    API -->|--llm| LLM[OpenRouter]
    GHA[GitHub Actions] -->|images, deploy| API
    PG -->|nightly backup| R2
```

## Runtimes

| Runtime | Code | Runs on | Role |
|---|---|---|---|
| Go API and crawler | `cmd/pagelode-quickenrich`, `internal/` | Compose service `api` on the VPS and the crawler box; locally as the CLI | Crawl, detect, the HTTP API and its batch queue (batches stored on disk under `PAGELODE_API_DIR`) |
| Browser service | `browser-service/` ([README](../../browser-service/README.md)) | Compose service `browser` beside each `api` | Lightpanda and Patchright renders, identity pool |
| Dashboard Worker | `dashboard/` ([README](../../dashboard/README.md)) | Cloudflare Worker `quickenrich-signals` | Signals, audit runs and batches UI behind one key |
| Postgres | `compose.db.yaml`, schema in `dashboard/migrations/` | Compose project `quickenrich-db` on the VPS | Signals, audit runs, saved batches |
| Audit CLI | `cmd/quickenrich-audit`, `internal/audit` | Simon's Mac | Judges, `verify`, scorecards, `save` |

## Boundaries

- **Detection is separate from the crawl:** `detect` reads saved pages, so rules re-run without re-crawling.
- **The dashboard writes nothing:** batch routes are `GET` only, and Postgres edits go through `psql` or the loader in `internal/archive`.
- **Postgres is never public:** the Worker reaches it through Hyperdrive and a Cloudflare Tunnel; scripts use the tailnet ([database](GUIDE_DEPLOYMENT.md#database)).
- **The browser service is private:** its port binds to `BIND_ADDRESS` (the tailnet or `127.0.0.1`) and every `/v1` route needs `BROWSER_SERVICE_TOKEN`.
- **The LLM runs only with `--llm`:** through `claude-code/<model>` on Simon's subscription; the OpenRouter client stays in the code but is not used without Simon's say ([0013](../decisions/0013-llm-through-subscriptions.md)).

## Deployment shape

- A push to `main` runs the `Publish images` workflow: two GHCR images, then a deploy to the VPS and the crawler box ([servers](GUIDE_DEPLOYMENT.md#servers), [why](../decisions/0016-push-to-main-deploys.md)).
- The dashboard deploys separately with `bun run deploy` in `dashboard/`.
- `quickenrich-db` on the VPS is installed by hand and is not touched by deploys.
