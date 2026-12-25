package detect

import (
	"testing"

	"github.com/simonbalfe/pagelode/internal/model"
)

func reviewFindings(t *testing.T, html string) *Findings {
	page := testPage(t, "home", model.PageHome, "https://example.com/", "Example", html)
	findings := NewFindings()
	reviewWidgets(page, assets(page), findings)
	return findings
}

func TestReviewsSquarespaceYelpConfig(t *testing.T) {
	html := `<script>Static.SQUARESPACE_CONTEXT = {"blockTypes":["yelp-review","yelp.com/biz/"],"social":"yelp"};</script><div class="sqs-block yelp-review-block"></div>`
	if reviewFindings(t, html).True("has_reviews") {
		t.Fatal("Squarespace config string counted as a Yelp widget")
	}
}

func TestReviewsYelpLink(t *testing.T) {
	findings := reviewFindings(t, `<a href="https://www.yelp.com/biz/example-cafe-portland">Read our reviews on Yelp</a>`)
	if !findings.True("has_reviews") {
		t.Fatal("yelp.com/biz link not counted")
	}
}

func TestReviewsOwnAggregateRatingMedium(t *testing.T) {
	page := testPage(t, "home", model.PageHome, "https://example.com/", "Example", `<script type="application/ld+json">{"@type":"Organization","aggregateRating":{"@type":"AggregateRating","ratingValue":"4.9","reviewCount":"120"}}</script><p>4.9 out of 5 based on 120 reviews</p>`)
	page.Markdown = "4.9 out of 5 based on 120 reviews"
	findings := NewFindings()
	reviewWidgets(page, assets(page), findings)
	finding, _ := findings.Get("has_reviews")
	if !findings.True("has_reviews") || finding.Confidence != model.ConfidenceMedium {
		t.Fatalf("own aggregateRating = %+v", finding)
	}
}
