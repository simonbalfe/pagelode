package pipeline

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"

	"github.com/simonbalfe/pagelode/internal/config"
	"github.com/simonbalfe/pagelode/internal/crawl"
	"github.com/simonbalfe/pagelode/internal/model"
)

type Selection struct {
	Recrawl string
	Shuffle bool
	Seed    uint64
}

var RecrawlTerms = []string{string(model.StatusBlocked), string(model.StatusDead), string(model.StatusError), string(model.StatusRedirectedUnrelated), string(model.StatusParked), "render_skipped", "thin"}

func recrawlFilter(raw string) (func(model.Site) bool, error) {
	terms := config.List(raw)
	if len(terms) == 0 {
		return nil, nil
	}
	for _, term := range terms {
		if !slices.Contains(RecrawlTerms, term) {
			return nil, fmt.Errorf("--recrawl: unknown term %q (use %s)", term, strings.Join(RecrawlTerms, ", "))
		}
	}
	return func(site model.Site) bool {
		return slices.ContainsFunc(terms, func(term string) bool { return matchesRecrawlTerm(site, term) })
	}, nil
}

func matchesRecrawlTerm(site model.Site, term string) bool {
	switch term {
	case "render_skipped":
		return site.RenderSkipped
	case "thin":
		return site.Detectable() && site.PagesCrawled == 0
	default:
		return string(site.CrawlStatus) == term
	}
}

func Shuffle(inputs []crawl.Input, seed uint64) {
	random := rand.New(rand.NewPCG(rand.Uint64(), rand.Uint64()))
	if seed != 0 {
		random = rand.New(rand.NewPCG(seed, seed))
	}
	random.Shuffle(len(inputs), func(i, j int) { inputs[i], inputs[j] = inputs[j], inputs[i] })
}
