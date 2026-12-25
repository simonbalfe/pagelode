# Accuracy audit

How signal accuracy is measured. Crawl, detection and the LLM step: [GUIDE_PIPELINE](GUIDE_PIPELINE.md).

`quickenrich-audit` (`cmd/quickenrich-audit`, `internal/audit`): two blind AI judges answer each signal and Go compares their agreed answer with the detector ([why](../decisions/0012-audit-with-two-judges-and-golden-cases.md)). Results are saved to Postgres and shown on the dashboard ([GUIDE_DASHBOARD](GUIDE_DASHBOARD.md)).

## Verify: free checks, no AI

No model calls. Run after every rule change.

1. Golden cases (`internal/audit/golden.json`): hand-built pages, links, DNS records and a home feed body (`rss`), mostly past false positives. Add one per rule fix.
2. Crawl scan: re-detects every stored site and checks each value. `--crawl` needs the `html` directory beside the tables, as for `detect`.
3. Results: per signal PASS, WARN, FAIL or IDLE (never fired); per rule the share of triggers verified; failures with example sites. `--strict` exits non-zero on a hard failure.

| Check | Rule |
|---|---|
| `evidence_present` | A set value has a proof |
| `rule_name`, `proof_locatable`, `confidence_method` | The proof names `<topic>.<rule>`, points somewhere, and has a known confidence and method |
| `matched_in_source` | The `matched` trigger is in the pages, links, headers or DNS |
| `matched_present` | A non-derived proof has a trigger |
| `null_reason`, `value_type`, `value_format` | Nulls say why; types match `detect.Attributes`; E.164 phones, `YYYY-MM-DD`, bare lowercase `final_domain`, fixed vocabularies, no empty or repeated items |
| `cross_signal` | `is_ai_native` implies `is_ai_enabled`; `website_gaps` and `support_channels` agree with `has_chat` and `has_booking_calendar`; lowest is at most highest price; a gateway needs MX |
| `deterministic` | Every 10th site is detected twice and must be identical |

Non-literal triggers need a verifier in `internal/audit/verify_rules.go` (`live.status` against HTTP status, selectors against saved HTML, addresses per word, phones by last 7 digits; DNS absence needs none), else they fail `matched_in_source`.

## Flow

```
stored crawl -> sample -> frozen corpus -> blind judges -> Go compare -> report
```

1. Sample (`plan.go`), fixed seed: `--random` live sites judged on every signal (recall); `--flagged` sites where a signal fired, that signal only (precision), topped up only to `--flagged` beyond the random sites where it already fired; `--state` sites of any status on `is_live`, `is_parked_domain`, `final_domain`.
2. Freeze (`corpus.go`): rows and HTML are copied to `corpus/` so runs can be re-scored.
3. Judge (`judge.go`): one call per site, route and judge. A "yes" needs a quote (1 or 2 asked) found in the evidence unless `quote_optional`. Judges never see the detector value. A cancelled call is not recorded, and a site's DNS route is skipped (left `incomplete`) when a lookup fails other than not-found; neither is cached, so a resume retries.
4. Compare (`compare.go`): yes or no exactly, numbers within tolerance, lists per item, text normalized. A `match: contains` item matches when one name contains the other, or when every word of the shorter is in the longer in any order, ignoring `award`, `winner`, `the`, `of`, `for` and `and` (`2024 HIRE Vets Medallion Award` matches `HIRE Vets Medallion 2024`). A name with no letter word left, such as `2024`, matches nothing.
5. Decide (`compare.go`): agreement becomes the answer key; disagreement is `judge_dispute`.

## Evidence routes

`internal/audit/definitions.json` sets the question, `version` and route per attribute. Changing a question means bumping `version` (`check` marks old answers stale). `vocabulary: observed` allows values seen across the batch. A new attribute needs an entry or the binary refuses to start.

