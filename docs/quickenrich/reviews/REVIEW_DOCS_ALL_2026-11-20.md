# Review: docs · all · 2026-11-20

- **Scope:** `README.md`, every file under `docs/`, `.rulesync/rules/overview.md`, every file under `.rulesync/skills/`, CLI help of both binaries, `.env.example` against `internal/config`. Specs: 1a, 1b, 1c, `SPEC_MASTER_CHECKLIST.md`, `SPEC_CLIENT_PARITY.md`. Checked against the code at `60c2b18`.
- **Method:** independent reviewer; findings reproduced; author re-verified
- **Verdict:** fail

## Findings

| # | Severity | Where | Finding (verified) | Outcome |
|---|---|---|---|---|
| 1 | high | `README.md:3` | The PageLode link `../../personal/pagelode` points outside the repo. It resolves only from the main checkout, so `make docs-verify`, and with it `make check` (the only gate), fails in every worktree, which is where the workflow puts every worker. It is also a dead link on GitHub. **Failure:** in `.claude/worktrees/review-docs`, `make docs-verify` prints `README.md: broken link ../../personal/pagelode` and exits 1; the same script in the main checkout prints `docs ok: 38 files`. **Verified:** ran both. **Fix:** drop the link and name the repo in text (the `upstream` remote), or link the GitHub URL | fixed 4867b3b |
| 2 | high | `.rulesync/rules/overview.md` (whole file) | The generated `AGENTS.md` is 38,723 bytes. Codex CLI reads only the first 32 KiB of project `AGENTS.md` files, so Codex workers lose everything from the Skills table on: Product principles, Code conventions (no comments, evidence rules), Validation (never use OpenRouter for local testing) and Data and privacy. **Failure:** a Codex worker in this repo never sees the spend and privacy rules. **Verified:** `make agents` warns "AGENTS.md is 38723 bytes, over the 32768-byte limit"; `head -c 32768 AGENTS.md` ends inside the Skills table (`grep '^## '` on the cut finds nothing after Skills). The Codex drop itself is from the rulesync warning, not a Codex run. **Fix:** cut `overview.md` under 32 KiB (move Documentation layout, How the planning docs work together and Where a new doc goes into `docs/`), or move the spend and privacy rules near the top | fixed 344bef4: area READMEs and a short layout tree; the docs tree merged into Where a new doc goes; AGENTS.md is 32,165 bytes |
| 3 | medium | `docs/phases/phase-1/SPEC_PHASE_1B_WEAK_SIGNALS.md:24-25,39-41`, `SPEC_PHASE_1C_NEW_SIGNALS.md:34-36` | Both specs say their work is "Built (not yet pushed)" in the working tree, but it shipped in `adacbe9` on `main`. 1b also lists `has_case_studies` and `has_newsroom` as "Not started", yet `adacbe9` rewrote `content_newsroom.go` and `customers_case_studies.go` and `golden.json` holds 13 case-study and 11 newsroom cases; it also changed `corporate_philanthropy.go`, which 1b lists as out of scope. **Failure:** a new session reads the spec as Start here step 3, looks for uncommitted work that is not there, and may redo newsroom and case studies. **Verified:** `git show --stat adacbe9`, `git merge-base --is-ancestor adacbe9 origin/main`, golden case counts with a bun script. **Fix:** replace "Built (not yet pushed)" with an Already shipped row for `adacbe9`, and set the newsroom, case studies and philanthropy rows to what was built | fixed 86898cd |
| 4 | medium | `docs/phases/phase-1/SPEC_PHASE_1B_WEAK_SIGNALS.md:26,41` | The shared-platform redirect fix (`linktr.ee`, `expireddomains.com`) is claimed "with golden cases", but it lives in `internal/crawl/redirect.go` and `parked.go`, which the golden harness cannot reach, and no Go test names either host. **Failure:** nothing fails if the redirect rule regresses, and the exit item "Each row fixed, with its golden case" cannot be ticked for this row. **Verified:** `grep -rln 'linktr.ee\|expireddomains' internal` lists only `redirect.go` and `parked.go`; no `_test.go` hit. **Fix:** add a table test in `internal/crawl` for `linkInBioHost` and the parking marketplaces, and say so in the spec | fixed 86898cd: `internal/crawl/redirect_test.go` |
| 5 | medium | `.rulesync/rules/overview.md:76`, `.env.example` | "`.env.example` lists every key" is false: it holds 11 of the 58 keys `internal/config` reads. Missing include `OPENROUTER_API_KEY`, `PAGELODE_LLM_MODEL`, `PAGELODE_AUDIT_MODELS`, `PAGELODE_API_KEYS`, `PAGELODE_API_URL`, `PAGELODE_API_KEY`, `PAGELODE_AD_LIBRARY_PROXY`, `PAGELODE_REGISTRY_*`, `PAGELODE_RENDER`, `PAGELODE_FORMAT` and every pacing variable. **Failure:** a fresh clone copying `.env.example` has no LLM, API or ad library settings and no hint they exist. **Verified:** diffed the quoted `PAGELODE_*` names in `cmd` and `internal` against `.env.example` (47 missing). `GUIDE_REPO_COMMANDS.md` lists all of them with the right defaults. **Fix:** add the missing keys with their defaults, or change the rule to point at `GUIDE_REPO_COMMANDS.md#configuration` | fixed 4867b3b, 344bef4 (browser service keys too) |
| 6 | medium | `docs/guides/GUIDE_DASHBOARD.md:57,74`, `.rulesync/skills/quickenrich-reviewers/frontend.md:7` | `bun run dev:worker` is documented as working with placeholder keys ("Signals and Runs work under `wrangler dev`"), but `wrangler.jsonc` binds Hyperdrive with no `localConnectionString`, so `wrangler dev` refuses to start. `.dev.vars` is gitignored and absent, and no doc says how to point at a local Postgres. **Failure:** `wrangler dev` exits with "When developing locally, you should use a local Postgres connection string to emulate Hyperdrive functionality ... set CLOUDFLARE_HYPERDRIVE_LOCAL_CONNECTION_STRING_HYPERDRIVE". **Verified:** `bun install --ignore-scripts`, then `wrangler dev --port 8799` in `dashboard/`. **Fix:** document `CLOUDFLARE_HYPERDRIVE_LOCAL_CONNECTION_STRING_HYPERDRIVE` and the `.dev.vars` contents, plus a local Postgres with `scripts/db-migrate.sh` | fixed 4867b3b: `.dev.vars` alone does not work; the connection string must be in the environment |
| 7 | medium | `.rulesync/rules/overview.md:68-75`, `Makefile:6-8` | Local setup says `make setup && make build && make agents`, then `make data`. `make data` runs `dashboard/node_modules/.bin/wrangler`, but `make setup` never installs `dashboard/` packages. **Failure:** on a fresh clone `make data` fails with no such file. **Verified:** this fresh worktree had no `dashboard/node_modules` (`ls` before my `bun install`); the `setup` recipe has no `dashboard` step. Not run end to end, because `make data` downloads QuickEnrich's URL list. **Fix:** add `cd dashboard && bun install --ignore-scripts` to `make setup` | fixed 4867b3b |
| 8 | low | `.rulesync/skills/quickenrich-verify/SKILL.md:3` | The `description` holds an unquoted `: `, so the frontmatter is not valid YAML. **Failure:** `make agents` prints "Recovered malformed YAML frontmatter ... Quote them in the file itself so other tools can read it too"; Bun's YAML parser rejects it. **Verified:** parsed every `SKILL.md` frontmatter with `Bun.YAML.parse`; only this one fails. **Fix:** quote the value or use `>-` like `quickenrich-reviewers` | fixed 4867b3b |
| 9 | low | `cmd/pagelode-quickenrich/main.go` usage, `cmd/quickenrich-audit/main.go` usage | `help` omits real flags: `--format` on `crawl`, `detect` and `run`; `run` in the audit binary omits `--models`, `--only`, `--seed`, `--deep-pages`, `--pick-model`, `--concurrency`; `verify` omits `--examples`; `check` omits `--max-drop`. **Failure:** a reader of `help` does not learn how to pick local judges (`--models`). **Verified:** compared `help` output with the `flags.*` calls in `cmd/`. The guides list them all. **Fix:** add the flags to the usage text | fixed 4867b3b |
| 10 | low | `docs/guides/GUIDE_SIGNALS.md:3,34-44,67` | Stale counts and lists. "each of the 57 attributes": `detect.Attributes` has 66. The `requiredPages` table omits `does_philanthropy` (home, about). The `null_reason` table lists `partners_page_not_fetched`, which no code writes. **Verified:** counted the `Attributes` rows; read `requiredPages` in `assemble.go`; grepped every `Unknown` and `unknownAll` reason | fixed 5eb6cec |
| 11 | low | `docs/guides/GUIDE_SIGNALS.md:464-465` | `customer_names` says only `CustomerPage` paths count and "home, about and portfolio pages never do", then the next bullet says sections are read "on home, about and case-studies pages". The code reads every content page that passes `CustomerPage`, whatever its type. **Verified:** `detectCustomerNames` in `customers_names.go:65-72`. **Fix:** drop the page types from the Sections bullet | fixed 5eb6cec |
| 12 | low | `docs/guides/GUIDE_SIGNALS.md:10,602,644,646` | Order of work and the LLM overrides deviation row list booking, testimonials, subscriptions, prices and certs, but the snippet decisions also replace `customer_names` (`decide_customers.go`, described in `GUIDE_PIPELINE.md`). Not covered still lists "Google reviews (deferred ...)", but `has_google_reviews` is built, and "Job queue ... files per run", but parity C3 says the API batch queue is built | fixed 5eb6cec |
| 13 | low | `docs/research/RESEARCH_CLOUD.md:90`, `RESEARCH_COST.md:94`, `SPEC_MASTER_CHECKLIST.md:76`, `phase-2/README.md:11` | `detectAll` is called serial and "parallel detection" is planned work in 2a, but `detectAll` already runs `PAGELODE_DETECT_CONCURRENCY` workers (added in `b7d51d9`). `RESEARCH_COST.md:44` already says so. **Verified:** `internal/pipeline/detect_sites.go:30-54` | fixed 5eb6cec |
| 14 | low | `.rulesync/rules/overview.md:76`, `internal/browser/capsolver_api.go:239` | "Env is read only in `internal/config`", but `capsolver_api.go` reads `PAGELODE_DEBUG` itself. Also `overview.md:111` says `env.go` holds every `PAGELODE_*` variable; they are all in `config.go`, and `env.go` holds the parsers. The `master-agent` hot-file table repeats `internal/config/env.go` as the file every new setting touches. **Fix:** read `PAGELODE_DEBUG` in `config.Load`, and point the docs at `config.go` | fixed 4867b3b |
| 15 | low | `docs/phases/SPEC_MASTER_CHECKLIST.md:19,24`, `overview.md:141,149,210`, `.rulesync/skills/parallel-work/SKILL.md:29` | The workflow contradicts itself on two points. Who writes: the checklist's step 5 tells the worker to update "this file" and `parallel-work` makes phase READMEs orchestrator-only, while `overview.md` gives the checklist to the orchestrator only and the phase README to the worker. Small fixes: the checklist and stage 5 say a small fix needs no spec, while PLAN and the rules table say no change ships without a spec update | fixed cac2998 |
| 16 | low | `.rulesync/skills/master-agent/SKILL.md:33,39`, `.rulesync/skills/herdr/SKILL.md:90` | Left over from maestro-service. "the 2026-11-20 docs reviews went there" describes an event in another repo (this repo had no `docs/reviews/` before this file). "regenerate the api client": `internal/apiclient` is hand-written. The herdr example slug `1d-lead-proof` is not a sub-phase here (1d is saved batches) | fixed cac2998 |
| 17 | low | `.rulesync/skills/quickenrich-reviewers/security.md:14,21` | Says every API route needs `PAGELODE_API_KEY`; the server checks `PAGELODE_API_KEYS` (`PAGELODE_API_KEY` is the client key). Says Postgres is reached only through the tunnel and Hyperdrive; `GUIDE_DEPLOYMENT.md:65-68` documents tailnet access with `DATABASE_URL` for the scripts | fixed cac2998 |
| 18 | low | `.rulesync/rules/overview.md:100,116-127,278` | The Commands table says `docs-verify` checks `docs/` and `README.md`; it also checks `.rulesync/`. The layout omits `compose.yaml` (local compose, used by `GUIDE_DEPLOYMENT.md:14-16`) and the `decide*.go` files in `internal/llm` (the snippet decisions step). The naming rule asks for `GUIDE_<AREA>_<TOPIC>.md` for how-the-code-works guides, but all seven guides are `GUIDE_<NAME>.md` | fixed 344bef4: naming rule is `GUIDE_<NAME>.md` for both kinds; nothing renamed |
| 19 | low | `docs/phases/phase-1/SPEC_PHASE_1C_NEW_SIGNALS.md:24-27` | The Cost section names the traffic but not what one site costs or who approves the spend, which PLAN asks of every Cost line. `ad_library_ads` uses a paid proxy | fixed 86898cd |
| 20 | low | `docs/phases/SPEC_CLIENT_PARITY.md:33`, `docs/phases/phase-2/README.md:26` | C16 (raw HTML retention) is "Unplaced" in parity but placed under "Later in Phase 2" in the phase map | fixed 5eb6cec |

