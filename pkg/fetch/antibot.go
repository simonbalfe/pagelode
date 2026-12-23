package fetch

import "strings"

const (
	VendorCloudflare = "cloudflare"
	VendorDataDome   = "datadome"
)

func AntiBotSignals() []AntiBotSignal {
	return patterns.AntiBot
}

func ChallengeHeaders() []Header {
	return patterns.ChallengeHeaders
}

func ChallengeTitle(title string) bool {
	title = strings.ToLower(title)
	for _, candidate := range patterns.ChallengeTitles {
		if strings.Contains(title, candidate) {
			return true
		}
	}
	return false
}

func DetectAntiBot(document Document) string {
	for _, group := range [][]AntiBotSignal{patterns.VendorHints, patterns.AntiBot} {
		for _, signal := range group {
			if signal.seenIn(document) {
				return signal.Vendor
			}
		}
	}
	return ""
}

func (signal AntiBotSignal) seenIn(document Document) bool {
	for name, value := range document.Headers {
		for _, marker := range signal.Headers {
			if marker.Matches(name, value) {
				return true
			}
		}
	}
	for _, cookie := range document.Session.Cookies {
		for _, marker := range signal.Cookies {
			if marker.Matches(cookie.Name) {
				return true
			}
		}
	}
	return false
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
