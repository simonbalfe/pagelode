package textmatch

import "testing"

func TestPatternClausesAndMatching(t *testing.T) {
	t.Parallel()
	pattern := MustCompile(`(?i)attention required.{0,200}cloudflare|captcha-delivery\.com`)
	if len(pattern.clauses) != 2 {
		t.Fatalf("clauses = %v, want 2 alternatives", pattern.clauses)
	}
	miss := "normal company page with products and pricing"
	if pattern.MayMatch(Fold(miss)) {
		t.Errorf("MayMatch(%q) = true, want false", miss)
	}
	hit := "Attention Required! Please enable cookies | Cloudflare"
	if !pattern.MatchString(hit, Fold(hit)) {
		t.Errorf("MatchString(%q) = false, want true", hit)
	}
	found := pattern.FindString(hit, Fold(hit))
	if found == "" {
		t.Errorf("FindString(%q) = empty, want match", hit)
	}
}

func TestASCIILowerAndFold(t *testing.T) {
	t.Parallel()
	if got := ASCIILower("already lower 123"); got != "already lower 123" {
		t.Errorf("ASCIILower lowercase = %q", got)
	}
	if got := ASCIILower("Hello WORLD! Über"); got != "hello world! Über" {
		t.Errorf("ASCIILower mixed = %q", got)
	}
	if got := Fold("Hello WORLD"); got != "hello world" {
		t.Errorf("Fold ascii = %q", got)
	}
	if got := Fold("ſhort Café"); got != "short café" {
		t.Errorf("Fold unicode = %q", got)
	}
}
