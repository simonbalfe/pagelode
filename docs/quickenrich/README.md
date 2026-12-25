# pagelode-quickenrich

Crawls company websites and detects the QuickEnrich attributes in [the QuickEnrich spec](docs/reference/quickenrich-crawl-spec.md). A fork of PageLode (the `upstream` remote, Simon's `pagelode` repo) cut down to that spec.

## Deployables

| Deployable | Built from | Runs as |
|---|---|---|
| Go API and crawler | `cmd/pagelode-quickenrich`, `Dockerfile` | GHCR image `pagelode-quickenrich` (compose services `api`, `crawler`) |
| Browser service | `browser-service/` | GHCR image `pagelode-quickenrich-browser` (compose service `browser`) |
| Dashboard | `dashboard/` | Cloudflare Worker `quickenrich-signals` |

`cmd/quickenrich-audit` is the accuracy audit CLI. It is built locally and never deployed.

## Layout

| Path | Contents |
|---|---|
| `cmd/` | `pagelode-quickenrich` (crawl, detect, serve, batch) and `quickenrich-audit` |
| `internal/` | Crawl, link selection, detection, LLM step, audit, storage, API |
| `browser-service/` | Patchright and Lightpanda render service |
| `dashboard/` | Signals, audit runs and batches UI, plus the Worker and Postgres migrations |
| `scripts/` | Audit and batch save, Postgres migrate and backup, DuckDB load, server deploy, stealth check |
| `docs/` | Documentation, mapped below |
| `data/` | Gitignored samples, runs, batches and audits |

## Quick start

```sh
make setup && make build
make run-browser
mkdir -p data/runs/demo
printf 'company_id,website\n1,linear.app\n2,stripe.com\n' > data/runs/demo/sites.csv
bin/pagelode-quickenrich crawl --input data/runs/demo/sites.csv --out data/runs/demo/crawl
bin/pagelode-quickenrich detect --in data/runs/demo/crawl --out data/runs/demo/detect
```

`make data` downloads the sample URL list to `data/samples/`. `bin/pagelode-quickenrich site linear.app` crawls and detects one site.

## Docs

| Need | Read |
|---|---|
| Where we are and what is next | [Master checklist](docs/phases/SPEC_MASTER_CHECKLIST.md) |
| What the client asked for | [The QuickEnrich spec](docs/reference/quickenrich-crawl-spec.md), [client parity](docs/phases/SPEC_CLIENT_PARITY.md) |
| How each signal is decided | [Signals](docs/guides/GUIDE_SIGNALS.md) |
| How the runtimes connect | [Architecture](docs/guides/GUIDE_ARCHITECTURE.md) |
| Every file in an area | [dashboard](dashboard/README.md), [browser service](browser-service/README.md), [detect](internal/detect/README.md) |
| Crawl, detection and the LLM step | [Pipeline](docs/guides/GUIDE_PIPELINE.md) |
| Accuracy audit | [Audit](docs/guides/GUIDE_AUDIT.md), [making it faster and cheaper](docs/research/RESEARCH_AUDIT_SPEED.md) |
| Commands and settings | [Repo commands](docs/guides/GUIDE_REPO_COMMANDS.md), [data output](docs/guides/GUIDE_DATA_OUTPUT.md) |
| Deploys, servers, database, dashboard | [Deployment](docs/guides/GUIDE_DEPLOYMENT.md), [dashboard](docs/guides/GUIDE_DASHBOARD.md) |
| The 30M-site run | [Cloud plan](docs/research/RESEARCH_CLOUD.md), [cost](docs/research/RESEARCH_COST.md), [LLM choice](docs/research/RESEARCH_LLM.md) |
| Why a design is the way it is | [Decisions](docs/decisions/README.md) |

Agents: rules in [`.rulesync/rules/overview.md`](.rulesync/rules/overview.md) (`make agents` writes `CLAUDE.md`, `AGENTS.md` and the skills). Code wins when a doc disagrees; update the doc in the same change.
