# Spikes

Throwaway tests and experiments live here. A spike answers one question fast: does this API work, is this library fast enough, what does this response look like.

- Name it `SPIKE-NNN-<slug>.md` with the next number, plus a `SPIKE-NNN-<slug>/` folder if it has scripts or output. Start with the question and end with what you found, in one line, so nobody reruns it.
- Nothing depends on a spike. No code, test, doc or router row may import or link to one.
- Agents never read this folder for routine work. Open it only when asked about a past experiment.
- A finished spike is history: cite it, don't extend it. Delete one freely if the answer no longer matters.
- Anything that becomes real moves to `docs/research/` (a finding), `docs/decisions/` (a decision) or the code itself.
- No personal contact data, secrets or real client data in a spike.
