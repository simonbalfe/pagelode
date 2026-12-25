# Finished batches and audit runs save themselves through R2; the VPS loads them into Postgres

Status: Accepted

## Context

* **Saving was a script someone had to run**: `scripts/batch-save.sh` and `scripts/audit-save.sh` ran by hand on Simon's Mac. 8 of 9 batches on the crawler box were never saved, so the dashboard showed one.
* **The crawler box cannot reach Postgres**: Postgres listens on the VPS tailnet address, and the crawler box (QuickEnrich's GCP project) is not on the tailnet. R2 is reachable from anywhere with keys.

## Decision

* **R2 is the hand-off**: a finished batch or audit run uploads itself to `quickenrich-data` and writes `_uploaded.json` last.
* **The VPS loads**: the API with `DATABASE_URL` loads every uploaded run into Postgres, replacing a batch's rows, and writes `_loaded.json`. An audit CLI with `DATABASE_URL` loads its own run at once.
* **Local files go only after the load**: a server or the audit CLI deletes its copy once `_loaded.json` exists.
* **Split unchanged**: raw scrapes stay in R2, values, proofs and scores in Postgres.

## Consequences

* Nothing to remember; a failed upload or load retries every 5 minutes and on restart.
* A batch shows on the dashboard a few minutes after it finishes.
* Every API server needs R2 write keys; the crawler box holds the account keys the backup uses until a bucket-scoped token replaces them.
* Postgres grows by about 130 MB per 10k-site batch; the 30M run's values do not fit on the VPS and are decided in Phase 2.

## Options considered

* **Keep the scripts**: rejected; they were forgotten.
* **Each server writes Postgres directly**: rejected; the crawler box cannot reach it, and joining a client's box to the tailnet is a bigger change.
* **Upload to R2, load on the VPS** (chosen).
