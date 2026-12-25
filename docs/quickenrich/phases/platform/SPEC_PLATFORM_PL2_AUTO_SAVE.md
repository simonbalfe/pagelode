# PL2 Automatic save

Status: Done (3ae05b4). For: platform.

## Goal

Every finished batch and audit run saves itself to R2 and Postgres and cleans up its local files, so nobody has to remember a save script. Before this, 8 of 9 batches on the crawler box were never saved.

## Scope

| Piece | What it does | Code |
| --- | --- | --- |
| Batch upload | When a batch is `done`, the API that ran it uploads crawl tables as Parquet, HTML in 250 MB tar parts, `crawl/sites.jsonl.zst`, `detect/*.jsonl.zst` and `batch.json` with page type counts to `batches/<id>/`, then `_uploaded.json` | `internal/archive/batch_upload.go` |
| Loader | The VPS API (with `DATABASE_URL`) loads each uploaded batch into `batches`, `sites` and `signal_values` in one transaction, replacing its rows, and each uploaded audit run by its SQL files; then writes `_loaded.json` | `internal/archive/batch_load.go`, `archive.go` |
| Cleanup | A server deletes a batch directory once `_loaded.json` exists; `quickenrich-audit run` deletes its run directory once loaded (`--keep` keeps it) | `internal/archive/archive.go` |
| Retry | `serve` repeats upload, load and cleanup every `PAGELODE_ARCHIVE_INTERVAL` (5 minutes) and right after a batch finishes | `internal/api/archive.go` |
| Audit runs | `run` uploads its run at the end and loads it when `DATABASE_URL` is set; `save --run` does it by hand | `cmd/quickenrich-audit/save.go` |
| Report input | `scripts/batch-fetch.sh ID` pulls a saved batch's tables back from R2 for `scripts/batch-report.sh` | `scripts/batch-fetch.sh` |
| Restore | `quickenrich-audit restore --run DIR` rebuilds a cleaned-up audit run from its R2 archive; a run saved with `--keep` gets a `.keep` file and is never swept | `internal/archive/restore.go` |

Removed: `scripts/batch-save.sh`, `scripts/audit-save.sh`.

## Out of scope

- The 30M run's values: about 390 GB at the 10k rate, more than the VPS disk; decided in Phase 2.
- Batch directories without a `batch.json` are left alone.
- Schema changes still go through `scripts/db-migrate.sh`.

## Operator surface

- No new command for batches: they save themselves. `quickenrich-audit save --run DIR [--keep]` stays for old runs. `scripts/batch-fetch.sh` for reports.
- Dashboard: unchanged; a batch the API no longer holds is read from Postgres, as before.

## Cost

- No new service. R2 storage only, at about $15 per TB a month.

## Invariants the tests hold

- A batch directory is deleted only after `_loaded.json` exists (`TestBatchFilesStayUntilPostgresHasThem`).
- Unfinished batches are never uploaded (`TestUnfinishedBatchesAreLeftAlone`).
- `_uploaded.json` is the last object written, and the uploaded files rebuild the same rows (`TestUploadedBatchHoldsEverythingTheLoaderNeeds`).

## Exit checklist

- [x] Upload, load and cleanup for batches and audit runs
- [x] Live check: 50 sites of the Nov 16 batch uploaded, loaded and compared with the rows `batch-save.sh` wrote: 2,680 values, 0 differences; test rows and objects removed
- [x] Live check: an audit run uploaded through the new path, and its SQL run through the new loader
- [x] Docs: GUIDE_DATA_OUTPUT, GUIDE_AUDIT, GUIDE_REPO_COMMANDS, GUIDE_DEPLOYMENT, GUIDE_ARCHITECTURE, the 1d spec, ADR 0021
- [x] `make check` green, pushed to `main`
- [x] R2 keys on both servers and in Infisical; `DATABASE_URL` on the VPS

## Already shipped

- Fixes from [the docs review](../../reviews/REVIEW_DOCS_899599E_2026-11-25.md): `--keep` survives the next run's sweep, `restore` for a cleaned-up audit run, `PAGELODE_R2_BUCKET` passed to servers.

## Notes from the build

- The crawler box cannot reach Postgres (it is not on the tailnet), which is why the VPS loads and the box only uploads.
- The R2 keys are the account keys the Postgres backup uses; a token scoped to `quickenrich-data` would be safer on the crawler box.
