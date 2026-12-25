package detect

import (
	"strings"

	"github.com/simonbalfe/pagelode/internal/model"
	"github.com/simonbalfe/pagelode/internal/quickenrich/textmatch"
)

type vendorNeedles struct {
	Name    string
	Needles []string
}

type signature struct {
	vendor  string
	pattern textmatch.Pattern
}

func signatures(pairs ...string) []signature {
	list := make([]signature, 0, len(pairs)/2)
	for i := 0; i+1 < len(pairs); i += 2 {
		expression := `(?i)` + pairs[i+1]
		list = append(list, signature{vendor: pairs[i], pattern: textmatch.MustCompile(expression)})
	}
	return list
}

type signatureHit struct {
	vendor  string
	snippet string
	matched string
}

func matchSignatures(corpus string, list []signature) []signatureHit {
	var hits []signatureHit
	folded := textmatch.Fold(corpus)
	for _, sig := range list {
		location := sig.pattern.FindStringIndex(corpus, folded)
		if location == nil {
			continue
		}
		hits = append(hits, signatureHit{vendor: sig.vendor, snippet: snippet(corpus, location[0], location[1]), matched: corpus[location[0]:location[1]]})
	}
	return hits
}

func (h signatureHit) proof(rule string, url string) model.Proof {
	return proof(rule, url, h.snippet, h.matched)
}

func containsBounded(text string, needle string) bool {
	for offset := 0; offset <= len(text); {
		index := strings.Index(text[offset:], needle)
		if index < 0 {
			return false
		}
		index += offset
		if index == 0 || needle == "" || !wordByte(needle[0]) || !wordByte(text[index-1]) {
			return true
		}
		offset = index + 1
	}
	return false
}

func wordByte(b byte) bool {
	return b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z' || b >= '0' && b <= '9'
}
