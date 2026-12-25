package links

import (
	"regexp"

	"github.com/simonbalfe/pagelode/internal/model"
)

var Keywords = map[string][]string{
	model.PageAbout:        {"about", "about us", "mission", "story", "our story", "history", "who we are", "whoweare", "company", "our company"},
	model.PageTeam:         {"team", "our team", "leadership", "management", "leaders", "executive", "executives", "officers", "governance", "board", "personnel", "founder", "founders", "providers", "people", "our people"},
	model.PageProducts:     {"products", "product", "services", "service", "solutions", "solution", "platform", "features", "what we do", "offerings"},
	model.PageContact:      {"contact", "contact us", "get in touch", "reach us", "talk to us"},
	model.PageOffices:      {"office", "offices", "location", "locations", "find a store", "store locator", "stores", "branches"},
	model.PagePricing:      {"pricing", "plans", "plans and pricing", "subscriptions", "prices", "rates"},
	model.PageCaseStudies:  {"case studies", "case study", "customers", "clients", "customer stories", "success stories", "our work", "portfolio", "projects", "our projects", "references", "fallstudien", "fallstudie", "referenzen", "erfolgsgeschichten", "kundenreferenzen", "projekte", "réalisations", "références", "cas clients", "nos clients", "projets", "casos de éxito", "casos de exito", "clientes", "trabajos", "proyectos", "portafolio", "projecten", "referenties", "klanten", "klantcases", "casos de sucesso", "projetos", "portfólio"},
	model.PagePartners:     {"partner", "partners", "partner program", "affiliate", "affiliates", "reseller", "resellers", "referral", "referrals", "refer a friend"},
	model.PageIntegrations: {"integrations", "integration", "technology partners", "apps", "connectors", "marketplace"},
	model.PageIndustries:   {"industry", "industries", "sectors", "verticals", "who we serve"},
	model.PageTrust:        {"security", "trust", "compliance", "legal", "privacy", "dpa"},
	model.PageCareers:      {"careers", "career", "jobs", "open roles", "open positions", "join our team", "work with us", "we're hiring", "karriere", "stellenangebote", "emplois", "carrières", "vacatures", "empleo"},
	model.PageReviews:      {"reviews", "testimonials", "testimonial", "customer reviews", "client reviews", "what our clients say", "what our customers say", "kind words", "avis clients", "bewertungen", "kundenstimmen", "kundenbewertungen", "recensioni", "testimonianze", "opiniones", "testimonios", "depoimentos", "avaliações", "recensies", "ervaringen", "beoordelingen", "omdömen", "anmeldelser", "opinie"},
	model.PageNews:         {"news", "press", "newsroom", "press releases", "in the news", "news and press", "latest news", "media centre", "media center", "aktuelles", "neuigkeiten", "presse", "actualités", "actualites", "noticias", "novedades", "prensa", "nieuws", "notizie", "nyheter", "nyheder", "uutiset", "aktualności"},
}

var ProbePaths = map[string][]string{
	model.PageAbout:        {"/about", "/about-us"},
	model.PageTeam:         {"/team"},
	model.PageProducts:     {"/products", "/services"},
	model.PageContact:      {"/contact"},
	model.PageOffices:      {"/locations"},
	model.PagePricing:      {"/pricing"},
	model.PageCaseStudies:  {"/customers", "/case-studies"},
	model.PagePartners:     {"/partners"},
	model.PageIntegrations: {"/integrations"},
	model.PageIndustries:   {"/industries"},
	model.PageTrust:        {"/security", "/trust", "/legal"},
	model.PageCareers:      {"/careers", "/jobs"},
}

var anchorPatterns = map[string]*regexp.Regexp{}

func init() {
	for _, keywords := range Keywords {
		for _, keyword := range keywords {
			anchorPatterns[keyword] = regexp.MustCompile(`(?i)\b` + regexp.QuoteMeta(keyword) + `\b`)
		}
	}
}
