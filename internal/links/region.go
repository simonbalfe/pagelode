package links

import (
	"strings"

	"github.com/PuerkitoBio/goquery"
	"github.com/simonbalfe/pagelode/internal/model"
	"golang.org/x/net/html"
)

func region(s *goquery.Selection) string {
	for node := s.Get(0).Parent; node != nil; node = node.Parent {
		if node.Type != html.ElementNode {
			continue
		}
		role := roleOf(node)
		switch {
		case node.Data == "header" || role == "banner":
			return model.RegionHeader
		case node.Data == "nav" || role == "navigation":
			return model.RegionNav
		case node.Data == "footer" || role == "contentinfo":
			return model.RegionFooter
		}
	}
	return model.RegionBody
}

func roleOf(node *html.Node) string {
	role := ""
	for _, attr := range node.Attr {
		if attr.Key == "role" {
			role = strings.ToLower(strings.TrimSpace(attr.Val))
		}
	}
	return role
}
