package tech

import "github.com/simonbalfe/pagelode/pkg/textmatch"

const (
	CategoryChat      = "chat"
	CategoryConsent   = "cookie_consent"
	CategoryEcommerce = "ecommerce"
	CategoryBNPL      = "bnpl"
	CategoryBooking   = "booking"
	CategoryVideo     = "video"
	CategoryCDN       = "cdn"
	CategoryAntibot   = "antibot"
	CategoryCaptcha   = "captcha"
)

type signature struct {
	name     string
	category string
	pattern  textmatch.Pattern
}

func signatures(category string, pairs ...string) []signature {
	list := make([]signature, 0, len(pairs)/2)
	for i := 0; i+1 < len(pairs); i += 2 {
		list = append(list, signature{name: pairs[i], category: category, pattern: textmatch.MustCompile(`(?i)` + pairs[i+1])})
	}
	return list
}

var widgetSignatures = concat(
	signatures(CategoryChat,
		"intercom", `\bwidget\.intercom\.io|\bjs\.intercomcdn\.com`,
		"drift", `\bjs\.driftt\.com`,
		"hubspot", `\bjs\.usemessages\.com`,
		"zendesk", `\bstatic\.zdassets\.com/ekr/snippet\.js`,
		"livechat", `\bcdn\.livechatinc\.com`,
		"tawk.to", `\bembed\.tawk\.to\b`,
		"crisp", `\bclient\.crisp\.chat\b`,
		"tidio", `\bcode\.tidio\.co\b`,
		"freshchat", `\bwchat\.freshchat\.com`,
		"qualified", `\bjs\.qualified\.com`,
		"olark", `\bstatic\.olark\.com|\bolark\.identify|\bolark\(`,
		"gorgias", `\bconfig\.gorgias\.chat|\bgorgias-chat`,
		"ada", `\bstatic\.ada\.support\b`,
		"liveperson", `\blptag\.liveperson\.net|\blpcdn\.lpsnmedia\.net|\bliveperson\.net`,
		"salesforce", `\bembeddedservice|\bembedded_svc`,
		"front", `\bchat-assets\.frontapp\.com|\bfrontapp\.com/chat`,
	),
	signatures(CategoryConsent,
		"onetrust", `\bcdn\.cookielaw\.org|\botsdkstub|\boptanon`,
		"cookiebot", `\bconsent\.cookiebot\.(com|eu)\b`,
		"trustarc", `\bconsent\.trustarc\.com`,
		"osano", `\bcmp\.osano\.com`,
		"usercentrics", `\busercentrics`,
		"didomi", `\bsdk\.privacy-center\.org|\bdidomi`,
		"quantcast_choice", `\bquantcast\.mgr\.consensu\.org|\bcmp\.quantcast\.com|\bcmp\.inmobi\.com`,
		"cookieyes", `\bcdn-cookieyes\.com`,
		"termly", `\bapp\.termly\.io`,
		"iubenda", `\biubenda`,
		"complianz", `\bcomplianz|\bcmplz`,
		"klaro", `\bklaro(\.min)?\.js|\bklaroconfig`,
		"google_consent_mode", `\bgtag\(\s*['"]consent['"]\s*,\s*['"]default['"]`,
	),
	signatures(CategoryEcommerce,
		"shopify", `\bcdn\.shopify\.com|\bshopify\.theme\b`,
		"woocommerce", `\bwoocommerce|\bwc-ajax\b`,
		"bigcommerce", `\bcdn\d*\.bigcommerce\.com|\bbigcommerce\.com/s-`,
		"magento", `\btext/x-magento-init|["/]mage/|\bmage\.(cookies|init|apply)\b|\bmagento`,
		"salesforce_commerce_cloud", `\bdemandware`,
		"wix_stores", `\bwixstores|\bwix-ecommerce|\becom\.wixapps\.net`,
		"squarespace_commerce", `\bsquarespace-commerce|\bsqs-add-to-cart-button|\bcommerce\.squarespace`,
		"prestashop", `\bprestashop`,
		"shopware", `\bshopware`,
		"ecwid", `\bapp\.ecwid\.com|\becwid`,
		"snipcart", `\bcdn\.snipcart\.com|\bsnipcart`,
	),
	signatures(CategoryBNPL,
		"affirm", `\bcdn1\.affirm\.com|\baffirm-as-low-as`,
		"klarna", `\bklarnacdn\.net|\bklarna-placement`,
		"afterpay", `\bjs\.afterpay\.com|\bafterpay-placement|\bclearpay`,
		"sezzle", `\bwidget\.sezzle\.com`,
		"zip", `\bstatic\.zip\.co\b`,
		"paypal_pay_later", `\bpaypal\.com/sdk/js[^"' ]*enable-funding=[^"' ]*paylater|\bdata-pp-message`,
		"shop_pay_installments", `\bshopify-payment-terms`,
		"bread", `\bbreadpayments\.com|\bgetbread\.com|\bbread-checkout`,
		"splitit", `\bsplitit`,
		"uplift", `\buplift\.com|\buplift-platform`,
	),
	signatures(CategoryBooking,
		"calendly", `\bassets\.calendly\.com|\bcalendly\.com/`,
		"hubspot_meetings", `\bmeetings\.hubspot\.com`,
		"chili_piper", `\bjs\.chilipiper\.com|\bchilipiper\.com/`,
		"acuity", `\bacuityscheduling\.com`,
		"cal.com", `//(app\.)?cal\.com/`,
		"savvycal", `\bsavvycal\.com`,
		"microsoft_bookings", `\boutlook\.office365\.com/book|\boutlook\.office\.com/book`,
		"google_appointments", `\bcalendar\.app\.google\b`,
		"square_appointments", `\bsquareup\.com/appointments|\bsquare\.site/book`,
		"setmore", `\bsetmore\.com`,
		"mindbody", `\bmindbodyonline\.com|\bmindbody\.io`,
		"zocdoc", `\bzocdoc\.com`,
		"vagaro", `\bvagaro\.com`,
		"jane_app", `\bjaneapp\.com`,
		"opentable", `\bopentable\.com`,
		"resy", `\bresy\.com`,
	),
	signatures(CategoryVideo,
		"youtube", `\byoutube\.com/embed|\byoutube-nocookie\.com`,
		"vimeo", `\bplayer\.vimeo\.com`,
		"wistia", `\bfast\.wistia\.(net|com)`,
		"vidyard", `\bplay\.vidyard\.com`,
		"loom", `\bloom\.com/embed`,
		"brightcove", `\bplayers\.brightcove\.net`,
		"jw_player", `\bjwplatform\.com|\bcdn\.jwplayer\.com|\bjwpcdn\.com`,
	),
)

func concat(lists ...[]signature) []signature {
	var all []signature
	for _, list := range lists {
		all = append(all, list...)
	}
	return all
}

func Widgets(input Input) []Finding {
	return matchSignatures(codeCorpus(input), widgetSignatures)
}

func matchSignatures(corpus string, list []signature) []Finding {
	folded := textmatch.Fold(corpus)
	var findings []Finding
	for _, sig := range list {
		location := sig.pattern.FindStringIndex(corpus, folded)
		if location == nil {
			continue
		}
		findings = append(findings, Finding{Name: sig.name, Category: sig.category, Confidence: ConfidenceHigh, Evidence: snippet(corpus, location[0], location[1])})
	}
	return findings
}
