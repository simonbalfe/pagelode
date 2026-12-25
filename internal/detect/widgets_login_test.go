package detect

import (
	"testing"

	"github.com/simonbalfe/pagelode/internal/model"
)

func loginFound(t *testing.T, link model.Link) bool {
	snapshot := model.Snapshot{Site: model.Site{CrawlID: t.Name(), FinalURL: "https://example.com/"}, Links: []model.Link{link}}
	findings := NewFindings()
	detectLogin(snapshot, nil, findings)
	return findings.True("has_login")
}

func TestLoginMultilingualAnchors(t *testing.T) {
	for _, anchor := range []string{"Accedi", "Anmelden", "Connexion", "Iniciar sesión", "Entrar", "Inloggen", "Войти", "ログイン"} {
		if !loginFound(t, testLink("https://example.com/area-riservata", model.RegionHeader, anchor)) {
			t.Errorf("header anchor %q not recognised", anchor)
		}
	}
}

func TestLoginAnchorInFooter(t *testing.T) {
	if !loginFound(t, testLink("https://example.com/area-clienti", model.RegionFooter, "Accedi")) {
		t.Fatal("footer login anchor not recognised")
	}
}

func TestLoginPathInBody(t *testing.T) {
	if !loginFound(t, testLink("https://example.com/login", model.RegionBody, "Click here")) {
		t.Fatal("body /login link not recognised")
	}
}

func TestLoginBodyAnchorWithoutPathIgnored(t *testing.T) {
	if loginFound(t, testLink("https://example.com/blog/how-to-login-safely", model.RegionBody, "login")) {
		t.Fatal("body article anchor counted as login")
	}
}
