# A push to main publishes both images and deploys to the VPS and the crawler box

Status: Accepted

Date: 2026-11-04.

## Context

* **Two boxes, updated by hand**: from 2026-10-31 a push published the images, but the VPS and the crawler box each pulled them by hand, so a rule fix reached a running batch late.

## Decision

* **One workflow**: a push to `main` builds the crawler and browser images to GHCR, then deploys the commit to the VPS and the QuickEnrich crawler box.
* **Forced-command SSH**: each box's deploy key runs only `scripts/server-deploy.sh`, which pulls the tagged images and waits for `/healthz`.
* **`make check` is the only gate** before a push ([0002](0002-docs-follow-maestro-service.md)).

## Consequences

* A fix is live minutes after the push; running batches resume and use the new detector for later sites.
* A broken push reaches production; rollback re-runs an older workflow run.

## Options considered

* **Deploy by hand**: rejected; slow.
* **Pull requests and review before deploy**: rejected; speed first.
* **Deploy on push** (chosen).

## Evidence

* `6540b7d` publish images to GHCR (2026-10-31).
* `dfee233` deploy to the VPS (2026-11-04); `a59ff91` deploy to the crawler box (2026-11-04).
