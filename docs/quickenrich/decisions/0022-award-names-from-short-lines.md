# Awards also come from short page lines that name an award with a year

Status: Accepted. Supersedes the "never from free-text sentences" part of [0003](0003-awards-precise-from-toms-list.md); the rest of 0003 stands.

## Context

* **Tom's list caps recall far below what sites claim**: on the 2,081-site `model-ladder` audit, the judges found 281 award names on random sites and the rules found 31 (11%). Most claims are local or trade awards no list will hold, written as a short line such as "2024 ASLRRA Veterans Engagement Award" or "Outstanding NZ Food Producer Awards 2023". 0003 dropped all free-text names because the old medium-confidence text finds were mostly wrong.

## Decision

* **A short line can name an award**: a Markdown line of 140 characters or fewer on the home or about page, with no link, no more than one pipe and no jury, nomination, shortlist, sponsor or "powered by" wording, is read with the named badge rules (`awards.named_line`, `internal/detect/trust_awards_lines.go`).
* **A year is required in the name**, the name may not hold a month or ©, and a line that already holds a dictionary or listed award adds no second name.
* **Everything else in 0003 stands**: always high confidence, Tom's list and the dictionary first, badges as before, no LLM fallback, sentences over 140 characters never read.

## Consequences

* On the even half of `model-ladder` (the tuning half), precision 72% to 76% and recall 13% to 19%; on the held-out odd half, precision 42% to 41% and recall 9% to 16%; on the second held-out set (`batch10k-fixed-20261117`, sites not in `model-ladder`), 2 of 6 to 4 of 12 right.
* Line names are reported as written ("2024 aslrra veterans engagement award"), lowercase, next to list names.
* Seven golden cases that expected nothing from short lines now expect the named award; long sentences, link lines and shortlisted lines still give nothing.

## Options considered

* **Keep 0003 as is**: rejected; precision does not drop with the line rule, and recall nearly doubles.
* **Read every sentence**: rejected; that is the medium-confidence text Tom judged poor.
* **Short lines with a year, high only** (chosen).
