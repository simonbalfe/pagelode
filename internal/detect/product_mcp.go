package detect

import (
	"net/url"
	"regexp"
	"strings"

	"github.com/simonbalfe/pagelode/internal/model"
)

var (
	mcpText          = gated(wordsExpression("model context protocol", "mcp server", "mcp servers", "mcp integration", "mcp integrations", "remote mcp"))
	mcpUpper         = regexp.MustCompile(`\bMCP\b`)
	mcpContext       = regexp.MustCompile(`(?i)\b(ai|agents?|agentic|llms?|claude|cursor|chatgpt)\b`)
	mcpPages         = []string{model.PageHome, model.PageProducts, model.PageIntegrations, model.PagePricing}
	mcpServerSegment = regexp.MustCompile(`(^|-)mcp-servers?($|-)`)
	yearSegment      = regexp.MustCompile(`^(19|20)\d\d$`)
	mcpParents       = map[string]bool{"docs": true, "developers": true, "developer": true, "integrations": true, "api": true, "ai": true, "features": true, "product": true, "products": true}
	articleFolders   = map[string]bool{"blog": true, "blogs": true, "news": true, "article": true, "articles": true, "post": true, "posts": true, "insights": true, "stories": true, "press": true, "newsroom": true}
	githubReserved   = map[string]bool{"about": true, "features": true, "pricing": true, "enterprise": true, "topics": true, "marketplace": true, "sponsors": true, "orgs": true, "login": true, "join": true, "site": true, "contact": true, "security": true, "settings": true, "apps": true, "collections": true, "trending": true, "explore": true, "customer-stories": true, "readme": true, "team": true, "solutions": true, "resources": true, "events": true, "signup": true, "search": true, "notifications": true, "new": true}
)

func detectMCP(snapshot model.Snapshot, findings *Findings) {
	for _, page := range sitePages(snapshot, mcpPages...) {
		if hit, ok := findFolded(pageText(page), foldedPageText(page), mcpText); ok {
			setTrue(findings, "has_mcp", model.ConfidenceMedium, model.MethodText, hitProof("mcp.text", pageURL(page), hit))
		} else if hit, ok := nearby(page.Markdown, mcpUpper, mcpContext, 100); ok {
			setTrue(findings, "has_mcp", model.ConfidenceMedium, model.MethodText, hitProof("mcp.uppercase_mention", pageURL(page), hit))
		}
	}
	for _, link := range snapshot.Links {
		target := linkURL(link)
		if link.IsInternal && mcpPath(target) {
			setTrue(findings, "has_mcp", model.ConfidenceHigh, model.MethodLink, linkProof(link, "mcp.internal_path", target))
		} else if mcpRepo(target) {
			setTrue(findings, "has_mcp", model.ConfidenceHigh, model.MethodLink, linkProof(link, "mcp.github_repo", target))
		}
	}
}

func mcpRepo(target string) bool {
	org, repo := githubRepo(target)
	return org != "" && strings.Contains(repo, "mcp")
}

func githubRepo(target string) (string, string) {
	parsed, err := url.Parse(target)
	if err != nil {
		return "", ""
	}
	if strings.TrimPrefix(strings.ToLower(parsed.Hostname()), "www.") != "github.com" {
		return "", ""
	}
	segments := pathSegments(target)
	if len(segments) < 2 || githubReserved[segments[0]] {
		return "", ""
	}
	return segments[0], segments[1]
}

func mcpPath(target string) bool {
	if strings.HasPrefix(hostOf(target), "mcp.") {
		return true
	}
	segments := pathSegments(target)
	for _, segment := range segments {
		if articleFolders[segment] || yearSegment.MatchString(segment) {
			return false
		}
	}
	for index, segment := range segments {
		if mcpServerSegment.MatchString(segment) {
			return true
		}
		if segment == "mcp" && (index == 0 || mcpParents[segments[index-1]]) {
			return true
		}
	}
	return false
}
