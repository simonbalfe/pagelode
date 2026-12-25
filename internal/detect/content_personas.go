package detect

import (
	"regexp"
	"strings"

	"github.com/simonbalfe/pagelode/internal/model"
)

const (
	maxRoleSlugWords     = 3
	minTeamFunctionRoles = 5
	personaTeamsRoot     = "teams"
	personaHubSeparator  = "-for-"
)

var (
	personaRoots     = map[string]bool{"for": true, "solutions": true, "teams": true, "roles": true, "personas": true}
	personaRoleHubs  = map[string]bool{"by-role": true, "by-persona": true, "by-team": true, "by-job": true}
	personaRoleNouns = map[string]bool{
		"teams": true, "developers": true, "engineers": true, "marketers": true, "managers": true, "designers": true,
		"founders": true, "agencies": true, "freelancers": true, "creators": true, "bloggers": true, "recruiters": true,
		"owners": true, "accountants": true, "analysts": true, "executives": true, "leaders": true,
	}
	personaAnchor         = regexp.MustCompile(`^\s*(?:for|für|fuer|para|pour|voor|per|dla|för|til)\s+(?:the\s+|les\s+|des\s+|los\s+|las\s+|os\s+|as\s+|den\s+|die\s+)?(\pL[\pL&/' -]{2,30}?)\s*$`)
	personaJobRole        = regexp.MustCompile(`(?i)(?:^|[^\pL])(?:physicians?|doctors?|ärzte|aerzte|zuweiser|médecins|medicos|médicos|medici|artsen|attorneys?|lawyers?|avocats|abogados|advogados|anwälte|teachers?|professores|profesores|enseignants|lehrer|docenten|insegnanti|nurses?|pharmacists?|apotheker|dentists?|zahnärzte|therapists?|architects?|architekten|architectes|arquitectos|designers?|engineers?|ingenieure|developers?|entwickler|marketers?|accountants?|controllers?|auditors?|audit professionals|recruiters?|hr teams?|managers?|executives?|founders?|entrepreneurs?|unternehmer|agencies|contractors?|installers?|installateure|retailers?|händler|veterinarians?|tierärzte|coaches|trainers?)(?:$|[^\pL])`)
	personaAudienceDeny   = regexp.MustCompile(`(?i)^(?:sale|rent|lease|men|women|kids|children|child|baby|babies|him|her|home|homes|you|me|us|all|everyone|free|more|details|info|information|less|now|today|business|businesses|enterprise|individuals|families|family|pets?|dogs?|cats?|girls|boys|ladies|gentlemen|venda|aluguel|louer|vendre|miete|kauf|verkauf)$|\b(?:sale|rent|lease)\b`)
	personaAmbiguousNouns = map[string]bool{"teams": true}
	personaRoles          = map[string]bool{
		"marketers": true, "marketing": true, "marketing-teams": true, "sales": true, "sales-teams": true, "developers": true,
		"engineers": true, "engineering": true, "engineering-teams": true, "product-teams": true, "product-managers": true,
		"designers": true, "founders": true, "agencies": true, "hr": true, "hr-teams": true, "recruiters": true, "finance": true,
		"finance-teams": true, "accountants": true, "it": true, "it-teams": true, "security": true, "security-teams": true,
		"support": true, "support-teams": true, "customer-success": true, "operations": true, "revops": true, "executives": true,
		"ceos": true, "cfos": true, "ctos": true, "cmos": true, "managers": true, "analysts": true, "data-teams": true,
		"legal": true, "legal-teams": true, "procurement": true, "full-stack": true, "freelancers": true, "creators": true, "leaders": true,
		"human-resources": true, "platform-engineering": true, "design-engineering": true,
	}
)

type personaHit struct {
	role     string
	function bool
	direct   bool
}

type personaFound struct {
	hit   personaHit
	proof model.Proof
}