| Route | Judge sees |
|---|---|
| `page` | Page text, links, forms, image alts, iframes; extra fetched pages on random sites |
| `code` | Structure, script URLs, inline script extracts, cookies, links, dates. Each page's code starts with a short window around the first hit of every vendor marker (`codeMarkers` in `internal/audit/bundle.go`: ad pixels, shop platforms, chat, ATS hosts), and the code budget is split fairly so later pages such as `careers` keep a share |
| `dns` | Fresh MX, TXT, `_dmarc`, NS, registration, and for sites the crawl searched, a fresh Meta ad library search listing every live ad with its page and links |
| `state` | Fresh plain HTTP fetch, name servers |

The links list is capped (`maxLinks` in `internal/audit/bundle.go`) and ordered header and nav, footer, body. Links whose URL has alternativ, /compar, -vs-, /vs or versus come first, so comparison pages are always visible to the judge. The `compar`, `alternativ`, `-vs-` and `versus` entries in `deep_link_hints` make comparison pages candidates for the extra fetched pages.

Feed dates use item dates only (`feed post date`), never `lastBuildDate`. Sitemap dates list the newest 20 entries with their URL (`sitemap lastmod: <date> <url>`) so judges use only post URLs.

## Outcomes

| Outcome | Meaning |
|---|---|
| `correct` | Matches the answer key |
| `false_positive` | The key rejects the detector's find |
| `rule_miss` | The key found it in crawled evidence |
| `crawl_miss` | The key found it only on an unfetched page |
| `unanswered` | The key found it, the detector is null |
| `judge_dispute`, `no_evidence`, `incomplete` | Unscored: judges disagree, both unknown, call failed |

## Health thresholds

Set from precision over scored items.

| Health | Rule |
|---|---|
| `working` | Precision 80% or more |
| `mildly_working` | 60% to under 80% |
| `broken` | Under 60% |
| `untested` | Under 10 scored items (`minScored`, `internal/audit/score.go`) |
| `not_run` | No values, for example LLM signals without `--llm` |

## Audit commands

```sh
sec run -P quickenrich -- bin/quickenrich-audit run --crawl DIR --detect DIR --out RUN [--keep]
sec run -P quickenrich -- bin/quickenrich-audit restore --run RUN
bin/quickenrich-audit score --run RUN
bin/pagelode-quickenrich detect --in RUN/corpus/crawl --out NEW
bin/quickenrich-audit check --run RUN --detect NEW [--strict]
sec run -P quickenrich -- bin/quickenrich-audit save --run RUN [--keep]
```

