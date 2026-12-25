package detect

import "github.com/simonbalfe/pagelode/internal/model"

var (
	shopifySignatures     = signatures("shopify", `\bcdn\.shopify\.com|\bshopify\.theme\b`)
	woocommerceSignatures = signatures("woocommerce", `/plugins/woocommerce/|\bwc-ajax\b|\bwoocommerce-no-js\b|\bwc_add_to_cart_params\b`)
)

func detectStorePlatforms(pages []model.Page, techs []techHit, findings *Findings) {
	if shopify := platformProofs(pages, techs, "shopify", shopifySignatures, "Shopify"); len(shopify) > 0 {
		setTrue(findings, "is_shopify", model.ConfidenceHigh, model.MethodCode, shopify...)
	}
	if woocommerce := platformProofs(pages, techs, "woocommerce", woocommerceSignatures, "WooCommerce"); len(woocommerce) > 0 {
		setTrue(findings, "is_woocommerce", model.ConfidenceHigh, model.MethodCode, woocommerce...)
	}
}

func platformProofs(pages []model.Page, techs []techHit, topic string, list []signature, techName string) []model.Proof {
	var proofs []model.Proof
	for _, page := range pages {
		for _, hit := range matchSignatures(codeCorpus(page), list) {
			proofs = append(proofs, hit.proof(topic+".platform_code", pageURL(page)))
		}
	}
	for _, hit := range techs {
		if hit.name == techName {
			proofs = append(proofs, techProof(hit))
		}
	}
	return proofs[:min(len(proofs), 5)]
}
