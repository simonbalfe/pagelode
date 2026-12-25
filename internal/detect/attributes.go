package detect

const Version = "2026.11.18"

type Kind string

const (
	Bool   Kind = "bool"
	List   Kind = "list"
	Int    Kind = "int"
	Text   Kind = "text"
	Number Kind = "number"
)

type Attribute struct {
	Name string
	Kind Kind
}

var Attributes = []Attribute{
	{"has_blog", Bool},
	{"blog_last_post_date", Text},
	{"business_model", Text},
	{"is_ai_native", Bool},
	{"is_ai_enabled", Bool},
	{"has_free_trial", Bool},
	{"has_subscriptions", Bool},
	{"lowest_price_amount", Number},
	{"highest_price_amount", Number},
	{"is_shopify", Bool},
	{"is_woocommerce", Bool},
	{"is_saas", Bool},
	{"offers_demo", Bool},
	{"has_mobile_app", Bool},
	{"has_reviews", Bool},
	{"has_google_reviews", Bool},
	{"has_testimonials", Bool},
	{"integration_names", List},
	{"has_knowledge_base", Bool},
	{"has_chat", Bool},
	{"has_affiliate_referral_reseller_program", Bool},
	{"has_esg", Bool},
	{"certs", List},
	{"awards", List},
	{"hq_phone", Text},
	{"has_case_studies", Bool},
	{"industries_of_customers", List},
	{"has_careers_page", Bool},
	{"ats_vendor", Text},
	{"has_api_docs", Bool},
	{"has_mcp", Bool},
	{"is_parked_domain", Bool},
	{"is_live", Bool},
	{"final_domain", Text},
	{"has_login", Bool},
	{"ownership_certs", List},
	{"has_booking_calendar", Bool},
	{"support_channels", List},
	{"last_website_update", Text},
	{"has_newsletter", Bool},
	{"has_dpa", Bool},
	{"has_youtube_channel", Bool},
	{"ad_pixels", List},
	{"ad_library_ads", List},
	{"site_languages", List},
	{"has_academy", Bool},
	{"has_newsroom", Bool},
	{"has_comparison_pages", Bool},
	{"competitor_names", List},
	{"has_persona_pages", Bool},
	{"email_provider", Text},
	{"email_security_gateway", Text},
	{"email_senders", List},
	{"dmarc_policy", Text},
	{"domain_verifications", List},
	{"dns_provider", Text},
	{"domain_age", Text},
	{"website_gaps", List},
	{"company_type", Text},
	{"icp_departments", List},
	{"icp_titles", List},
	{"icp_regions", List},
	{"is_mainly_crypto", Bool},
	{"customer_names", List},
	{"runs_cold_email", Bool},
}
