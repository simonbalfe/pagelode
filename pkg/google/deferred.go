package google

import (
	"regexp"
	"strconv"
	"strings"

	"github.com/PuerkitoBio/goquery"
)

const maxDeferredDepth = 8

var deferredHTML = regexp.MustCompile(`(?:\{id:'([^']+)'\},function\(\)\{jsl\.dh\(this\.id,|jsl\.dh\(["']([^"']+)["'],)(?:'((?:[^'\\]|\\.)*)'|"((?:[^"\\]|\\.)*)")`)

func deferredFragments(raw string) map[string]string {
	fragments := make(map[string]string)
	for _, match := range deferredHTML.FindAllStringSubmatch(raw, -1) {
		id := match[1] + match[2]
		literal := match[3] + match[4]
		if id != "" {
			fragments[id] = unescapeJS(literal)
		}
	}
	return fragments
}

func fillDeferred(block *goquery.Selection, fragments map[string]string) {
	for range maxDeferredDepth {
		filled := 0
		block.Find("[id]").Each(func(_ int, slot *goquery.Selection) {
			id := slot.AttrOr("id", "")
			fragment, ok := fragments[id]
			if !ok || slot.Children().Length() > 0 {
				return
			}
			delete(fragments, id)
			slot.SetHtml(fragment)
			filled++
		})
		if filled == 0 {
			return
		}
	}
}

func unescapeJS(literal string) string {
	if !strings.Contains(literal, `\`) {
		return literal
	}
	var builder strings.Builder
	builder.Grow(len(literal))
	for index := 0; index < len(literal); index++ {
		current := literal[index]
		if current != '\\' || index+1 == len(literal) {
			builder.WriteByte(current)
			continue
		}
		index++
		switch escaped := literal[index]; escaped {
		case 'n':
			builder.WriteByte('\n')
		case 't':
			builder.WriteByte('\t')
		case 'r':
			builder.WriteByte('\r')
		case 'x', 'u':
			width := 2
			if escaped == 'u' {
				width = 4
			}
			if index+width < len(literal) {
				if code, err := strconv.ParseUint(literal[index+1:index+1+width], 16, 32); err == nil {
					builder.WriteRune(rune(code))
					index += width
					continue
				}
			}
			builder.WriteByte(escaped)
		default:
			builder.WriteByte(escaped)
		}
	}
	return builder.String()
}
