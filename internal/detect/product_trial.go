package detect

import (
	"regexp"

	"github.com/simonbalfe/pagelode/internal/model"
)

var (
	freeTrialText  = regexp.MustCompile(`\bfree\s+trial\b|\b\d+[\s-]days?\s+(free\s+)?trial\b|\btry\s+(it\s+)?(for\s+)?free\b|\bstart\s+(your\s+|a\s+)?free\s+trial\b|\bfree\s+for\s+\d+\s+days\b|\b(kostenlos|gratis)\s+(testen|ausprobieren|proberen|uitproberen)\b|\b(?:kostenlose[nr]?|gratis)\s+testphase\b|\btestphase\s+(?:starten|beginnen|sichern)\b|\bprobeabo\b|\bproefperiode\b|\bgratis\s+proef\w*\b|\bessai\s+gratuit\b|\bessayer\s+gratuitement\b|\bp[eé]riode\s+d.essai\b|\bprueba\s+(gratis|gratuita)\b|\bteste\s+gr[aá]tis\b|\bper[ií]odo\s+de\s+(teste|prueba)\b|\bprova\s+(gratuita|gratis)\b|\bgratis\s+prøve\w*\b|\bprøveperiode\b|\bprovperiod\b|\bücretsiz\s+deneme\b|\bdarmowy\s+okres\s+próbny\b`)
	noCardText     = regexp.MustCompile(`\bno credit card (required|needed)\b`)
	riskFreeLead   = regexp.MustCompile(`risk[\s-]*$|risk[\s-]free\s+$`)
	trialLegalPath = regexp.MustCompile(`terms|agreement|conditions|legal|privacy|polic|eula|disclaimer`)
)

func trialOffer(text string, start int, end int) bool {
	return notQuestion(text, start, end) && !riskFreeLead.MatchString(text[max(start-12, 0):start])
}

func detectFreeTrial(snapshot model.Snapshot, findings *Findings) {
	for _, page := range sitePages(snapshot, model.PageHome, model.PageProducts, model.PagePricing) {
		if trialLegalPath.MatchString(linkPath(pageURL(page))) {
			continue
		}
		text := pageText(page)
		hit, ok := findWhere(text, freeTrialText, trialOffer)
		if !ok {
			continue
		}
		proofs := []model.Proof{hitProof("trial.free_trial_text", pageURL(page), hit)}
		if support, ok := find(text, noCardText); ok {
			proofs = append(proofs, hitProof("trial.no_card_text", pageURL(page), support))
		}
		setTrue(findings, "has_free_trial", model.ConfidenceMedium, model.MethodText, proofs...)
	}
}
