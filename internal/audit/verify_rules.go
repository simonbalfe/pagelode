package audit

import (
	"fmt"
	"html"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/PuerkitoBio/goquery"
	"github.com/simonbalfe/pagelode/internal/detect"
	"github.com/simonbalfe/pagelode/internal/model"
)

type verdict int

const (
	verdictVerified verdict = iota
	verdictUnverified
	verdictSkipped
	verdictMissingTrigger
)

const selectorClip = 118

type ruleStrategy func(index *sourceIndex, proof model.Proof, matched string) verdict

var ruleStrategies = map[string]ruleStrategy{
	"live.status":                  statusStrategy,
	"newsletter.footer_email_form": emailInputStrategy,
	"support_channels.chat_widget": lenientStrategy,
	"testimonials.container":       structureStrategy("[class*=testimonial], [id*=testimonial], [class*=Testimonial], [id*=Testimonial]"),
	"login.password_input":         structureStrategy("input[type=password]"),
	"case_studies.story_cards":     selectorStrategy,
	"address.jsonld_postal":        tokensStrategy,
	"address.jsonld_text_us_regex": tokensStrategy,
	"address.map_embed":            tokensStrategy,
	"phone.tel_link":               digitsStrategy,
	"phone.labelled_text":          digitsStrategy,
	"reviews.jsonld_rating":        needleStrategy("aggregaterating"),
	"technologies.wappalyzer":      lenientStrategy,
}

var (
	percentRun    = regexp.MustCompile(`(?:%[0-9a-fA-F]{2})+`)
	unicodeEscape = regexp.MustCompile(`\\u[0-9a-fA-F]{4}`)
	tokenPattern  = regexp.MustCompile(`[\pL\pN]{2,}`)
)

var absenceFamilies = map[string]bool{
	"dmarc": true, "email_provider": true, "email_gateway": true, "email_senders": true, "dns_provider": true, "domain_verifications": true, "cold_email": true,
}

func (i *sourceIndex) verify(rule string, proof model.Proof, method model.Method) verdict {
	matched := strings.TrimSpace(proof.Matched)
	if method == model.MethodDerived {
		return verdictSkipped
	}
	if matched == "" {
		family, _, _ := strings.Cut(rule, ".")
		if absenceFamilies[family] {
			return verdictSkipped
		}
		return verdictMissingTrigger
	}
	if strategy, registered := ruleStrategies[rule]; registered {
		return strategy(i, proof, matched)
	}
	return boolVerdict(i.containsAll(strings.Split(matched, " + ")))
}

func boolVerdict(found bool) verdict {
	if found {
		return verdictVerified
	}
	return verdictUnverified
}

func statusStrategy(index *sourceIndex, _ model.Proof, matched string) verdict {
	return boolVerdict(matched == fmt.Sprintf("HTTP %d", index.snapshot.Site.HTTPStatus))
}

func needleStrategy(needle string) ruleStrategy {
	return func(index *sourceIndex, _ model.Proof, _ string) verdict {
		return boolVerdict(index.contains(needle))
	}
}

func lenientStrategy(index *sourceIndex, _ model.Proof, matched string) verdict {
	if index.contains(matched) {
		return verdictVerified
	}
	return verdictSkipped
}

func tokensStrategy(index *sourceIndex, _ model.Proof, matched string) verdict {
	tokens := tokenPattern.FindAllString(normalizeSource(matched), -1)
	if len(tokens) == 0 {
		return verdictUnverified
	}
	index.build()
	for _, token := range tokens {
		if !strings.Contains(index.text, token) && !strings.Contains(index.decodedText(), token) {
			return verdictUnverified
		}
	}
	return verdictVerified
}

func structureStrategy(selector string) ruleStrategy {
	return func(index *sourceIndex, _ model.Proof, _ string) verdict {
		return boolVerdict(index.selectorMatches(selector))
	}
}

