package links

import (
	"fmt"

	"github.com/PuerkitoBio/goquery"
	"golang.org/x/net/html"
)

func menuGroup(s *goquery.Selection, groups map[*html.Node]string) string {
	for node := s.Get(0).Parent; node != nil; node = node.Parent {
		if node.Type != html.ElementNode {
			continue
		}
		if node.Data == "li" {
			if sub := submenu(node); sub != nil {
				return groupID(sub, groups)
			}
		}
		if menuList(node) {
			return groupID(node, groups)
		}
	}
	return ""
}

func menuList(node *html.Node) bool {
	return node.Data == "ul" || node.Data == "ol" || node.Data == "nav" || node.Data == "menu"
}

func submenu(node *html.Node) *html.Node {
	for child := node.FirstChild; child != nil; child = child.NextSibling {
		if child.Type != html.ElementNode {
			continue
		}
		if menuList(child) {
			return child
		}
		if found := submenu(child); found != nil {
			return found
		}
	}
	return nil
}

func groupID(node *html.Node, groups map[*html.Node]string) string {
	if id, ok := groups[node]; ok {
		return id
	}
	prefix := "g"
	for parent := node.Parent; parent != nil; parent = parent.Parent {
		if parent.Type == html.ElementNode && parent.Data == "li" {
			prefix = "s"
			break
		}
	}
	id := fmt.Sprintf("%s%d", prefix, len(groups)+1)
	groups[node] = id
	return id
}
