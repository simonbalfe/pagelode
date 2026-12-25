package detect

import (
	"testing"

	"github.com/simonbalfe/pagelode/internal/model"
)

func caseStudyFound(t *testing.T, url string, title string, html string, region string) bool {
	page := testPage(t, "stories", model.PageCaseStudies, url, title, html)
	findings := NewFindings()
	newInventory(testSnapshot(t, []model.Page{page}, []model.Link{testLink(url, region, title)}), findings).caseStudies()
	return findings.True("has_case_studies")
}

func TestCaseStudiesSuccessStories(t *testing.T) {
	html := `<main><a href="/success-stories/acme">Acme grows 3x</a><a href="/success-stories/globex">Globex saves time</a></main>`
	if !caseStudyFound(t, "https://example.com/success-stories", "Success stories", html, model.RegionNav) {
		t.Fatal("success stories page not recognised")
	}
}

func TestCaseStudiesPortfolioCards(t *testing.T) {
	html := `<main><div class="portfolio-item"><h3>Riverside offices</h3></div><div class="portfolio-item"><h3>Harbour bridge</h3></div></main>`
	if !caseStudyFound(t, "https://example.com/portfolio", "Portfolio", html, model.RegionHeader) {
		t.Fatal("portfolio cards not recognised")
	}
}

func TestCaseStudiesProjectsLinks(t *testing.T) {
	html := `<main><a href="/projects/city-library">City library</a><a href="/projects/north-school">North school</a></main>`
	if !caseStudyFound(t, "https://example.com/projects", "Our projects", html, model.RegionFooter) {
		t.Fatal("projects page not recognised")
	}
}

func TestCaseStudiesSingleCardIgnored(t *testing.T) {
	html := `<main><div class="portfolio-item"><h3>Riverside offices</h3></div></main>`
	if caseStudyFound(t, "https://example.com/portfolio", "Portfolio", html, model.RegionHeader) {
		t.Fatal("single card counted as case studies")
	}
}
