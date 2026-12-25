# Awards come only from Tom's list, the dictionary and badges, always high confidence, with no LLM fallback

Status: Partly superseded by [0022](0022-award-names-from-short-lines.md) and [0023](0023-awards-llm-decision.md)

## Context

* **Medium-confidence awards were mostly wrong**: on the Nov 17 export of the 10k batch, Tom found the high-confidence awards good and the medium ones poor, and said he would rather have awards "accurate and incomplete". On Nov 12 he sent `company_awards_search_terms_v2.csv`, 1,286 named awards, to search for; the detector knew 18.

## Decision

* **Awards are reported only at high confidence**: a name from a badge (alt, title, aria-label), or a name from the built-in dictionary or Tom's list found in page text with a year within 30 characters. Anything weaker is dropped, not reported at medium.
* **Tom's list is the award vocabulary**: `internal/detect/award_terms.csv` is a copy of [his file](../reference/company_awards_search_terms_v2.csv); one-word terms and terms he marked as needing context count only in a badge.
* **No LLM fallback for awards**: the extraction fallback asks only about `integration_names`.

## Consequences

* Fewer awards per site, each one checkable against a known name.
* Recall now depends on Tom's list; a missing award is fixed by adding it to his file and copying it in again.
* The LLM extraction prompt is shorter, since awards and `does_philanthropy` (dropped the same day, at Tom's request) are gone.

## Options considered

* **Keep medium text finds and let buyers filter on confidence**: rejected; Tom judged medium as wrong, and a wrong value costs more than a missing one.
* **Keep the LLM fallback for recall**: rejected; it set medium-confidence names Tom did not trust.
* **Tom's list plus a required year in text, high only** (chosen).
