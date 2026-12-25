# Deployment

Containers, servers and the database. Commands: [GUIDE_REPO_COMMANDS](GUIDE_REPO_COMMANDS.md).

## Containers

Each push to `main` publishes `linux/amd64` images to GHCR, tagged `latest` and the SHA (`.github/workflows/publish-image.yml`).

| Image | Dockerfile | Compose service |
|---|---|---|
| `ghcr.io/simonbalfe/pagelode-quickenrich` | `Dockerfile` (builds `./cmd/pagelode-quickenrich`) | `crawler` (one-off), `api` (`serve`), `shards` (shard runner, profile `shards`) |
| `ghcr.io/simonbalfe/pagelode-quickenrich-browser` | `browser-service/Dockerfile` | `browser` |

```sh
docker compose pull && docker compose up -d browser api
docker compose run --rm crawler site linear.app
```

`docker compose build` builds locally. The dashboard is not an image; see [Dashboard](GUIDE_DASHBOARD.md).

## Servers

Why deploy on push: [0016](../decisions/0016-push-to-main-deploys.md).

After both images publish, the same workflow's `deploy` job deploys the commit to each matrix server in `/opt/pagelode-quickenrich`.

| Target | Box | Secrets prefix | Ports bound to | Reach the API |
|---|---|---|---|---|
| `vps` | Hetzner CX43 `simon-vps` (8 vCPU, 16 GB) | `VPS_DEPLOY` | `100.90.117.9` (tailnet) | `https://quickenrich.simonbalfe.com` |
| `crawler` | QuickEnrich GCP `e2-standard-16` (16 vCPU, 62 GB), alias `quickenrich-crawler` | `CRAWLER_DEPLOY` | `127.0.0.1` | `ssh -N -L 8095:127.0.0.1:8095 quickenrich-crawler`, then `PAGELODE_API_URL=http://127.0.0.1:8095` |

1. SSH to `<prefix>_TARGET` with `<prefix>_SSH_KEY`, sending the SHA, then `GITHUB_TOKEN` and `compose.server.yaml` on stdin.
2. The key is forced to `/usr/local/bin/pagelode-quickenrich-deploy` (a copy of `scripts/server-deploy.sh`) in `authorized_keys`.
3. The script validates and installs `compose.server.yaml` and sets `IMAGE_TAG=<sha>` in `.env`.
4. GHCR login in a throwaway `DOCKER_CONFIG`; no credential is left on the box.
5. Pull, restart `browser` and `api`, prune this project's unused images, wait for `/healthz` on `BIND_ADDRESS`.

