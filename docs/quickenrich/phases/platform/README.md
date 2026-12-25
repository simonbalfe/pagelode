# Platform track

Infra, auth, cloud setup, deploys and databases: work that serves every phase and that Tom and buyers never see ([ADR 0019](../../decisions/0019-fixes-in-their-phase-platform-track.md)). Each item is `PL<n>`; a spec, when one is needed, is `SPEC_PLATFORM_PL<N>_<NAME>.md` in this folder. A bug or fix in a signal or the audit goes in its phase instead.

## Items

| # | Item | Focus | Spec | Status |
|---|---|---|---|---|
| PL2 | Automatic save | Finished batches and audit runs upload to R2, load into Postgres and clean up their local files | [Spec](SPEC_PLATFORM_PL2_AUTO_SAVE.md) | Done (3ae05b4) |
| PL1 | Postgres in place of D1 | `quickenrich-signals` and `quickenrich-scrapes` move from D1 to self-hosted Postgres behind Hyperdrive, with nightly backups to R2; the D1 databases are deleted once confirmed ([ADR 0015](../../decisions/0015-postgres-replaces-d1.md)) | None | Done (03493d0) |
