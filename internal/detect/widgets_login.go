package detect

import (
	"regexp"
	"strings"

	"github.com/PuerkitoBio/goquery"
	"github.com/simonbalfe/pagelode/internal/model"
)

var (
	loginAnchors = regexp.MustCompile(words(
		"log in", "login", "sign in", "my account", "client portal", "customer login", "member login",
		"accedi", "anmelden", "einloggen", "connexion", "se connecter", "iniciar sesión", "iniciar sesion", "entrar", "inloggen", "войти",
		"patient portal", "patient's portal", "patients portal", "customer portal",
		"mon compte", "espace client", "espace personnel", "mein konto", "kundenportal", "mi cuenta", "área de clientes", "minha conta", "área do cliente",
		"il mio account", "area clienti", "mijn account", "logga in", "mina sidor", "zaloguj się", "moje konto",
		"giriş", "giris", "min side", "minside", "logg inn", "log ind", "kirjaudu", "kirjaudu sisään", "oma tili", "mon espace", "mein bereich", "mijn omgeving", "přihlásit se", "přihlášení", "prihlásiť sa", "bejelentkezés", "autentificare", "συνδεση", "σύνδεση", "giriş yap", "üye girişi", "mi área", "iniciar sessió", "faça login", "fazer login", "entrar na conta", "se connecter à mon compte",
	).String() + `|ログイン|登录|登入|로그인`)
	loginControls = "button, [role=button], input[type=submit], input[type=button], a:not([href]), a[href=''], a[href='#'], a[href^='javascript:']"
	signupAnchors = words("sign up", "join now", "create account")
	signupPaths   = []string{"/signup", "/sign-up", "/register", "/join", "/create-account", "/registration"}
	loginRule     = linkRule{
		name:       "login",
		subdomains: []string{"app", "my", "portal", "login", "account", "dashboard"},
		paths:      []string{"/login", "/log-in", "/signin", "/sign-in", "/account", "/my-account", "/portal", "/auth", "/accedi", "/anmelden", "/connexion", "/inloggen", "/min-side", "/minside", "/mein-konto", "/mi-cuenta", "/mon-compte", "/mijn-account", "/moje-konto", "/logga-in", "/logg-inn", "/kirjaudu", "/giris"},
		anchors:    loginAnchors,
	}
)

func detectLogin(snapshot model.Snapshot, pages []model.Page, findings *Findings) {
	result := loginLinks(snapshot)
	loginURL := result.value
	for _, page := range pages {
		loginButtons(page, &result)
		if document(page).Find("input[type=password]").Length() == 0 {
			continue
		}
		result.add(model.ConfidenceHigh, model.MethodCode, proof("login.password_input", pageURL(page), `input[type=password]`, `input[type=password]`))
		if loginURL == "" {
			loginURL = pageURL(page)
		}
	}
	result.value = loginURL
	result.set(findings, "has_login")
	result.setText(findings, "login_url")
}

func loginButtons(page model.Page, result *tally) {
	document(page).Find(loginControls).EachWithBreak(func(_ int, control *goquery.Selection) bool {
		label := controlLabel(control)
		if label == "" || len(strings.Fields(label)) > 4 || !chromeControl(control) {
			return true
		}
		location := loginAnchors.FindStringSubmatchIndex(label)
		if location == nil {
			return true
		}
		result.add(model.ConfidenceMedium, model.MethodCode, proof("login.button", pageURL(page), label, matchedText(label, loginAnchors, location)))
		return false
	})
}

func controlLabel(control *goquery.Selection) string {
	if value := control.AttrOr("value", ""); goquery.NodeName(control) == "input" && value != "" {
		return normalize(value)
	}
	return elementText(control)
}

func chromeControl(control *goquery.Selection) bool {
	if control.Closest("header, nav, footer, [role=navigation], [role=banner], [role=contentinfo]").Length() > 0 {
		return true
	}
	found := false
	control.Parents().EachWithBreak(func(_ int, parent *goquery.Selection) bool {
		marker := strings.ToLower(parent.AttrOr("id", "") + " " + parent.AttrOr("class", ""))
		found = strings.Contains(marker, "header") || strings.Contains(marker, "navbar") || strings.Contains(marker, "topbar") || strings.Contains(marker, "menu")
		return !found
	})
	return found
}

func loginLinks(snapshot model.Snapshot) tally {
	var result tally
	domain := companyDomain(snapshot)
	for _, link := range snapshot.Links {
		confidence, evidence, ok := loginLink(link, domain)
		if ok && result.add(confidence, model.MethodLink, evidence) {
			result.value = linkURL(link)
		}
	}
	return result
}

func loginLink(link model.Link, domain string) (model.Confidence, model.Proof, bool) {
	if link.Region == model.RegionSitemap {
		return "", model.Proof{}, false
	}
	if headerRegion(link) {
		if confidence, hit, ok := loginRule.match(link, domain); ok {
			return confidence, loginRule.proof(link, hit), true
		}
		if signupLink(link, domain) {
			return model.ConfidenceMedium, linkProof(link, "login.signup_link", signupAnchors.FindString(linkAnchor(link))), true
		}
		return model.ConfidenceMedium, model.Proof{}, false
	}
	if hit, ok := loginRule.hrefHit(link, domain); ok {
		return model.ConfidenceMedium, loginRule.proof(link, hit), true
	}
	if confidence, hit, ok := loginRule.match(link, domain); ok && menuLink(link) {
		return confidence, loginRule.proof(link, hit), true
	}
	return "", model.Proof{}, false
}

func signupLink(link model.Link, domain string) bool {
	return signupAnchors.MatchString(linkAnchor(link)) && ownLink(link, domain) && pathUnder(linkURLPath(link), signupPaths...)
}