- `compose.server.yaml`: edit in the repo only; deploys overwrite it.
- Box `.env`: secrets, the proxy (`PAGELODE_PROXY_URL` and `PAGELODE_AD_LIBRARY_PROXY`, one residential proxy, used for a company site only after a direct fetch is blocked, and for every Meta ad library call; source of truth Infisical project `quickenrich`, environment `prod`, path `/`), `BIND_ADDRESS`, the R2 keys for the automatic save (`PAGELODE_R2_ENDPOINT`, `PAGELODE_R2_ACCESS_KEY_ID`, `PAGELODE_R2_SECRET_ACCESS_KEY`; Infisical project `quickenrich`, `prod`, path `/`), `DATABASE_URL` on the VPS only (the loader), the LLM pass for `--llm` batches (`OPENROUTER_API_KEY`, `PAGELODE_LLM_MODEL`, `PAGELODE_LLM_NO_THINKING`, `PAGELODE_LLM_PROVIDER_SORT`; unset falls back to the defaults in [GUIDE_REPO_COMMANDS](GUIDE_REPO_COMMANDS.md#llm)), and sizing (`BROWSER_CPUS`, `BROWSER_MEM_LIMIT`, `BROWSER_SHM_SIZE`, `BROWSER_SERVICE_CONCURRENCY` (also the API's browser node slots), `BROWSER_SERVICE_LIGHTPANDA_CONCURRENCY`, `BROWSER_SERVICE_MAX_SESSIONS`, `API_CPUS`, `API_MEM_LIMIT`, `PAGELODE_SITE_CONCURRENCY`, `PAGELODE_HOST_LIMIT`, `PAGELODE_DNS_CONCURRENCY`, `PAGELODE_RENDER`). Compose defaults are VPS sizes; the crawler box doubles slots and memory with `BROWSER_CPUS=16` and `API_CPUS=16`.
- Repo secrets: `VPS_DEPLOY_*`, `CRAWLER_DEPLOY_*` (`_TARGET` is `user@host`, plus `_SSH_KEY`, `_KNOWN_HOSTS`).
- Running batches resume after a restart; later sites use the new detector.
- After changing `scripts/server-deploy.sh`, copy it to `/usr/local/bin/pagelode-quickenrich-deploy` on each box.
- Rollback: re-run an older `Publish images` run, or on a box (GHCR logged in) `IMAGE_TAG=<sha> docker compose -f compose.server.yaml up -d browser api`.

### Shard runner

The `shards` service in `compose.server.yaml` (profile `shards`) runs `shards run --run $PAGELODE_SHARD_RUN --work /data/shards --hold` with `restart: unless-stopped`, so an SSH drop, a crash or a reboot carries on where it stopped. Commands and resume: [GUIDE_REPO_COMMANDS](GUIDE_REPO_COMMANDS.md#shard-runs).

- Settings: the box `.env` sizing above, plus `PAGELODE_SHARD_RUN` (the run prefix in R2, such as `bench/1m-a`) and optional Slack alerts (`PAGELODE_SLACK_BOT_TOKEN` + `PAGELODE_SLACK_CHANNEL`, or `PAGELODE_SLACK_WEBHOOK_URL`) for run start, shard 1 and every 10th shard, failures, circuit breaker at 80%+ blocked/error or 25%+ site timeouts, and run complete. The proxy and the Meta ad library are forced off; RDAP and Wayback stay on. Container logs cap at 3 × 50 MB.
- Start, on the box in `/opt/pagelode-quickenrich`: add `PAGELODE_SHARD_RUN=<prefix>` to `.env`, then `docker compose -f compose.server.yaml --profile shards up -d shards`. Watch: `docker compose -f compose.server.yaml logs -f shards` or Dozzle.
- Stop: `docker compose -f compose.server.yaml --profile shards stop shards` (a later `up -d` resumes); `rm -f shards` removes it. Local work is `data/shards/`.
- Deploys pull and restart only `browser`, `api` and `dozzle`: the runner keeps the image it started with. A deploy that changes the browser image restarts the browser under a running shard, and renders fail for that minute, so avoid pushes during a timed run.

## Database

One Postgres on the VPS holds every table: signals, audit runs and saved batches. R2 keeps the raw files. Why Postgres, not D1: [0015](../decisions/0015-postgres-replaces-d1.md).

R2 bucket `quickenrich-data` holds every file, one prefix per kind:

| Prefix | Contents |
|---|---|
| `batches/<id>/` | Raw scrape per saved batch ([Saving a batch](GUIDE_DATA_OUTPUT.md#saving-a-batch)) |
| `audits/<run>/` | Audit run archive parts ([GUIDE_AUDIT](GUIDE_AUDIT.md#saving-a-run)) |
| `samples/` | Input samples for `make data` |
| `backups/postgres/` | Nightly `pg_dump` files |

| Path | Contents |
|---|---|
| `compose.db.yaml` | Compose project `quickenrich-db`: `postgres` (bound to `BIND_ADDRESS`, TLS from `./tls`), `tunnel` (`cloudflared`), `backup` (`pg_dump` plus `rclone`) |
| `dashboard/migrations/` | Postgres schema, one `NNNN_<name>.sql` per change |
| `scripts/db-migrate.sh` | Applies new `dashboard/migrations/*.sql` in order, one transaction each, recorded in `schema_migrations` |
| `scripts/db-backup.sh` | `once` dumps with `pg_dump -Fc` to `BACKUP_TARGET/<UTC date>.dump` and deletes dumps older than `BACKUP_KEEP_DAYS`; `schedule` runs it daily at `BACKUP_HOUR_UTC` |

- `/opt/quickenrich-db` on the VPS: `compose.yaml` (copy of `compose.db.yaml`), `scripts/db-backup.sh`, `tls/server.crt` and `tls/server.key` (self-signed, owned by uid 999), `.env` (mode 600).
- `.env`: `BIND_ADDRESS=100.90.117.9`, `POSTGRES_PASSWORD`, `TUNNEL_TOKEN`, `R2_ACCESS_KEY_ID`, `R2_SECRET_ACCESS_KEY`, `R2_ENDPOINT`, `BACKUP_HOUR_UTC`, `BACKUP_KEEP_DAYS`.
- Secrets: Infisical project `quickenrich`, environment `prod`, path `/postgres`: those `.env` values plus `DATABASE_URL` (tailnet, used by the scripts), `ACCESS_CLIENT_ID`, `ACCESS_CLIENT_SECRET`.
- Separate compose project because `scripts/server-deploy.sh` runs `docker compose up --remove-orphans` for the app project.
- Postgres is never public. The Worker reaches it through Hyperdrive `quickenrich-db`, then tunnel `quickenrich-db` at `pg-quickenrich.simonbalfe.com` (ingress `tcp://postgres:5432`), guarded by Access app `quickenrich-db` that only admits service token `quickenrich-hyperdrive`.
- Hyperdrive requires TLS from the origin, so Postgres runs with `ssl=on`; tailnet clients use `sslmode=disable`.
- Hyperdrive caching is disabled, so edits show on the next page load.
- Backups: R2 `quickenrich-data/backups/postgres/`, written with R2 token `quickenrich-db-backup-r2` (read and write on that bucket only).

```sh
scripts/db-migrate.sh
sec run -P quickenrich -p /postgres -- sh -c 'psql "$DATABASE_URL"'
scp compose.db.yaml vps-public:/opt/quickenrich-db/compose.yaml && scp scripts/db-backup.sh vps-public:/opt/quickenrich-db/scripts/
ssh vps-public 'cd /opt/quickenrich-db && docker compose up -d --build'
ssh vps-public 'cd /opt/quickenrich-db && docker compose run --rm -T --no-deps backup bash /scripts/db-backup.sh once'
```

Restore a dump into a new database:

```sh
ssh vps-public 'cd /opt/quickenrich-db && docker compose run --rm -T --no-deps backup bash -c "rclone copyto r2:quickenrich-data/backups/postgres/<date>.dump /tmp/r.dump && createdb restored && pg_restore --no-owner -d restored /tmp/r.dump"'
```

