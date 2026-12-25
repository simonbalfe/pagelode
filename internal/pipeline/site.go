package pipeline

import (
	"context"

	"github.com/simonbalfe/pagelode/internal/config"
	"github.com/simonbalfe/pagelode/internal/crawl"
	"github.com/simonbalfe/pagelode/internal/model"
)

func SiteReport(ctx context.Context, configuration config.Config, input crawl.Input, useLLM bool) (map[string]any, error) {
	crawler, err := newCrawler(configuration)
	if err != nil {
		return nil, err
	}
	classifier, err := NewClassifier(configuration, useLLM)
	if err != nil {
		return nil, err
	}
	output, err := crawler.Crawl(ctx, input)
	if err != nil {
		return nil, err
	}
	snapshot := model.Snapshot{Site: output.Site, Pages: output.Pages, Links: output.Links, RSS: output.RSS}
	result := detectSnapshot(ctx, classifier, snapshot)
	return map[string]any{"site": output.Site, "pages": pageSummaries(output.Pages), "attributes": result.row, "evidence": result.evidence}, nil
}

func pageSummaries(pages []model.Page) []map[string]any {
	summaries := make([]map[string]any, 0, len(pages))
	for _, page := range pages {
		summaries = append(summaries, map[string]any{"page_type": page.PageType, "page_types": page.PageTypes, "url": page.FinalURL, "status": page.HTTPStatus, "method": page.FetchMethod, "words": page.WordCount, "error": page.Error})
	}
	return summaries
}
