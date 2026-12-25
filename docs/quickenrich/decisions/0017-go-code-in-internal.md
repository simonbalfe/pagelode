# Go code lives in internal packages behind thin cmd binaries; no pkg/

Status: Accepted

Date: 2026-11-11.

## Context

* **PageLode exported its packages**: it moved them to the module root, then to `pkg/`, so other projects could import them. The fork has no importers, and one CLI package held parsing, config, the API and wiring.

## Decision

* **`internal/<package>`, one job each**: config, pipeline, api, apiclient, fetch, browser, crawl, links, detect, textmatch, llm, audit, store.
* **`cmd/<binary>` holds flags and dispatch only**: `pagelode-quickenrich` and `quickenrich-audit`.
* **No `pkg/`** and no new top-level folders without updating the layout.

## Consequences

* A change lands in one package, and nothing outside the module can depend on it.
* Reusing code from PageLode is a copy, not an import.

## Options considered

* **Keep PageLode's `pkg/`**: rejected; no outside importers.
* **`internal/` plus thin `cmd/`** (chosen).

## Evidence

* `e31801d`, `f6d3501` PageLode's public packages and `pkg/` (2026-10-20).
* `6fb6117` "move packages to internal/, split cmd/" (2026-11-11).
