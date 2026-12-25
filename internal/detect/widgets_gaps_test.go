package detect

import (
	"slices"
	"testing"

	"github.com/simonbalfe/pagelode/internal/model"
)

func gapsFor(t *testing.T, finalURL string, html string, findings *Findings) []string {
	t.Helper()
	home := testPage(t, "home", model.PageHome, finalURL, "Example", html)
	deriveWebsiteGaps(model.Snapshot{Site: model.Site{FinalURL: finalURL}, Pages: []model.Page{home}}, findings)
	finding, ok := findings.Get("website_gaps")
	if !ok {
		return nil
	}
	return finding.Value.([]string)
}

func TestWebsiteGapsAllMissing(t *testing.T) {
	got := gapsFor(t, "http://example.com/", `<html><head></head><body><form><input type="email"><button>Subscribe</button></form></body></html>`, NewFindings())
	want := []string{"no_booking", "no_chat", "no_contact_form", "no_https", "no_mobile_viewport"}
	if !slices.Equal(got, want) {
		t.Fatalf("gaps = %v, want %v", got, want)
	}
}

func TestWebsiteGapsNoneMissing(t *testing.T) {
	findings := NewFindings()
	setTrue(findings, "has_chat", model.ConfidenceHigh, model.MethodCode, proof("chat.vendor_script", "https://example.com/", "tawk", "tawk"))
	setTrue(findings, "has_booking_calendar", model.ConfidenceHigh, model.MethodCode, proof("booking.vendor_script", "https://example.com/", "calendly", "calendly"))
	html := `<html><head><meta name="Viewport" content="width=device-width"></head><body><form><input name="name"><textarea name="message"></textarea></form></body></html>`
	if got := gapsFor(t, "https://example.com/", html, findings); len(got) != 0 {
		t.Fatalf("gaps = %v, want none", got)
	}
}
