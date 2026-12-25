# 1d Saved batches in the dashboard

Status: Done (2efdcd8); migration 0002 is applied and the dashboard was deployed after this commit. Work ID `1d-saved-batches`. Parity: none (an operator convenience Tom asked about on Nov 16: "is the data getting inserted into a db").

## Goal

The Batches tab shows every batch saved to Postgres by `scripts/batch-save.sh`, even after the server that ran it has deleted or never had it, with the same overview, table and per-site attributes as a live batch.

## Already shipped (do not rebuild)

- `scripts/batch-save.sh` is replaced by the automatic save in [PL2](../platform/SPEC_PLATFORM_PL2_AUTO_SAVE.md); the lines below name it as it was.

## Scope

| Piece | What it delivers |
| --- | --- |
| Batch list | `/v1/batches` in the Worker returns the live API's batches plus saved batches from Postgres `batches`, live first; a batch in both is shown once, from the live API |
| Batch data | `/v1/batches/<id>/data` for a saved batch is built from Postgres: `batch` from `batches`, `sites` from `sites.data` cut to the site summary fields, `attributes` rebuilt from `signal_values` (one row per site), `page_type_counts` from a new `batches.page_type_counts` column |
| Site detail | `/v1/batches/<id>/sites/<company>` for a saved batch: the site row from `sites.data` and evidence from `signal_values`; `pages` is empty |
| Page type counts | Migration `0002` adds `batches.page_type_counts` (JSON text); `scripts/batch-save.sh` fills it from `crawl_pages.jsonl` |
| Saved badge | The batch picker marks saved batches "Saved" |

## Out of scope

- Page markdown and links for saved batches: they live in R2 Parquet, not Postgres. The site view says so instead of an empty list.
- Writing batches to Postgres automatically when they finish: `batch-save.sh` stays the way in.

## Operator surface

- CLI: none new; `scripts/batch-save.sh` gains the page type counts.
- Dashboard: Batches tab, as today, with saved batches in the picker.

## Copy

- Picker badge: "Saved".
- Site view, pages section on a saved batch: "Pages and links are not kept for saved batches. They are in R2 under `batches/<id>/`."

## Invariants the tests hold

- A saved batch's `/data` has the same JSON shape as the live API's, so the React views need no branch except the pages note.
- `bun run check` in `dashboard/` passes.

## Release order

1. `scripts/db-migrate.sh` adds `batches.page_type_counts` in prod Postgres.
2. `bun run deploy` in `dashboard/`.
3. Re-run `scripts/batch-save.sh` for a batch already saved to fill its page type counts; until then it shows none.

Run 1 before the next `batch-save.sh` or `bun run deploy`: both read the new column.

## Exit checklist

- [x] Worker routes for list, data and site detail of saved batches
- [x] Migration `0002` and `batch-save.sh` filling `page_type_counts`
- [x] Picker badge and the pages note
- [x] `make check` and `bun run check` green, pushed to `main`
- [x] GUIDE_DASHBOARD and the dashboard README updated; phase README and master checklist updated
- [x] Migration applied and dashboard deployed (Simon)
