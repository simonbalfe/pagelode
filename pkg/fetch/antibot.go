package fetch

import "strings"

const (
	VendorCloudflare = "cloudflare"
	VendorDataDome   = "datadome"
)

func DetectAntiBot(document Document) string {
	for _, signal := range patterns.AntiBot {
		for _, header := range signal.Headers {
			if _, ok := headerLookup(document.Headers, header); ok {
				return signal.Vendor
			}
		}
		for _, cookie := range document.Session.Cookies {
			for _, prefix := range signal.CookiePrefixes {
				if strings.HasPrefix(cookie.Name, prefix) {
					return signal.Vendor
				}
			}
		}
	}
	return ""
}

func headerLookup(headers map[string]string, name string) (string, bool) {
	if value, ok := headers[name]; ok {
		return value, true
	}
	for key, value := range headers {
		if strings.EqualFold(key, name) {
			return value, true
		}
	}
	return "", false
}
