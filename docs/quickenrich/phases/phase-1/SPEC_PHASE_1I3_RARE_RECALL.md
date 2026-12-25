# 1i3 Rare signal recall

Status: Done. Work ID `1i3-rare-recall`. Parity: C10.

## Goal

Raise recall on signals the judges found often but the rules almost never fired on, keeping precision at 80% or more.

## Scope

| Signal | Gap | Fix |
| --- | --- | --- |
| `ats_vendor` | Only 11 ATS hosts known; the judges found ATS links on 58 sites | 41 more ATS hosts and the WP Job Manager and WP Job Openings plugins, in links and page code |
| `has_academy` | Only `/academy` paths and `academy.` subdomains | Academy words in 7 languages, Schulungen and Seminare, as own non-home links; schools, awards, military and history pages denied |
| `has_persona_pages` | Only role URL slugs | Two or more "For X" links in 10 languages where one X names a job role |
| `has_api_docs` | No anchor rule | API and developer documentation anchors in 5 languages, job anchors denied |
| `has_mobile_app` | App mentions phrased outside the known list | More "download the app" and "mobile application" phrases; still needs an app-store word nearby |
| `has_comparison_pages` | 4 of 6 misses on uncrawled blog posts, 2 one-off URL shapes | No change |

- Not used for `has_academy`: course words (courses, cursos, corsi, kursy, formations, e-learning, masterclass). On model-ladder they were wrong about 3 times in 4: schools and course sellers list courses without running an academy for customers.
- `ats_vendor` scoring: the model-ladder judges could only pick vendors the detector produced at judging time and answered `other` for every other ATS (51 of 58). A detected vendor outside that vocabulary is scored as `other` here. `quickenrich-audit check` does not do this yet, so it scores every new vendor as wrong.

## Crawl gaps (not fixed here)

| Signal | Where the missed evidence sits |
| --- | --- |
| `has_comparison_pages` | Blog posts ("Thicket vs BrandShield", "Treatwell vs. Relax-therapy") |
| `has_academy` | Course and training pages the crawl does not select |
| `has_mobile_app` | App pages and footers of pages not fetched |

## Scores

Model-ladder, before (8c08759) and after, both halves; `has_mobile_app` also on the fresh batch10k sites (569 outside model-ladder).

| Signal | Precision | Recall | Even, odd precision after |
| --- | --- | --- | --- |
| `ats_vendor` | 100% to 91% | 10% to 69% | 94%, 88% |
| `has_academy` | 100% to 83% | 3% to 25% | 80%, 85% |
| `has_persona_pages` | 100% to 100% | 25% to 75% | 100%, 100% (8 items) |
| `has_api_docs` | 67% to 71% | 50% to 63% | 75%, 67% (8 items) |
| `has_mobile_app` | 84% to 83% | 46% to 48% | 85%, 81%; fresh 81% to 81%, recall 81% to 81% |
| `has_careers_page` | 88% to 88% | 80% to 81% | 88%, 88% |
| `has_comparison_pages` | 100% | 45% | unchanged |

- `has_api_docs` stays under 80% on 8 judged items; both wrong finds are `/developer` paths that predate this change.

## Invariants the tests hold

- Golden cases for each rule, with negatives: `academy-air-force`, `api-docs-developer-job`, `personas-sale-and-rent`.

## Exit checklist

- [x] Misses read per signal, crawl gaps listed.
- [x] Precision 80% or more on both halves where the sample allows; `has_mobile_app` unchanged on the fresh set.
- [x] Golden cases green, `make check` green, pushed.
