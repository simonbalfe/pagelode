package textmatch

import (
	"regexp"
	"regexp/syntax"
	"sort"
	"strings"
)

type Pattern struct {
	expression *regexp.Regexp
	clauses    [][]string
}

func Compile(expression string) (Pattern, error) {
	compiled, err := regexp.Compile(expression)
	if err != nil {
		return Pattern{}, err
	}
	return Pattern{expression: compiled, clauses: Clauses(expression)}, nil
}

func MustCompile(expression string) Pattern {
	pattern, err := Compile(expression)
	if err != nil {
		panic(err)
	}
	return pattern
}

func (p Pattern) MayMatch(folded string) bool {
	return Satisfies(folded, p.clauses)
}

func (p Pattern) MatchString(text, folded string) bool {
	return p.MayMatch(folded) && p.expression.MatchString(text)
}

func (p Pattern) FindStringIndex(text, folded string) []int {
	if !p.MayMatch(folded) {
		return nil
	}
	return p.expression.FindStringIndex(text)
}

func (p Pattern) FindString(text, folded string) string {
	bounds := p.FindStringIndex(text, folded)
	if bounds == nil {
		return ""
	}
	return text[bounds[0]:bounds[1]]
}

func ASCIILower(value string) string {
	hasUpper := false
	for i := 0; i < len(value); i++ {
		if value[i] >= 'A' && value[i] <= 'Z' {
			hasUpper = true
			break
		}
	}
	if !hasUpper {
		return value
	}
	buf := make([]byte, len(value))
	for i := 0; i < len(value); i++ {
		b := value[i]
		if b >= 'A' && b <= 'Z' {
			b += 'a' - 'A'
		}
		buf[i] = b
	}
	return string(buf)
}

func Fold(text string) string {
	ascii := true
	hasUpper := false
	for i := 0; i < len(text); i++ {
		b := text[i]
		if b >= 0x80 {
			ascii = false
			break
		}
		if b >= 'A' && b <= 'Z' {
			hasUpper = true
		}
	}
	if ascii {
		if !hasUpper {
			return text
		}
		buf := make([]byte, len(text))
		for i := 0; i < len(text); i++ {
			b := text[i]
			if b >= 'A' && b <= 'Z' {
				b += 'a' - 'A'
			}
			buf[i] = b
		}
		return string(buf)
	}
	folded := strings.ToLower(text)
	if strings.ContainsRune(folded, 'ſ') {
		folded = strings.ReplaceAll(folded, "ſ", "s")
	}
	return folded
}

func Satisfies(folded string, clauses [][]string) bool {
	if len(clauses) == 0 {
		return true
	}
	for _, clause := range clauses {
		if containsAll(folded, clause) {
			return true
		}
	}
	return false
}

func containsAll(folded string, literals []string) bool {
	for _, literal := range literals {
		if !strings.Contains(folded, literal) {
			return false
		}
	}
	return true
}

func Clauses(expression string) [][]string {
	parsed, err := syntax.Parse(expression, syntax.Perl)
	if err != nil {
		return nil
	}
	clauses := requirements(parsed)
	for _, clause := range clauses {
		if len(clause) == 0 {
			return nil
		}
		sort.SliceStable(clause, func(i, j int) bool { return len(clause[i]) > len(clause[j]) })
	}
	return clauses
}

const maxClauses = 64

var unconstrained = [][]string{{}}

func requirements(node *syntax.Regexp) [][]string {
	switch node.Op {
	case syntax.OpLiteral:
		if literal := asciiFold(node.Rune); literal != "" {
			return [][]string{{literal}}
		}
	case syntax.OpCapture:
		return requirements(node.Sub[0])
	case syntax.OpConcat:
		clauses := unconstrained
		for _, sub := range node.Sub {
			clauses = product(clauses, requirements(sub))
			if len(clauses) > maxClauses {
				return unconstrained
			}
		}
		return clauses
	case syntax.OpAlternate:
		var clauses [][]string
		for _, sub := range node.Sub {
			branch := requirements(sub)
			for _, clause := range branch {
				if len(clause) == 0 {
					return unconstrained
				}
			}
			clauses = append(clauses, branch...)
		}
		return clauses
	}
	return unconstrained
}

func product(left, right [][]string) [][]string {
	combined := make([][]string, 0, len(left)*len(right))
	for _, a := range left {
		for _, b := range right {
			clause := make([]string, 0, len(a)+len(b))
			clause = append(append(clause, a...), b...)
			combined = append(combined, clause)
		}
	}
	return combined
}

func asciiFold(runes []rune) string {
	var builder strings.Builder
	for _, r := range runes {
		if r > 127 {
			return ""
		}
		if r >= 'A' && r <= 'Z' {
			r += 'a' - 'A'
		}
		builder.WriteRune(r)
	}
	return builder.String()
}