## Automated checks

| Check | Result |
|---|---|
| `make docs-verify` | Fails in a worktree: `README.md: broken link ../../personal/pagelode` (finding 1). Passes in the main checkout: `docs ok: 38 files` |
| Anchors, by hand (bun script over every relative link with an anchor) | All resolve. The one script hit, `#decision-log-example` in `untangle-codebase`, is an inline `<a id>` and works |
| `make agents` | Exit 0, "All files are up to date", with two warnings: malformed YAML in `quickenrich-verify` (finding 8) and `AGENTS.md` over 32 KiB (finding 2) |
| Commands exist | Every `make` target, script and subcommand named in the docs exists. Every flag in `GUIDE_REPO_COMMANDS.md` and `GUIDE_AUDIT.md` exists in `cmd/`. `herdr-app` actions and `hc` commands in the skills exist (`herdr-app commands`, `hc --help`) |
| Paths exist | Every backticked `.go`, `.ts`, `.sh`, `.json`, `.yaml` and `.md` path in scope exists, apart from placeholders, generated files and run outputs |
| Settings | All 58 env keys `internal/config` reads are in `GUIDE_REPO_COMMANDS.md`, each default matches the code; `.env.example` lacks 47 (finding 5) |
| Signals | All 66 `detect.Attributes` rows have a `GUIDE_SIGNALS.md` entry and a `definitions.json` entry |
| Commit shas in specs and research | `f4e90de`, `b1361f9`, `3cfbe19`, `b7d51d9`, `bbe7889`, `5ce07a0` are all on `origin/main` |
| Copy | No em or en dashes outside `docs/reference/`; no key-shaped strings; no dated notes in guides |

