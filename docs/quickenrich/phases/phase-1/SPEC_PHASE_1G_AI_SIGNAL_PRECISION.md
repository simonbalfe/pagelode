# 1g AI signal precision

Status: Done, except `icp_titles` (see below). Work ID `1g-ai-signal-precision`. Parity: C10.

## Goal

Lift the LLM classification signals to `working` precision (80% or more) without wrecking recall, and win back the small drop from the [2a cost cuts](../../handoffs/HANDOFF_PHASE_2A_COST_CUTS.md). Prod model: `tencent/hy4-flash`, thinking off.

## Already shipped (do not rebuild)

| Piece | Where |
| --- | --- |
| Lean input, one call, cached instructions | 60ce409 (2a) |
| `business_model`, `company_type`, `icp_titles`, `icp_regions`, `is_ai_native` prompt and title decoding; first integration filters | d546a92, add6857 |
| Service companies never AI-native; more generic integration names dropped | 53b9ddd |

## Scope

| Signal | Problem | Fix |
| --- | --- | --- |
| `business_model` | `null` for most consumer businesses (restaurants, clinics, charities): recall 69% | "Never guess" scoped to yes/no and list attributes; organisations serving individuals or the public are B2C; `null` only when the input shows nothing about the company |
| `company_type` | `null` for nonprofits and media sites | Same scoping; Nonprofit names charities, associations, clubs and churches |
| `icp_titles` | Titles copied in the site's language while judges answer in English; staff and testimonial titles; organisations and bare "customers" | Each title is `{title, source}`: an English plural title plus the exact site words, verified against the input (`bundle.source`); organisations and bare generic words dropped (`organisationTitle`); low confidence gives `[]`; at most 8 |
| `icp_regions` | `Global` from "international" or a slogan | `Global` only for worldwide service or customers on several continents |
| `is_ai_native` | "AI-powered X platform" counted as AI-native; agencies and consultancies building AI for clients | An AI-powered platform for another job is `is_ai_enabled` only, unless the AI itself is the product; `false` for service company types (`nativeNeedsProduct`) |

| `integration_names` | Generic system acronyms (HMI, PLC, DCS, MES, SIMRS), operating systems, "ERP or accounting system", the company's own connector | Dropped by `genericIntegration`; names holding a 5+ letter part of the site's domain label dropped (`ownProduct`) |

## Out of scope

- `industries_of_customers`, `icp_departments`: prompt variants and keeping only the first 2 departments traded recall for at most 3 points of precision; kept as they were.
- Judge questions (`internal/audit/definitions.json`).

## Invariants the tests hold

- `internal/llm/classify_decode_test.go`: a title is kept only with a source found in the input; organisations and generic words are dropped; low confidence gives no titles.
- `internal/llm/extract_test.go`: acronym categories, operating systems and own-label names are not integrations.
- `internal/llm/classify_decode_test.go`: a service company type is never AI-native.
- Prompt changes are scored with `detect --llm` on the model-ladder runs, even company ids for tuning, odd ids held out.

## Open

- `icp_titles` stays near 60% precision on both halves. Most remaining misses are wording the list scorer cannot match: judges answer some non-English sites in the site's language and others in English, and synonyms differ ("first-time buyers" against "first-home buyers"). Reaching 80% needs a scorer that matches meaning or one answer language in the judge question, which is the master's call.

## Exit checklist

- [x] Each Scope row shipped and scored on the even and odd halves
- [x] `integration_names` confirmed on the batch10k-fixed held-out set
- [x] `GUIDE_SIGNALS.md` and `GUIDE_PIPELINE.md` updated
- [x] `make check` green, pushed to `main`
