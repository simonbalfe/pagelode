package detect

import (
	"testing"

	"github.com/simonbalfe/pagelode/internal/model"
)

func platformFindings(t *testing.T, html string) *Findings {
	page := testPage(t, "home", model.PageHome, "https://example.com/", "Example", html)
	findings := NewFindings()
	detectStorePlatforms([]model.Page{page}, nil, findings)
	return findings
}

func TestWooCommercePluginWithoutStore(t *testing.T) {
	findings := platformFindings(t, `<link rel="stylesheet" href="/wp-content/plugins/woocommerce/assets/css/woocommerce.css"><p>We are a law firm.</p>`)
	finding, _ := findings.Get("is_woocommerce")
	if !findings.True("is_woocommerce") || finding.Confidence != model.ConfidenceHigh {
		t.Fatalf("installed WooCommerce plugin = %+v", finding)
	}
	if findings.True("is_shopify") {
		t.Fatal("WooCommerce site marked as Shopify")
	}
}

func TestWooCommerceThemeCSSIgnored(t *testing.T) {
	if platformFindings(t, `<style>.woocommerce-page .et_pb_row{margin:0}.woocommerce ul.products{float:left}</style>`).True("is_woocommerce") {
		t.Fatal("theme CSS naming WooCommerce classes counted as the plugin")
	}
}

func TestShopifyStorefront(t *testing.T) {
	findings := platformFindings(t, `<script src="https://cdn.shopify.com/s/files/theme.js"></script>`)
	finding, _ := findings.Get("is_shopify")
	if !findings.True("is_shopify") || finding.Confidence != model.ConfidenceHigh {
		t.Fatalf("Shopify storefront = %+v", finding)
	}
	if findings.True("is_woocommerce") {
		t.Fatal("Shopify store marked as WooCommerce")
	}
}