## Examples run

| Doc | Example | Result |
|---|---|---|
| `overview.md`, `GUIDE_AUDIT.md` | `bin/quickenrich-audit verify --golden-only` | Pass: 276 of 276 golden cases |
| `GUIDE_REPO_COMMANDS.md` | `bin/pagelode-quickenrich help`, `crawl`/`detect`/`convert`/`run`/`site --help` | Pass; flags match the guide. `help` omits some (finding 9) |
| `GUIDE_REPO_COMMANDS.md` | `bin/pagelode-quickenrich batch` without `PAGELODE_API_URL` | Says "set PAGELODE_API_URL", as the guide says |
| `GUIDE_AUDIT.md` | `bin/quickenrich-audit help` | Pass; omits some flags (finding 9) |
| `overview.md`, `GUIDE_DASHBOARD.md` | `bun install --ignore-scripts && bun run check` in `dashboard/` | Pass |
| `GUIDE_DASHBOARD.md` | `bun run dev:worker` (its `wrangler dev` step) | Fails: Hyperdrive needs a local connection string (finding 6) |
| `overview.md` | `make agents` | Pass with warnings (findings 2, 8) |
| `overview.md` | `make docs-verify` | Fails in a worktree (finding 1) |
| `overview.md` | `make data` | Not run: downloads QuickEnrich's URL list. Precondition fails on a fresh clone (finding 7) |
| `README.md`, `GUIDE_DATA_OUTPUT.md`, `quickenrich-verify` | Quick start crawl, `site linear.app`, `run`, DuckDB load | Not run: crawls real sites |
| `GUIDE_AUDIT.md`, `GUIDE_DATA_OUTPUT.md`, `GUIDE_DEPLOYMENT.md`, `GUIDE_DASHBOARD.md` | `sec run ... psql`, `audit-save.sh`, `batch-save.sh`, `db-migrate.sh`, deploy and restore commands, `wrangler secret put` | Not run: prod |

