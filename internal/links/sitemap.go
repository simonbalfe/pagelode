package links

import (
	"encoding/xml"
	"io"
	"strings"
)

type sitemapParser struct {
	stack    []string
	loc, mod string
	urls     []string
	indexes  []string
	lastmod  map[string]string
}

func SitemapURLs(body string) (urls []string, indexes []string, lastmod map[string]string) {
	decoder := xml.NewDecoder(strings.NewReader(body))
	decoder.Strict = false
	decoder.CharsetReader = func(_ string, input io.Reader) (io.Reader, error) { return input, nil }
	p := &sitemapParser{lastmod: map[string]string{}}
	for {
		token, err := decoder.Token()
		if err != nil {
			break
		}
		p.handle(token)
	}
	return p.urls, p.indexes, p.lastmod
}

func (p *sitemapParser) handle(token xml.Token) {
	switch t := token.(type) {
	case xml.StartElement:
		p.start(strings.ToLower(t.Name.Local))
	case xml.CharData:
		p.text(string(t))
	case xml.EndElement:
		p.end(strings.ToLower(t.Name.Local))
	}
}

func entryElement(name string) bool {
	return name == "url" || name == "sitemap"
}

func (p *sitemapParser) start(name string) {
	p.stack = append(p.stack, name)
	if entryElement(name) {
		p.loc, p.mod = "", ""
	}
}

func (p *sitemapParser) text(s string) {
	if len(p.stack) < 2 || !entryElement(p.stack[len(p.stack)-2]) {
		return
	}
	switch p.stack[len(p.stack)-1] {
	case "loc":
		p.loc += s
	case "lastmod":
		p.mod += s
	}
}

func (p *sitemapParser) end(name string) {
	if len(p.stack) > 0 {
		p.stack = p.stack[:len(p.stack)-1]
	}
	p.loc = strings.TrimSpace(p.loc)
	if p.loc == "" || !entryElement(name) {
		return
	}
	if name == "url" {
		p.urls = append(p.urls, p.loc)
	} else {
		p.indexes = append(p.indexes, p.loc)
	}
	if m := strings.TrimSpace(p.mod); m != "" {
		p.lastmod[p.loc] = m
	}
	p.loc, p.mod = "", ""
}
