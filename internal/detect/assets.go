package detect

import (
	"net/url"
	"path"
	"regexp"
	"strings"

	"github.com/PuerkitoBio/goquery"
	"github.com/simonbalfe/pagelode/internal/model"
)

const assetSelector = "script, iframe, link[href], img, a[href], area[href], form[action], source[src], embed[src], object[data], video[src]"

var badgeSeparators = regexp.MustCompile(`[-_./%+]+`)

type asset struct {
	Kind  string
	Value string
}

func (a asset) method() model.Method {
	if a.Kind == "a" {
		return model.MethodLink
	}
	return model.MethodCode
}

func assets(page model.Page) []asset {
	key := cacheKey(page)
	if cached, ok := assetCache.Load(key); ok {
		return cached.([]asset)
	}
	doc := document(page)
	var out []asset
	doc.Find(assetSelector).Each(func(_ int, selection *goquery.Selection) {
		out = append(out, elementAsset(selection))
	})
	doc.Find("[class], [id]").Each(func(_ int, selection *goquery.Selection) {
		if value := strings.TrimSpace(lowerAttr(selection, "class") + " " + lowerAttr(selection, "id")); value != "" {
			out = append(out, asset{"class", value})
		}
	})
	assetCache.Store(key, out)
	return out
}

func elementAsset(selection *goquery.Selection) asset {
	tag := goquery.NodeName(selection)
	switch tag {
	case "script":
		if src := lowerAttr(selection, "src"); src != "" {
			return asset{"script", src}
		}
		text := selection.Text()
		if len(text) > 200000 {
			text = text[:200000]
		}
		return asset{"inline", strings.ToLower(text)}
	case "img":
		return asset{"img", strings.TrimSpace(lowerAttr(selection, "src") + " " + lowerAttr(selection, "data-src") + " " + lowerAttr(selection, "srcset"))}
	case "a", "area":
		return asset{"a", lowerAttr(selection, "href")}
	case "link":
		return asset{"link", lowerAttr(selection, "href")}
	case "form":
		return asset{"form", lowerAttr(selection, "action")}
	case "object":
		return asset{"object", lowerAttr(selection, "data")}
	}
	return asset{tag, lowerAttr(selection, "src")}
}

func assetMatch(list []asset, needles ...string) (asset, bool) {
	for _, item := range list {
		for _, needle := range needles {
			if containsBounded(item.Value, needle) {
				if item.Kind == "img" || item.Kind == "class" {
					item.Value = fieldWith(item.Value, needle)
				}
				return item, true
			}
		}
	}
	return asset{}, false
}

func fieldWith(value string, needle string) string {
	for field := range strings.FieldsSeq(value) {
		if containsBounded(field, needle) {
			return field
		}
	}
	return value
}

func lowerAttr(selection *goquery.Selection, name string) string {
	value, _ := selection.Attr(name)
	return strings.ToLower(strings.TrimSpace(value))
}

type badge struct {
	Text string
	Src  string
}

func badges(page model.Page) []badge {
	var out []badge
	document(page).Find("img, [role=img]").Each(func(_ int, selection *goquery.Selection) {
		src := lowerAttr(selection, "src")
		if src == "" {
			src = lowerAttr(selection, "data-src")
		}
		parts := []string{lowerAttr(selection, "alt"), lowerAttr(selection, "title"), lowerAttr(selection, "aria-label"), badgeSeparators.ReplaceAllString(fileStem(src), " ")}
		if text := normalize(strings.Join(parts, " ")); text != "" {
			out = append(out, badge{Text: text, Src: src})
		}
	})
	return out
}

func fileStem(src string) string {
	file := src
	if parsed, err := url.Parse(src); err == nil {
		file = path.Base(parsed.Path)
	}
	return strings.TrimSuffix(file, path.Ext(file))
}
