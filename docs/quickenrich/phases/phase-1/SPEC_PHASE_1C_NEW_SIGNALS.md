# 1c New signals

Status: In progress. Work ID `1c-new-signals`. Parity: C11.

## Goal

Three signals buyers and Tom asked for, scored by the 1a audit like every other signal.

## Already shipped (do not rebuild)

| Piece | Where |
| --- | --- |
| All three detectors, their definitions, `GUIDE_SIGNALS` entries and golden cases (`domain_age` 3, `has_google_reviews` 4, `ad_library_ads` 3) | adacbe9 |

## Scope

| Signal | Asked by | What it is | Where |
| --- | --- | --- | --- |
| `domain_age` | Buyer (Mitchell Keller) | The date the registered domain was first registered, `YYYY-MM-DD`: RDAP first, the first Wayback capture as fallback | `internal/crawl/registration.go`, `internal/fetch/registry.go`, `internal/detect/dns_registration.go` |
| `has_google_reviews` | Tom; replaces the spec's `has_google_maps_reviews` | Google review widgets and review links; map embeds and directions links never count | `internal/detect/reviews_google.go` |
| `ad_library_ads` | Buyer (Mitchell Keller) | Meta ad library ads that link to the company's own domain, searched only for sites with the Meta tag on the home page | `internal/crawl/ad_library.go`, `internal/fetch/ad_library.go` |

Each gets a row in `detect.Attributes`, a definition in `internal/audit/definitions.json`, and its entry in [GUIDE_SIGNALS](../../guides/GUIDE_SIGNALS.md).

## Out of scope

- Google and LinkedIn ad libraries; Meta only.
- RDAP and Wayback rate limits at 30M scale: 2b2.

## Cost

- `ad_library_ads`: sites without the Meta tag on the home page cost nothing. A site with it costs one proxied ad library search, plus one proxied facebook.com home page fetch when a new session starts (sessions are pooled, one per `PAGELODE_AD_LIBRARY_CONCURRENCY` slot). Up to 3 attempts, so 1 to 6 proxy requests per site, 1 in the common case.
- `domain_age`: one RDAP call per live site, plus one Wayback call when RDAP has no date. Both are direct, free and unproxied.
- Simon approves proxy spend at volume.

## Invariants the tests hold

- `domain_age` is null with `registration_not_found` when both lookups fail; never a guessed date.
- `ad_library_ads` is `[]` only when the search ran and found no matching ad; a failed search is null with `ad_library_failed`.

## Exit checklist

- [x] All three detectors with their definitions
- [ ] The [1e run](SPEC_PHASE_1E_SECOND_10K_RUN.md) scores the three; each at `working` health or this spec says why not
- [x] `make check` green, pushed to `main`
- [ ] C11 set in the parity file; phase README and master checklist updated
