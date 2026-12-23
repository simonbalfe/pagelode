package fetch

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"

	"github.com/simonbalfe/pagelode/pkg/textmatch"
)

//go:embed signatures.json
var raw []byte

type Pattern struct {
	Label   string
	Vendor  string
	Value   *regexp.Regexp
	Clauses [][]string
}

func (p Pattern) Matches(text, folded string) bool {
	return textmatch.Satisfies(folded, p.Clauses) && p.Value.MatchString(text)
}

type Header struct {
	Label  string
	Vendor string
	Name   string
	Value  string
}

type HeaderMarker struct {
	Name   string
	Prefix bool
	Value  string
}

func (m HeaderMarker) Matches(name, value string) bool {
	name = strings.ToLower(name)
	if m.Prefix && !strings.HasPrefix(name, m.Name) || !m.Prefix && name != m.Name {
		return false
	}
	return m.Value == "" || strings.Contains(strings.ToLower(value), m.Value)
}

type CookieMarker struct {
	Name   string
	Prefix bool
}

func (m CookieMarker) Matches(name string) bool {
	name = strings.ToLower(name)
	if m.Prefix {
		return strings.HasPrefix(name, m.Name)
	}
	return name == m.Name
}

type AntiBotSignal struct {
	Vendor  string
	Headers []HeaderMarker
	Cookies []CookieMarker
	HTML    []string
}

type Signatures struct {
	Blocks           []Pattern
	ShortBlocks      []Pattern
	DeadTitles       []Pattern
	AntiBot          []AntiBotSignal
	VendorHints      []AntiBotSignal
	ChallengeHeaders []Header
	ChallengeURLs    []string
	ChallengeTitles  []string
}

type file struct {
	Blocks      []patternFile `json:"blocks"`
	ShortBlocks []patternFile `json:"short_blocks"`
	DeadTitles  []patternFile `json:"dead_titles"`
	AntiBot     []antiBotFile `json:"anti_bot"`
	VendorHints []antiBotFile `json:"vendor_hints"`
	Challenge   struct {
		Headers     []headerFile `json:"headers"`
		URLContains []string     `json:"url_contains"`
		Titles      []string     `json:"titles"`
	} `json:"challenge"`
}

type antiBotFile struct {
	Vendor  string       `json:"vendor"`
	Headers []markerFile `json:"headers"`
	Cookies []markerFile `json:"cookies"`
	HTML    []string     `json:"html"`
}

type markerFile struct {
	Name   string `json:"name"`
	Prefix bool   `json:"prefix"`
	Value  string `json:"value"`
}

type patternFile struct {
	Label   string `json:"label"`
	Vendor  string `json:"vendor"`
	Pattern string `json:"pattern"`
	Flags   string `json:"flags"`
}

type headerFile struct {
	Label  string `json:"label"`
	Vendor string `json:"vendor"`
	Name   string `json:"name"`
	Value  string `json:"value"`
}

func MustLoadSignatures() Signatures {
	set, err := parse(raw)
	if err != nil {
		panic(err)
	}
	return set
}

func parse(data []byte) (Signatures, error) {
	var decoded file
	if err := json.Unmarshal(data, &decoded); err != nil {
		return Signatures{}, fmt.Errorf("signatures: decode: %w", err)
	}
	blocks, err := compile(decoded.Blocks)
	if err != nil {
		return Signatures{}, err
	}
	shortBlocks, err := compile(decoded.ShortBlocks)
	if err != nil {
		return Signatures{}, err
	}
	deadTitles, err := compile(decoded.DeadTitles)
	if err != nil {
		return Signatures{}, err
	}
	headers := make([]Header, 0, len(decoded.Challenge.Headers))
	for _, header := range decoded.Challenge.Headers {
		headers = append(headers, Header{Label: header.Label, Vendor: header.Vendor, Name: strings.ToLower(header.Name), Value: strings.ToLower(header.Value)})
	}
	antiBot := antiBotSignals(decoded.AntiBot)
	for _, header := range headers {
		antiBot = addChallengeHeader(antiBot, header)
	}
	titles := make([]string, 0, len(decoded.Challenge.Titles))
	for _, title := range decoded.Challenge.Titles {
		titles = append(titles, strings.ToLower(title))
	}
	return Signatures{
		Blocks:           blocks,
		ShortBlocks:      shortBlocks,
		DeadTitles:       deadTitles,
		AntiBot:          antiBot,
		VendorHints:      antiBotSignals(decoded.VendorHints),
		ChallengeHeaders: headers,
		ChallengeURLs:    decoded.Challenge.URLContains,
		ChallengeTitles:  titles,
	}, nil
}

func antiBotSignals(files []antiBotFile) []AntiBotSignal {
	signals := make([]AntiBotSignal, 0, len(files))
	for _, file := range files {
		signal := AntiBotSignal{Vendor: file.Vendor, HTML: file.HTML}
		for _, header := range file.Headers {
			signal.Headers = append(signal.Headers, HeaderMarker{Name: strings.ToLower(header.Name), Prefix: header.Prefix, Value: strings.ToLower(header.Value)})
		}
		for _, cookie := range file.Cookies {
			signal.Cookies = append(signal.Cookies, CookieMarker{Name: strings.ToLower(cookie.Name), Prefix: cookie.Prefix})
		}
		signals = append(signals, signal)
	}
	return signals
}

func addChallengeHeader(signals []AntiBotSignal, header Header) []AntiBotSignal {
	marker := HeaderMarker{Name: header.Name, Value: header.Value}
	for i := range signals {
		if signals[i].Vendor == header.Vendor {
			signals[i].Headers = append(signals[i].Headers, marker)
			return signals
		}
	}
	return append(signals, AntiBotSignal{Vendor: header.Vendor, Headers: []HeaderMarker{marker}})
}

func compile(patterns []patternFile) ([]Pattern, error) {
	compiled := make([]Pattern, 0, len(patterns))
	for _, pattern := range patterns {
		if strings.Trim(pattern.Flags, "is") != "" {
			return nil, fmt.Errorf("signatures: %s: unsupported flags %q", pattern.Label, pattern.Flags)
		}
		expression := pattern.Pattern
		if pattern.Flags != "" {
			expression = "(?" + pattern.Flags + ")" + expression
		}
		value, err := regexp.Compile(expression)
		if err != nil {
			return nil, fmt.Errorf("signatures: %s: %w", pattern.Label, err)
		}
		compiled = append(compiled, Pattern{Label: pattern.Label, Vendor: pattern.Vendor, Value: value, Clauses: textmatch.Clauses(expression)})
	}
	return compiled, nil
}
