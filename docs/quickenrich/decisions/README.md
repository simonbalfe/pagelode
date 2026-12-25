# Decisions

Short records of real decisions. Don't rewrite an accepted one; supersede it with a new one.

| ADR | Decision | Status |
|---|---|---|
| [0001](0001-adopt-phase-documentation-flow.md) | Work is tracked in `docs/phases/` | Partly superseded by 0002 |
| [0002](0002-docs-follow-maestro-service.md) | Docs, agent rules, skills and the master and worker model follow maestro-service one to one | Partly superseded by 0019 |
| [0003](0003-awards-precise-from-toms-list.md) | Awards come only from Tom's list, the dictionary and badges, always high confidence, with no LLM fallback | Partly superseded by 0022 and 0023 |
| [0004](0004-fork-pagelode-for-the-spec.md) | Build on a fork of PageLode, cut down to the QuickEnrich spec | Accepted |
| [0005](0005-one-node-browser-service.md) | Every browser runs in one Node browser service; the Go side drives none | Accepted |
| [0006](0006-lightpanda-before-patchright.md) | Lightpanda renders a page before Patchright Chrome | Accepted |
| [0007](0007-crawl-output-is-files.md) | Crawl and detect output is JSONL or Parquet files plus zstd HTML, not a database | Accepted |
| [0008](0008-rules-first-then-llm.md) | Rules decide first; the LLM runs only where rules can't decide | Accepted |
| [0009](0009-rule-tagged-evidence.md) | Every value carries rule-tagged evidence, and every null a reason | Accepted |
| [0010](0010-cut-signals-that-repeat-or-miss.md) | Drop a signal that repeats another, scores low, or QuickEnrich already holds | Accepted |
| [0011](0011-bound-each-site-over-spec-retries.md) | Bound each site's time instead of following the spec's retries | Accepted |
| [0012](0012-audit-with-two-judges-and-golden-cases.md) | Accuracy is measured by two blind AI judges plus free golden-case checks | Accepted |
| [0013](0013-llm-through-subscriptions.md) | LLM calls run through Simon's subscriptions; no OpenRouter spend | Accepted |
| [0014](0014-dashboard-is-one-worker.md) | The dashboard is one read-only Cloudflare Worker app, not served by the Go API | Accepted |
| [0015](0015-postgres-replaces-d1.md) | Signals, audit runs and saved batches live in self-hosted Postgres, not D1 | Accepted |
| [0016](0016-push-to-main-deploys.md) | A push to main publishes both images and deploys to the VPS and the crawler box | Accepted |
| [0017](0017-go-code-in-internal.md) | Go code lives in internal packages behind thin cmd binaries; no pkg/ | Accepted |
| [0018](0018-gate-page-regexes-with-textmatch.md) | Whole-page regexes run only when their required literals are present | Accepted |
| [0019](0019-fixes-in-their-phase-platform-track.md) | Bugs and fixes live in the phase they relate to, platform work in a Platform track, and GitHub issues are not used | Accepted |
| [0020](0020-proxy-only-after-a-block.md) | Company sites are fetched direct; the proxy is a fallback after a block | Accepted |
| [0021](0021-runs-save-themselves-through-r2.md) | Finished batches and audit runs save themselves through R2; the VPS loads them into Postgres | Accepted |
| [0022](0022-award-names-from-short-lines.md) | Awards also come from short page lines that name an award with a year | Accepted |
| [0023](0023-awards-llm-decision.md) | Awards gain an LLM decision step that adds verified names to the rule list | Accepted |
