# Signals, audit runs and saved batches live in self-hosted Postgres, not D1

Status: Accepted

Date: 2026-11-20.

## Context

* **D1 held the tracker and audits**: the signal tracker (2026-11-03) and audit runs (2026-11-10) were in D1 databases, and raw scrapes in a second D1, `quickenrich-scrapes`.
* **Saved batches were next**: 1d keeps every site and signal value of a 10k batch for the dashboard. The commit records no further reason.

## Decision

* **One Postgres on the VPS** holds signals, audit runs and saved batches.
* **Never public**: the Worker reaches it through Hyperdrive and a Cloudflare Tunnel; scripts use the tailnet.
* **Backups**: nightly `pg_dump` to R2.
* **D1 is retired**: the D1 databases are deleted once the move is confirmed.

## Consequences

* The VPS is now part of the dashboard's uptime.
* Schema lives in `dashboard/migrations/`, applied with `scripts/db-migrate.sh`.

## Options considered

* **Stay on D1**: rejected; the reason was not recorded.
* **Self-hosted Postgres** (chosen).

## Evidence

* `f9c917e` D1 signal tracker (2026-11-03); `4d4b48e`, `28e00d2` audits in D1 (2026-11-10, 2026-11-11).
* `11f2b7d` "move signals, audits and batches from D1 to self-hosted Postgres" (2026-11-20).
