# Whole-page regexes run only when their required literals are present

Status: Accepted

Date: 2026-11-04.

## Context

* **Regexes ran on every page**: page-wide regexes (block signatures, cookie-banner text, rule patterns) ran on every fetched page, though most pages hold none of their words. At 30M sites that is CPU paid for nothing.

## Decision

* **Use `internal/textmatch` for any regex over a whole page**: it derives each regex's required literals and skips the regex when the folded text lacks them.
* **Parse each page once**: the parsed document and page text are reused by every step.

## Consequences

* Detection output is unchanged; crawl and detect use less CPU per site.
* A new page-wide rule goes through `textmatch`, not a bare `regexp`.

## Options considered

* **Plain `regexp` everywhere**: rejected; CPU cost at 30M sites.
* **Literal-gated regexes** (chosen).

## Evidence

* `090c64a` pprof listener (2026-11-04); `3b45cc4` "gate page-wide regexes on required literals and parse each page once" (2026-11-04).
* `8503875` (2026-10-31), `ffadadf`, `c620ddb` (2026-11-11).
