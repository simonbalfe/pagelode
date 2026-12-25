package detect

import (
	"encoding/json"
	"path"
	"strconv"
	"strings"

	"github.com/PuerkitoBio/goquery"
	"github.com/simonbalfe/pagelode/internal/model"
)

var ldDenied = map[string]bool{"person": true, "event": true, "jobposting": true, "product": true, "offer": true, "aggregateoffer": true, "review": true, "article": true, "blogposting": true, "newsarticle": true, "creativework": true, "webpage": true, "website": true, "breadcrumblist": true, "listitem": true, "faqpage": true, "question": true, "answer": true, "videoobject": true, "imageobject": true, "course": true}

func ldScripts(page model.Page, visit func(any)) {
	document(page).Find(`script[type="application/ld+json"]`).Each(func(_ int, selection *goquery.Selection) {
		var value any
		if json.Unmarshal([]byte(strings.TrimSpace(selection.Text())), &value) == nil {
			visit(value)
		}
	})
}

func jsonLD(page model.Page) []map[string]any {
	var objects []map[string]any
	ldScripts(page, func(value any) {
		objects = ldCollect(value, objects)
	})
	return objects
}

func ldCollect(value any, objects []map[string]any) []map[string]any {
	switch typed := value.(type) {
	case []any:
		for _, item := range typed {
			objects = ldCollect(item, objects)
		}
	case map[string]any:
		objects = append(objects, typed)
		for _, key := range []string{"@graph", "mainEntity", "itemListElement", "hasPart"} {
			if nested, ok := typed[key]; ok {
				objects = ldCollect(nested, objects)
			}
		}
	}
	return objects
}

func ldWalk(page model.Page, visit func(object map[string]any, denied bool)) {
	ldScripts(page, func(value any) {
		ldVisit(value, false, visit)
	})
}

func ldVisit(node any, denied bool, visit func(map[string]any, bool)) {
	switch value := node.(type) {
	case []any:
		for _, item := range value {
			ldVisit(item, denied, visit)
		}
	case map[string]any:
		for _, kind := range ldTypes(value) {
			if ldDenied[kind] {
				denied = true
			}
		}
		visit(value, denied)
		for key, child := range value {
			if key == "@context" {
				continue
			}
			ldVisit(child, denied, visit)
		}
	}
}

func ldKinds(object map[string]any) []string {
	switch typed := object["@type"].(type) {
	case string:
		return []string{strings.ToLower(typed)}
	case []any:
		var types []string
		for _, item := range typed {
			if text, ok := item.(string); ok {
				types = append(types, strings.ToLower(text))
			}
		}
		return types
	}
	return nil
}

func ldIs(object map[string]any, names ...string) bool {
	for _, kind := range ldKinds(object) {
		for _, name := range names {
			if kind == strings.ToLower(name) {
				return true
			}
		}
	}
	return false
}

func ldTypes(object map[string]any) []string {
	var types []string
	for _, kind := range ldKinds(object) {
		types = append(types, path.Base(kind))
	}
	return types
}

func ldStrings(value any) []string {
	switch typed := value.(type) {
	case string:
		return []string{typed}
	case []any:
		var list []string
		for _, item := range typed {
			list = append(list, ldStrings(item)...)
		}
		return list
	case map[string]any:
		var list []string
		for _, key := range []string{"@id", "url"} {
			list = append(list, ldStrings(typed[key])...)
		}
		return list
	}
	return nil
}

func ldString(value any) string {
	switch typed := value.(type) {
	case string:
		return strings.TrimSpace(typed)
	case float64:
		return strconv.FormatFloat(typed, 'f', -1, 64)
	case map[string]any:
		if name, ok := typed["name"].(string); ok {
			return strings.TrimSpace(name)
		}
	case []any:
		if len(typed) > 0 {
			return ldString(typed[0])
		}
	}
	return ""
}
