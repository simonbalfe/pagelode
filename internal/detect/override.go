package detect

import "strings"

func (f *Findings) Remove(attribute string) {
	delete(f.values, attribute)
	delete(f.unknown, attribute)
}

func CertMentions(text string) []string {
	folded := strings.ToLower(text)
	var names []string
	for _, rule := range certRules {
		if rule.Text.MatchString(folded) || rule.Badge != nil && rule.Badge.MatchString(folded) {
			names = append(names, rule.Name)
		}
	}
	return names
}
