package crawl

import (
	"strings"

	"github.com/simonbalfe/pagelode/internal/quickenrich/fetch"
	"github.com/simonbalfe/pagelode/internal/model"
)

const cloudflareAttribute = "has_cloudflare"

func (r *run) cloudflare(home *homeFetches) {
	docs := home.docs()
	if proofs := r.cloudflareProofs(docs); len(proofs) > 0 {
		r.site.HasCloudflare = new(true)
		r.addEvidence(cloudflareAttribute, model.ConfidenceHigh, proofs...)
		return
	}
	for _, doc := range docs {
		if index := strings.Index(doc.HTML, "/cdn-cgi/"); index >= 0 {
			r.site.HasCloudflare = new(true)
			r.addEvidence(cloudflareAttribute, model.ConfidenceMedium, model.Proof{URL: r.site.FinalURL, Snippet: excerpt(doc.HTML, index, 80), Rule: "cloudflare.cdn_cgi", Matched: "/cdn-cgi/"})
			return
		}
	}
	r.site.HasCloudflare = new(false)
	r.addEvidence(cloudflareAttribute, model.ConfidenceHigh, model.Proof{URL: r.site.FinalURL, Snippet: "no Cloudflare headers, cookies, NS or /cdn-cgi/", Rule: "cloudflare.none"})
}

func (r *run) cloudflareProofs(docs []fetch.Document) []model.Proof {
	var proofs []model.Proof
	for _, server := range r.site.NameServers {
		if strings.HasSuffix(strings.TrimSuffix(strings.ToLower(server), "."), "ns.cloudflare.com") {
			proofs = appendProof(proofs, model.Proof{URL: r.site.FinalURL, Snippet: "NS " + server, Rule: "cloudflare.nameserver", Matched: server})
		}
	}
	for _, doc := range docs {
		for _, candidate := range cloudflareSignals(doc) {
			proofs = appendProof(proofs, model.Proof{URL: r.site.FinalURL, Snippet: candidate.detail, Rule: "cloudflare." + candidate.rule, Matched: candidate.matched})
		}
	}
	return proofs
}

func cloudflareSignals(doc fetch.Document) []signal {
	var found []signal
	if server := fetch.HeaderValue(doc.Headers, "server"); strings.Contains(strings.ToLower(server), "cloudflare") {
		found = append(found, signal{"cloudflare", "header server: " + server, "header", "server: " + server})
	}
	for _, name := range []string{"cf-ray", "cf-cache-status"} {
		if value := fetch.HeaderValue(doc.Headers, name); value != "" {
			found = append(found, signal{"cloudflare", "header " + name + ": " + value, "header", name + ": " + value})
		}
	}
	for _, cookie := range cookieNames(doc) {
		switch strings.ToLower(cookie) {
		case "__cf_bm", "cf_clearance", "__cflb":
			found = append(found, signal{"cloudflare", "cookie " + cookie, "cookie", cookie})
		}
	}
	return found
}
