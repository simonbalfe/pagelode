package detect

import "github.com/simonbalfe/pagelode/internal/model"

var academyRule = linkRule{
	name:       "academy",
	subdomains: []string{"academy", "akademie"},
	paths:      []string{"/academy", "/akademie", "/akademi", "/academie", "/academia", "/accademia", "/akademia", "/schulungen", "/seminare"},
	anchors: words(
		"academy", "akademie", "akademi", "académie", "academia", "accademia", "akademia",
		"learning center", "learning centre", "schulungen", "seminare",
	),
	denyAnchor: words("academies", "school", "schools", "christian", "montessori", "nursery", "preschool", "awards", "award", "police", "military", "naval", "air force", "school district", "high school", "charter", "music", "música", "musica", "musik", "history", "era", "finance", "magnet", "magnets", "daycare", "child care", "childcare", "garden", "kindergarten", "tagungen"),
}

func (inv inventory) academy() {
	result := &tally{}
	for _, link := range inv.snapshot.Links {
		confidence, hit, ok := academyRule.match(link, inv.domain)
		if !ok || hit.kind == "anchor" && (!ownLink(link, inv.domain) || linkURLPath(link) == "" || documentFile.MatchString(linkURLPath(link))) {
			continue
		}
		if result.add(confidence, model.MethodLink, academyRule.proof(link, hit)) {
			result.value = linkURL(link)
		}
	}
	result.set(inv.findings, "has_academy")
}
