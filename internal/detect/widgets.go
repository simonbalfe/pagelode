package detect

import (
	"regexp"

	"github.com/simonbalfe/pagelode/internal/model"
)

var chatSignatures = signatures(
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
	"gorgias", `\bconfig\.gorgias\.chat|\bgorgias-chat|\bgorgias-loaded\b`,
	"ada", `\bstatic\.ada\.support\b`,
	"liveperson", `\blptag\.liveperson\.net|\blpcdn\.lpsnmedia\.net|\bliveperson\.net`,
	"salesforce", `\bembeddedservice|\bembedded_svc`,
	"front", `\bchat-assets\.frontapp\.com|\bfrontapp\.com/chat`,
	"zoho salesiq", `\bsalesiq\.zoho|\$zoho\.salesiq\s*=\s*\$zoho\.salesiq\s*\|\|\s*\{\s*widgetcode|\bzsiqscript\b`,
	"jivochat", `\bcode\.jivosite\.com|\bcdn\.jivosite\.com`,
	"smartsupp", `\bsmartsuppchat\.com|\bsmartsupp\.com/loader`,
	"chatra", `\bcall\.chatra\.io`,
	"helpcrunch", `\bwidget\.helpcrunch\.com`,
	"chatbase", `\bchatbase\.co/embed\.min\.js`,
	"botpress", `\bcdn\.botpress\.cloud`,
	"landbot", `\bcdn\.landbot\.io`,
	"kommunicate", `\bwidget\.kommunicate\.io`,
	"palmate", `\bpublic\.palmate\.ai`,
	"aitwin", `\baitwin\.vercel\.app/widget-frame`,
	"shopify inbox", `\bcdn\.shopify\.com/storefront/web-components/chat\.js`,
	"userlike", `\buserlike-cdn-widgets\b|\bcdn\.userlike\.com`,
	"pure chat", `\bapp\.purechat\.com`,
	"snapengage", `\bcode\.snapengage\.com`,
	"zopim", `\bv2\.zopim\.com`,
	"comm100", `\bvue\.comm100\.com|\bchatserver\.comm100\.com`,
	"trengo", `\bstatic\.widget\.trengo\.eu`,
	"chatwoot", `\bchatwootsdk\b`,
	"reamaze", `\bcdn\.reamaze\.com`,
	"gist", `\bwidget\.getgist\.com`,
	"podium", `\bconnect\.podium\.com/widget\.js`,
	"liveagent", `\bladesk\.com/scripts/track\.js`,
	"brevo conversations", `\bconversations-widget\.(?:brevo|sendinblue)\.com`,
	"kustomer", `\bcdn\.kustomerapp\.com/chat-web`,
	"gladly", `\bcdn\.gladly\.com/chat-sdk`,
	"leadconnector", `\bwidgets\.leadconnectorhq\.com/loader\.js|\bleadconnectorhq\.com/chat-widget`,
	"talkfurther", `\bjs\.talkfurther\.com`,
	"roof ai", `\bcdn\.roof\.ai/webchat`,
	"rentcafe chat", `\brentcafe\.com/[^"' ]*help-widget-(?:rcc|chat)`,
	"joinf", `\bchat\.site\.joinf\.com`,
	"whatsapp chat", `/plugins/(?:chaty|wp-whatsapp-chat|click-to-chat-for-whatsapp|wp-whatsapp|creame-whatsapp-me|joinchat)/|\bht_ctc_chat_var\b|\bnjt_wa\b|\bnta-whatsapp`,
	"geekybot", `/plugins/geeky-bot/`,
	"chat widget", `\bchat-widget(?:\.min)?\.js\b|[a-z0-9_.-]*(?:chat-?bot|web-?chat|live-?chat|chat[-_]popup)[a-z0-9_.-]*\.js\b`,
)

var (
	notWidget     = regexp.MustCompile(`\b(?:disable|hide|remove)[-_]`)
	resourceHints = regexp.MustCompile(`<link\s[^>]*rel="(?:preconnect|dns-prefetch)"[^>]*>|<meta\s[^>]*http-equiv="content-security-policy"[^>]*>`)
)

func detectWidgets(snapshot model.Snapshot, findings *Findings) {
	pages := fetchedPages(snapshot)
	techs := siteTechnologies(snapshot)
	detectVendorWidget(pages, findings, "chat", "has_chat", chatSignatures, techs, "Live chat")
	detectStorePlatforms(pages, techs, findings)
	detectAdTags(pages, techs, findings)
	detectAdLibraries(snapshot.Site, findings)
	detectBooking(snapshot, pages, techs, findings)
	detectLogin(snapshot, pages, findings)
}

func detectVendorWidget(pages []model.Page, findings *Findings, topic string, attribute string, list []signature, techs []techHit, categories ...string) {
	var result tally
	for _, page := range pages {
		for _, hit := range matchSignatures(resourceHints.ReplaceAllString(codeCorpus(page), " "), list) {
			if notWidget.MatchString(hit.matched) {
				continue
			}
			evidence := hit.proof(topic+".vendor_script", pageURL(page))
			result.add(model.ConfidenceHigh, model.MethodCode, evidence)
		}
	}
	for _, hit := range techs {
		if hit.in(categories...) {
			result.add(model.ConfidenceHigh, model.MethodCode, techProof(hit))
		}
	}
	result.set(findings, attribute)
}
