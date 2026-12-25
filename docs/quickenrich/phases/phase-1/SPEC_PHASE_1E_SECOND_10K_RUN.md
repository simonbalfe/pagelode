# 1e Second 10k run

Status: Not started. Work ID `1e-second-10k-run`. Parity: C10, C11, C19.

## Goal

The run Tom asked for after the 1b fixes (Slack, Nov 18): a fresh 10k random batch with the 1b and 1c changes, scored by the audit, with the LLM cost per 10k sites (asked Nov 12 and Nov 18). It is what closes 1b and 1c: their signals are scored on this run instead of a separate small sample.

## Already shipped (do not rebuild)

| Piece | Where |
| --- | --- |
| `llm_cost_usd` per site: the OpenRouter usage cost of every detect call, summed on the detect site row and in the batch API's site summary | 1e-llm-cost |
| `scripts/batch-report.sh`: dead sites by reason, Tom's review sheet and cost per 10k sites from a saved batch | 1e-batch-report |

## Scope

| Piece | What it delivers |
| --- | --- |
| The batch | 10k random sites from `all_company_crawl` (not the Oct 31 sample), crawled and detected with `--llm` on the crawler box |
| Judged audit | Two judges on the signals 1b and 1c changed: `awards`, `customer_names`, `integration_names`, `has_affiliate_referral_reseller_program`, `has_case_studies`, `has_newsroom`, `domain_age`, `has_google_reviews`, `ad_library_ads`; saved to the dashboard |
| Cost per 10k sites | LLM spend summed per batch from each site's `llm_cost_usd`, plus proxy requests per site from the ad library |
| Dead sites by reason | The share of not-live sites per reason (DNS, no response, parked, unrelated redirect, blocked), since Tom noticed many dead sites in the first run |
| Tom's review sheet | One spreadsheet with `customer_names`, `awards`, resellers (the program signal) and `integration_names` per site with their proof, like the Nov 17 export |

## What the first 10k batch taught

- The crawler box runs with `PAGELODE_RENDER=never`. In the Nov 16 batch, 807 sites (8%) were marked dead as `live.thin_text`, and every one had `render_skipped`: their plain HTML had under 50 words, so most are likely live JavaScript sites, not dead ones. The 1e run needs Simon to choose: run with `PAGELODE_RENDER=auto` (browser cost per rendered site), or keep `never` and accept those sites as dead.
- That batch ran without `--llm`, so it has no LLM cost to compare against.

## Out of scope

- The Batches tab reading saved batches from Postgres: 1d.
- Choosing the cheapest model that holds precision: 2a, which uses this run's cost as its baseline.

## Operator surface

- CLI and API: the existing batch run and `quickenrich-audit`, plus `scripts/batch-report.sh` on the saved batch.
- Dashboard: the audit run and its scorecards, as today.

## Cost

- LLM: no OpenRouter spend (Simon). Every run goes on the VPS, never on Simon's Mac (Simon); the detect LLM pass uses `claude-code/<model>`, so the `claude` CLI must be signed in on the VPS first, and the judges are `claude-code/opus` and `pi/deepseek/deepseek-chat`. `llm_cost_usd` stays 0 on subscription calls, so the cost per 10k sites needs another measure: Simon decides which (token counts priced at a chosen model, or the API-equivalent cost the `claude` CLI reports).
- Proxy: 1 to 6 residential requests per site with the Meta tag, on Tom's proxy account.
- Simon approves the run before it starts.

## Invariants the tests hold

- `llm_cost_usd` is only ever OpenRouter's reported usage cost; nothing estimated is written there.
- `make check` and `quickenrich-audit verify --golden-only` pass on the commit the batch runs.

## Exit checklist

- [ ] Simon approved the spend and chose the render setting
- [ ] Batch done and saved; audit run saved to the dashboard
- [ ] Each scored signal at `working` health, or the 1b or 1c spec says why not
- [ ] Cost per 10k sites and dead sites by reason in the batch's `report/` from `scripts/batch-report.sh`
- [ ] Tom's review sheet sent by Simon
- [ ] C10, C11 and C19 set in the parity file; 1b, 1c, phase README and master checklist updated
