# Awards gain an LLM decision step that adds verified names to the rule list

Status: Accepted. Supersedes the "No LLM fallback for awards" part of [0003](0003-awards-precise-from-toms-list.md); the rest of 0003 and all of [0022](0022-award-names-from-short-lines.md) stand.

## Context

* **The rules cap awards recall near 20%**: on the 2,081-site `model-ladder` audit, a third opinion (claude-code/opus) on the odd-half misses found 61 real awards the rules missed, most of them local, trade or non-English awards no list holds. The same verified-quote LLM step already lifts `customer_names` recall from 7% to 55% at 98% adjudicated precision.

## Decision

* **The snippet decisions step asks for awards too** (`internal/llm/decide_awards.go`, `--llm` only): award-word lines and image descriptions from the home, about and award pages (3,000 chars) go to the model, which names at most 5 awards the company itself won.
* **A name is added only when verified**: its verbatim quote must hold the name; names with no award body or programme, names over 8 words, names already covered by a rule name, and quotes naming a client's award, a student contest or a ranking sales promise are dropped. The rule list is kept; the LLM only adds.
* **Every value stays high confidence**, as 0003 asks; LLM names carry an `llm.awards` proof.

## Consequences

* On the 486 `model-ladder` sites with award words, rules only to rules plus the LLM (final pass, with the client, student-contest and ranking-promise filter), even | odd half: judged precision 80% to 82% | 53% to 60%, adjudicated by opus 94% to 96% | 91% to 91%, recall 21% to 30% | 17% to 24%. The pass before that filter scored 77% | 58% judged and 96% | 88% adjudicated; most even-half LLM "errors" are real awards the judges left out.
* LLM spend per site rises slightly (one more section in the existing decision call); runs without `--llm` are unchanged.

## Options considered

* **Keep no LLM fallback**: rejected; recall stays near 20% while the verified step keeps adjudicated precision above 85%.
* **Let the LLM replace the rule list**: rejected; the rules are precise, and Tom's list names stay the vocabulary.
* **Verified LLM names added to the rules, at most 5** (chosen).
