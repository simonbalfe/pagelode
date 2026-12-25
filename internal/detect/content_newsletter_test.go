package detect

import (
	"testing"

	"github.com/simonbalfe/pagelode/internal/model"
)

func newsletterFound(t *testing.T, id string, html string) bool {
	page := testPage(t, id, model.PageHome, "https://example.com/", "Example", html)
	result := tally{}
	newsletterPage(page, &result)
	return result.found()
}

func TestNewsletterMultilingualForms(t *testing.T) {
	cases := map[string]string{
		"de":    `<section><h3>Newsletter abonnieren</h3><form><input type="text" name="vorname"><input type="email" name="email"><button>Abonnieren</button></form></section>`,
		"fr":    `<div><p>Abonnez-vous à notre lettre d'information</p><form><input type="email" name="mail"><button>OK</button></form></div>`,
		"es":    `<div><p>Suscríbete a nuestro boletín</p><form><input type="email"><button>Enviar</button></form></div>`,
		"it":    `<div><p>Iscriviti</p><form><input type="email"><button>Invia</button></form></div>`,
		"pt":    `<div><p>Inscreva-se</p><form><input type="email"><button>Enviar</button></form></div>`,
		"nl":    `<div><p>Meld je aan voor de nieuwsbrief</p><form><input type="email"><button>Verstuur</button></form></div>`,
		"ru":    `<div><p>Подпишитесь на рассылку</p><form><input type="email"><button>OK</button></form></div>`,
		"ja":    `<div><p>メルマガ登録</p><form><input type="email"><button>送信</button></form></div>`,
		"loose": `<div class="signup"><p>Subscribe to our newsletter</p><input type="email" placeholder="you@example.com"><button>Go</button></div>`,
	}
	for id, html := range cases {
		if !newsletterFound(t, id, html) {
			t.Errorf("%s signup form not recognised", id)
		}
	}
}

func TestNewsletterVendorEmbeds(t *testing.T) {
	cases := map[string]string{
		"brevo":      `<div class="sib-form-container"><iframe src="https://abc.sibforms.com/serve/MUIE"></iframe></div>`,
		"mailerlite": `<div class="ml-embedded" data-form="AbC123"></div>`,
		"mailchimp":  `<div id="mc_embed_signup"></div>`,
		"klaviyo":    `<div class="klaviyo-form-XyZ12"></div>`,
	}
	for id, html := range cases {
		if !newsletterFound(t, id, html) {
			t.Errorf("%s embed not recognised", id)
		}
	}
}

func TestNewsletterContactFormIgnored(t *testing.T) {
	html := `<div><p>Subscribe or contact us</p><form><input type="text" name="name"><input type="email"><textarea name="message"></textarea><button>Send</button></form></div>`
	if newsletterFound(t, "contact", html) {
		t.Fatal("contact form counted as newsletter")
	}
}