func digitsStrategy(index *sourceIndex, _ model.Proof, matched string) verdict {
	digits := digitsOnly(matched)
	if len(digits) < 7 {
		return verdictUnverified
	}
	return boolVerdict(strings.Contains(index.digitText(), digits[len(digits)-7:]))
}

func selectorStrategy(index *sourceIndex, _ model.Proof, matched string) verdict {
	selector := matched
	if len(selector) >= selectorClip {
		if cut := strings.LastIndex(selector, ","); cut > 0 {
			selector = selector[:cut]
		}
	}
	return boolVerdict(index.selectorMatches(selector))
}

func emailInputStrategy(index *sourceIndex, _ model.Proof, _ string) verdict {
	for _, document := range index.documents() {
		if document.Find("input").FilterFunction(func(_ int, input *goquery.Selection) bool { return detect.EmailInput(input) }).Length() > 0 {
			return verdictVerified
		}
	}
	return verdictUnverified
}

func (i *sourceIndex) documents() []*goquery.Document {
	if !i.docsBuilt {
		for _, page := range i.snapshot.Pages {
			for _, source := range []string{page.HTML, page.RawHTML} {
				if source == "" {
					continue
				}
				if document, err := goquery.NewDocumentFromReader(strings.NewReader(source)); err == nil {
					i.docs = append(i.docs, document)
				}
			}
		}
		i.docsBuilt = true
	}
	return i.docs
}

func (i *sourceIndex) selectorMatches(selector string) bool {
	for _, document := range i.documents() {
		if document.Find(selector).Length() > 0 {
			return true
		}
	}
	return false
}

func (i *sourceIndex) contains(matched string) bool {
	needle := normalizeSource(matched)
	if needle == "" {
		return true
	}
	i.build()
	if strings.Contains(i.text, needle) || strings.Contains(i.decodedText(), needle) {
		return true
	}
	loose := squash(needle)
	if utf8.RuneCountInString(loose) < 3 {
		return false
	}
	return strings.Contains(i.squashedText(), loose) || strings.Contains(i.squashedDecodedText(), loose)
}

func (i *sourceIndex) containsAll(parts []string) bool {
	for _, part := range parts {
		if !i.contains(part) {
			return false
		}
	}
	return len(parts) > 0
}

func (i *sourceIndex) build() {
	if !i.built {
		i.text = normalizeSource(sourceCorpus(i.snapshot))
		i.built = true
	}
}

func (i *sourceIndex) decodedText() string {
	if !i.decodedBuilt {
		i.decoded = decodeSource(i.text)
		i.decodedBuilt = true
	}
	return i.decoded
}

func decodeSource(text string) string {
	text = html.UnescapeString(text)
	text = unicodeEscape.ReplaceAllStringFunc(text, func(escape string) string {
		code, _ := strconv.ParseUint(escape[2:], 16, 32)
		return string(rune(code))
	})
	text = strings.ReplaceAll(text, `\/`, "/")
	text = percentRun.ReplaceAllStringFunc(text, func(run string) string {
		decoded, err := url.PathUnescape(run)
		if err != nil {
			return run
		}
		return decoded
	})
	return strings.ReplaceAll(text, "+", " ")
}

func (i *sourceIndex) squashedText() string {
	if !i.squashBuilt {
		i.squashed = squash(i.text)
		i.squashBuilt = true
	}
	return i.squashed
}

func (i *sourceIndex) squashedDecodedText() string {
	if !i.squashDecBuilt {
		i.squashedDec = squash(i.decodedText())
		i.squashDecBuilt = true
	}
	return i.squashedDec
}

func (i *sourceIndex) digitText() string {
	i.build()
	if !i.digitsBuilt {
		i.digits = digitsOnly(i.decodedText() + " " + i.text)
		i.digitsBuilt = true
	}
	return i.digits
}

func digitsOnly(text string) string {
	var builder strings.Builder
	for _, char := range text {
		if unicode.IsDigit(char) {
			builder.WriteRune(char)
		}
	}
	return builder.String()
}
