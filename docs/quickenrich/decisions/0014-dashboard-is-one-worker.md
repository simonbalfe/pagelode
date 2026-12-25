# The dashboard is one read-only Cloudflare Worker app, not served by the Go API

Status: Accepted

Date: 2026-11-10.

## Context

* **Three surfaces**: the batch viewer was served by the Go API, the signal tracker was a separate Worker (`signals-site`), and audit runs had their own store. Three places to look for one run.

## Decision

* **One Worker, one key**: `dashboard/` is a React app served by the `quickenrich-signals` Worker, with Signals, Audits and Batches views.
* **The Worker proxies batch reads** to the API; the Go API no longer serves the dashboard.
* **The dashboard writes nothing**: edits go through `psql` or the save scripts.

## Consequences

* The dashboard deploys apart from the images, with `bun run deploy`.
* The Go API stays a crawl API only.

## Options considered

* **Serve from the Go API**: tried on 2026-10-31; replaced so signals and audits sit beside batches behind one login.
* **One Worker** (chosen).

## Evidence

* `3224e11` dashboard served from the API (2026-10-31).
* `de7ede3` "unify signals, audits and batches in one Worker-hosted app" (2026-11-10).
* `6fb6117`, `28e00d2` merge `signals-site` and the audit store into `dashboard/` (2026-11-11).
