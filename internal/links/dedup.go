package links

import "github.com/simonbalfe/pagelode/internal/model"

func Dedup(all []model.Link) []model.Link {
	type key struct{ url, anchor string }
	index := map[key]int{}
	sources := map[key]map[string]bool{}
	var out []model.Link
	for _, link := range all {
		k := key{link.URLNormalized, link.AnchorText}
		i, ok := index[k]
		if !ok {
			index[k] = len(out)
			sources[k] = map[string]bool{link.SourceURL: true}
			link.SeenOnPages = 1
			out = append(out, link)
			continue
		}
		if !sources[k][link.SourceURL] {
			sources[k][link.SourceURL] = true
			out[i].SeenOnPages = len(sources[k])
		}
	}
	return out
}