## Coverage

| Capability or command | Documented in |
|---|---|
| `crawl`, `detect`, `convert`, `run`, `site`, `serve`, `batch`, `version` | `GUIDE_REPO_COMMANDS.md#commands`, CLI help |
| HTTP API routes, auth, storage | `GUIDE_REPO_COMMANDS.md#http-api` |
| Every `PAGELODE_*` setting | `GUIDE_REPO_COMMANDS.md#configuration` (`.env.example` partial, finding 5) |
| `quickenrich-audit run`, `verify`, `score`, `check`, `save` | `GUIDE_AUDIT.md`, `GUIDE_REPO_COMMANDS.md` |
| Golden cases | `GUIDE_AUDIT.md#verify-free-checks-no-ai`, `overview.md` |
| Crawl phases, browser order, limits | `GUIDE_PIPELINE.md` |
| LLM classification, extraction fallback, snippet decisions | `GUIDE_PIPELINE.md#llm-step` |
| Every attribute's rules, dropped signals, deviations | `GUIDE_SIGNALS.md` |
| `domain_age`, `has_google_reviews`, `ad_library_ads` | `GUIDE_SIGNALS.md`, `GUIDE_DATA_OUTPUT.md` (site row fields), `GUIDE_REPO_COMMANDS.md` (registry and ad library settings) |
| Output files, Parquet, DuckDB, saving a batch | `GUIDE_DATA_OUTPUT.md` |
| Images, deploy workflow, servers, Postgres, backups | `GUIDE_DEPLOYMENT.md` (matches `.github/workflows/publish-image.yml` and `compose.*.yaml`) |
| Dashboard views, Worker routes, signal tracker | `GUIDE_DASHBOARD.md` (local dev broken, finding 6) |
| `make` targets | `overview.md` Commands table |
| Phase workflow, orchestrator, naming, ADRs | `overview.md`, `SPEC_MASTER_CHECKLIST.md`, `decisions/` |
| Skills | `overview.md` Skills table: all nine folders have a row and every row has a folder |