func (inv inventory) personaPages() {
	var found []personaFound
	seen := map[string]bool{}
	for _, link := range inv.snapshot.Links {
		if !ownLink(link, inv.domain) || contactLink(link) {
			continue
		}
		hit, ok := personaMatch(linkURLPath(link))
		if !ok || seen[hit.role] {
			continue
		}
		seen[hit.role] = true
		found = append(found, personaFound{hit: hit, proof: linkProof(link, "personas.role_path", hit.role)})
	}
	found = append(found, inv.personaAnchors(seen)...)
	setPersonaPages(inv.findings, dropTeamFunctions(found))
}

func (inv inventory) personaAnchors(seen map[string]bool) []personaFound {
	var found []personaFound
	targets := map[string]bool{}
	for _, link := range inv.snapshot.Links {
		if !ownLink(link, inv.domain) || contactLink(link) {
			continue
		}
		match := personaAnchor.FindStringSubmatch(linkAnchor(link))
		if match == nil || personaAudienceDeny.MatchString(match[1]) {
			continue
		}
		role, target := strings.TrimSpace(match[1]), urlKey(linkURL(link))
		if seen[role] || targets[target] {
			continue
		}
		seen[role], targets[target] = true, true
		found = append(found, personaFound{hit: personaHit{role: role}, proof: linkProof(link, "personas.role_anchor", strings.TrimSpace(match[0]))})
	}
	if len(found) < 2 {
		return nil
	}
	for _, item := range found {
		if personaJobRole.MatchString(item.hit.role) {
			return found
		}
	}
	return nil
}

func dropTeamFunctions(found []personaFound) []personaFound {
	functions := 0
	for _, item := range found {
		if item.hit.function {
			functions++
		}
	}
	if functions >= minTeamFunctionRoles {
		return found
	}
	var kept []personaFound
	for _, item := range found {
		if !item.hit.function {
			kept = append(kept, item)
		}
	}
	return kept
}

func setPersonaPages(findings *Findings, found []personaFound) {
	direct := false
	for _, item := range found {
		direct = direct || item.hit.direct
	}
	confidence := model.ConfidenceHigh
	switch {
	case len(found) >= 2:
	case len(found) == 1 && direct:
		confidence = model.ConfidenceMedium
	default:
		return
	}
	result := &tally{}
	for _, item := range found {
		result.add(confidence, model.MethodLink, item.proof)
	}
	result.set(findings, "has_persona_pages")
}

func personaMatch(path string) (personaHit, bool) {
	segments := strings.Split(strings.Trim(path, "/"), "/")
	if len(segments) == 0 || articleFolders[segments[0]] {
		return personaHit{}, false
	}
	for index, segment := range segments {
		if index > 2 {
			break
		}
		hit := personaHit{}
		switch {
		case personaRoots[segment] && index+1 < len(segments):
			hit.role = strings.TrimPrefix(segments[index+1], "for-")
			hit.direct = segment == "for"
			if personaRoleHubs[hit.role] && index+2 < len(segments) {
				hit.role = segments[index+2]
			}
			hit.function = segment == personaTeamsRoot
		case strings.HasPrefix(segment, "for-"):
			hit.role = strings.TrimPrefix(segment, "for-")
			hit.direct = true
		}
		if roleSlug(hit.role) {
			hit.function = hit.function && !personNounSlug(hit.role)
			return hit, true
		}
	}
	return personaHit{}, false
}

func roleSlug(slug string) bool {
	if personaRoles[slug] {
		return true
	}
	if at := strings.LastIndex(slug, personaHubSeparator); at >= 0 {
		slug = slug[at+len(personaHubSeparator):]
		if personaRoles[slug] {
			return true
		}
	}
	words := strings.Split(slug, "-")
	return len(words) > 1 && len(words) <= maxRoleSlugWords && personaRoleNouns[words[len(words)-1]]
}

func personNounSlug(slug string) bool {
	words := strings.Split(slug, "-")
	last := words[len(words)-1]
	return len(words) <= maxRoleSlugWords && personaRoleNouns[last] && (len(words) > 1 || !personaAmbiguousNouns[last])
}
