# Cloud deployment

Plan for the 30M-site crawl (spec 1) on Google Cloud. Not deployed. Costs: [RESEARCH_COST](RESEARCH_COST.md).

## Decision

Cloud Batch on Spot VMs, region `us-east1` (matches browser `TZ=America/New_York`). One task = one 10k-site shard; output to Cloud Storage; BigQuery reads the Parquet in place. No Go changes for v1 [INFERENCE, not yet run on Batch].

## Inputs to the design

- System Design Primer: scale one measured bottleneck at a time; stateless workers; capped queue (Batch task list = queue, `parallelism` = cap); DNS cache and pooling (already in code).
- Spec 2.5, 4.5, 7: Parquet per ~10k sites (one shard = one `PAGELODE_PARQUET_BATCH`), HTML in object storage, a warehouse, ~1M-site runs, one US region.
- Repo: `crawl`/`run` take a CSV and write a local dir; `PAGELODE_BROWSER_URL` takes a list; images on GHCR. Only shard input and upload are new.

## Structure

```
gs://BUCKET/shards/shard-N.csv
  -> Batch task N on Spot VM: browser (background) + run --input shard-N.csv --out /data/out + gcloud storage rsync
  -> gs://BUCKET/runs/RUN/shard=N/{crawl,detect,html}
  -> BigQuery external tables (hive partition shard=)
Secrets: Secret Manager (synced from Infisical) -> crawler. Outbound: sites, OpenRouter, CapSolver, proxy.
```

## Components

| Component | Choice |
|---|---|
| Secrets | Secret Manager synced from Infisical (Batch injects only from there): browser token, OpenRouter, CapSolver, proxy keys |
| Bucket | Cloud Storage: shard CSVs, Parquet, 3 to 4 TB HTML (Spot disks die on stop) |
| Shards | `shards/`, 10k shuffled sites each (spreads shared hosts, spec 4.5); preemption loses ≤ 1 shard |
| Workers | Cloud Batch: task index, parallelism, retries, logs; billed while running |
| Machines | Spot `n2d-standard-8` to start |
| Runnables per VM | Browser (background, `127.0.0.1:8090`, Chrome + Lightpanda); crawler (`run`, local disk); upload (`google-cloud-cli` image, `/data/out` to `runs/<run>/shard=N/`) |
| Warehouse | BigQuery external tables, hive partitioned on `shard`; DuckDB locally |
| Re-detect | Second Batch job, `detect --in` per shard, no browser (spec 1) |
| Recrawl | BigQuery query writes new shards: `blocked`, `error`, `render_skipped`, 30/90-day; `--recrawl` |
| Images | Artifact Registry proxy of `ghcr.io`, only if packages are private |
| Egress | Ephemeral IP per VM; proxies via `PAGELODE_PROXY_URL` |

Left out: Cloud NAT, GKE, Cloud SQL, load balancer.

## Containers

3 per VM (browser, crawler, upload). 3,000 tasks (30M ÷ 10k), K at a time. K = 11.6 sites/s (30M in 30 days) ÷ sites/s per VM.

| Sites/s per VM | K | Long-running containers |
|---|---|---|
| 6.9 (fast settings, no renders) | 2 | 4 |
| 3 [INFERENCE] | 4 | 8 |
| 1 [INFERENCE] | 12 | 24 |

Browser saturated: give `PAGELODE_BROWSER_URL` several comma-separated browsers.

## Steps

1. Project; enable Batch, Cloud Storage, BigQuery, Secret Manager.
2. Sync secrets from Infisical.
3. Bucket in `us-east1`.
4. Shuffle sites into 10k CSVs under `shards/`.
5. Batch Spot job, three runnables: browser; `run --input shard-N.csv --format parquet`; upload.
6. Benchmark one shard: sites/s, CPU, RAM, GB, blocked and error rates (spec 4.5).
7. Parallelism = 11.6 ÷ sites/s, plus headroom.
8. Pilot 100 shards, ~1M sites (spec 1.1).
9. BigQuery external tables.
10. Recrawl `blocked`, `error`, `render_skipped`.
11. Repeat in ~1M runs to 30M.

## Why Batch

| Option | Verdict |
|---|---|
| Cloud Batch + Spot | Chosen |
| Cloud Run Jobs | No Spot; Chrome shared memory at 16 renders |
| MIG + Pub/Sub | Needs Go consumer, idle VMs; fallback if shards too coarse |
| GKE | Overkill |
| One large VM | Single point of failure |

## Why Google Cloud

No technical edge; AWS and Azure have equivalents at similar prices. Differences: Spot warning 30 s (GCP, Azure) vs 2 min (AWS); Parquet SQL BigQuery ~$6.25/TiB vs Athena ~$5/TB; Batch maturity AWS best, Azure weakest for containers; all datacenter IPs are flagged.

Decide by: where QuickEnrich's `all_company_crawl` and warehouse live (moving 3 to 4 TB costs), credits, tooling (`gcloud` works on Simon's Mac; `aws` session expired; no Azure CLI). GCP or AWS; Azure only if the client uses it.

## Risks and spec gaps

- `PAGELODE_HOST_LIMIT` is per VM; fleet-wide cap of 20 (spec 4.5) needs Memorystore Redis. Add only if hot hosting IPs show up.
- Shard retry is coarser than spec 2/3's per-site queue; record in [GUIDE_SIGNALS](../guides/GUIDE_SIGNALS.md#deviations-from-the-spec) when built.
- Preemption discards the running shard.
- `detectAll` (`internal/pipeline/detect_sites.go`) runs `PAGELODE_DETECT_CONCURRENCY` sites at once, but each site's LLM calls are sequential; the Batch API is the remaining lever ([RESEARCH_COST](RESEARCH_COST.md)).

## Open questions

- Billing: Simon's or QuickEnrich's GCP project.
- Creating any resource needs explicit approval.