## Spec coverage

**1a Accuracy audit** (Done)

| Exit item | State |
|---|---|
| Definitions for every attribute | Done: 66 of 66 |
| Two blind judges and the comparison | Done: `judge.go`, `compare.go` |
| `verify` with golden cases | Done: 276 cases pass |
| Scorecards with precision, recall and F1 | Done: `score.go`, thresholds match the spec |
| Runs saved and shown on the dashboard | Done: `save.go`, `audit-save.sh`, `worker/audits.ts`, `src/runs` |
| `make check` green, pushed to `main` | Done (`f4e90de` on main) |

**1b Weak signal fixes** (In progress)

| Exit item | State |
|---|---|
| Each row in Scope fixed, with its golden case | Partial: awards (19), customer names (17), integration names (11), affiliate (6) have cases; newsroom and case studies were changed but are marked Not started (finding 3); redirects have no case or test (finding 4) |
| Deviations recorded in GUIDE_SIGNALS | Partial: the affiliate change is recorded; the awards narrowing and the link-in-bio redirect are described under their attributes and Crawl but awards has no deviation row |
| Audit on a fresh sample at `working` health | Missing: no saved run in the repo shows it |
| `make check` green, pushed to `main` | Partial: code pushed in `adacbe9`; `make check` fails in worktrees (finding 1) |
| C10 set; phase README and master checklist updated | Missing: C10 still In progress |

**1c New signals** (In progress)

| Exit item | State |
|---|---|
| All three detectors with their definitions | Done: detectors, `definitions.json`, `GUIDE_SIGNALS.md` entries, golden cases (3, 4, 3); both invariants hold in `dns_registration.go` and `widgets_ads.go:39-61` |
| Audit of the three on a sample | Missing |
| `make check` green, pushed to `main` | Done for the push (`adacbe9`); the spec still says not pushed (finding 3) |
| C11 set; phase README and master checklist updated | Missing: C11 still In progress |

**Master checklist and parity:** statuses agree with the specs, apart from 2a still listing parallel detection (finding 13) and C16 placement (finding 20). 3a is In progress with the D1 deletion still unconfirmed, as `GUIDE_DEPLOYMENT.md:71` says.

## Inputs for the next sub-phase

- Fix findings 1 and 2 first: every worker's gate fails in its worktree, and Codex workers miss the spend and privacy rules.
- Before closing 1b, bring its spec up to `adacbe9` and add a crawl test for the redirect rule.
- Read as a newcomer: the three Start here files do lead to the current work, but the 1b and 1c specs then point at a working tree that no longer has changes.