- `run`: an existing `--out` resumes without repaying calls, keeps the planned `--deep-pages`, and counts past judge and pick spend toward `--max-cost`; `--crawl` needs `html`. Flags: `--random`, `--flagged`, `--state`, `--deep-pages`, `--pick-model`, `--models`, `--only a,b`, `--concurrency`, `--max-cost`, `--seed`, `--keep` (defaults in `cmd/quickenrich-audit/run.go`).
- `restore`: a finished run is removed once it is loaded (see Saving a run); `restore --run RUN` rebuilds it from its R2 archive before `score`, `detect --in RUN/corpus/crawl` or `check`. `--keep` on `run` avoids that for a run used as a baseline.
- `--pick-model`: per random site, the model picks from up to 300 uncrawled internal URLs (nav, body, sitemap, with link text) the pages likely to answer the page-route questions. They are fetched by plain HTTP, 4 at a time, and keyword-hinted pages fill the rest of `--deep-pages`. Logged in `fresh/<company>.json` (`picked`, `pick_cost_usd`) and the scorecard cost.
- `--models`: two judge models; `temperatureFor` (`internal/llm/openrouter.go`) omits `temperature` for models that reject it.
- `claude-code/<model>` (for example `claude-code/opus`): the judge runs through `claude -p` on the local machine (`internal/llm/claudecode.go`), billed to the Claude subscription. Cost is recorded as 0, so `--max-cost` does not limit these calls.
- `pi/<provider>/<model>` (default second judge `pi/deepseek/deepseek-chat`): the judge runs through `pi -p` on the local machine (`internal/llm/pi.go`) with no tools, session or context files; pi has no schema flag, so the schema goes in the system prompt and the first JSON object in the answer is kept. The provider must be signed in to pi (`pi auth check --provider deepseek`). Cost is recorded as 0.
- Any other model name goes to OpenRouter and needs `OPENROUTER_API_KEY`. Not used: no OpenRouter spend unless Simon asks.
- Limits: 3,000 chars per fetched page, 70,000 per page route.
- `check`: no LLM. A signal regressed when precision or recall drops more than `--max-drop` (default 5 points) with 10 or more samples. For a signal with `vocabulary: observed`, a detected value outside the run's vocabulary (`plan.json`) counts as `other`, the answer the judges were limited to.
- Verify commands are under [GUIDE_REPO_COMMANDS](GUIDE_REPO_COMMANDS.md#commands).

## Run directory

| Path | Contents |
|---|---|
| `report.md`, `scorecard.json` | Scorecard per signal, false-positive rules, judge stats |
| `results.jsonl` | Per site and signal: detector value, judge answers and quotes, outcome, rules |
| `gold.jsonl` | Agreed judge answers for `check` |
| `judgments.jsonl` | Every judge call with cost |
| `prompts/` | Exact judge prompts, one file per SHA-256 |
| `fresh/` | Fetched pages, DNS, state |
| `corpus/` | Frozen crawl and detection subset |

## Saving a run

Automatic ([ADR 0021](../decisions/0021-runs-save-themselves-through-r2.md), code `internal/archive`): when `run` finishes it uploads the run to R2, loads it into Postgres right away when `DATABASE_URL` is set (else the VPS API loads it within `PAGELODE_ARCHIVE_INTERVAL`), and deletes the local run directory once it is loaded. `--keep` keeps the directory for good (a `.keep` file); the next `run` deletes any other sibling run directory already loaded. `save --run RUN` does the same by hand for a run made before this.

- R2 `quickenrich-data/audits/`: `<run>.tar.gz` in 5 MB parts (`audits/<run>/<run>.tar.gz.part-000`), the SQL files under `audits/<run>/sql/`, and the markers `_uploaded.json` and `_loaded.json`.
- Postgres ([GUIDE_DEPLOYMENT](GUIDE_DEPLOYMENT.md#database), schema `dashboard/migrations/`): `runs`, `run_files`, `run_archive_parts`, `run_pages`, `judge_calls`, `results`, `scorecards`, `rule_scores`.
- The SQL files are multi-row `INSERT ... ON CONFLICT DO NOTHING` in about 2 MB files, with the `runs` row alone in the last file; each loads in one transaction, so `runs` is written only after every other row and a failed load can be re-run. A run already in `runs` is not loaded again.
- Needs `PAGELODE_R2_ENDPOINT`, `PAGELODE_R2_ACCESS_KEY_ID` and `PAGELODE_R2_SECRET_ACCESS_KEY` (Infisical project `quickenrich`, so `sec run -P quickenrich` provides them); without them the run is not saved and a warning says so.
- A failed upload at the end of `run` is not retried; run `save --run RUN` once R2 is reachable.

Provenance chain for one result:

1. `scorecards`, `results`: detector value, fired rules, judge answers, answer key, outcome.
2. `judge_calls`: model, cost, answers, `prompt_sha256`, which points to the `run_files` entry `prompts/<sha256>.txt`.
3. `run_pages`: `content_hash` and archive path (`corpus/crawl/html/...`).
4. `runs`: detector version, git commit, seed, models, question versions, judge system prompt.
5. `run_files`, `run_archive_parts`: SHA-256 of every file and part.

- `git_commit` comes from `vcs.revision`, so build with `go build` inside the repo; `git_dirty` is stored too.
- Restore: `cat` the parts in order, check `runs.archive_sha256`, `tar xzf`.
- `data/batches` is not copied, only each run's corpus.

## Limits of the method

- Judges are an estimate: both can share a mistake and nothing checks them.
- Crawl misses are a lower bound: extra `--deep-pages` come from known links over plain HTTP, so browser-only or unlinked pages stay unseen.
- `--flagged` sampling is fixed per signal and is not a population rate.
- Judging every site is slow: a sample with cheap judges and opus on disagreements is measured in [RESEARCH_AUDIT_SPEED](../research/RESEARCH_AUDIT_SPEED.md).
