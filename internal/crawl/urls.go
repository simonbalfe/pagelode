package crawl

import (
	"errors"
	"fmt"
	"net/url"
	"strings"

	"github.com/simonbalfe/pagelode/internal/links"
)

func normalizeWebsite(website string) (string, error) {
	value := strings.ToLower(strings.Join(strings.Fields(website), ""))
	if index := strings.Index(value, "://"); index >= 0 {
		value = value[index+3:]
	}
	if index := strings.IndexAny(value, "/?#"); index >= 0 {
		value = value[:index]
	}
	if index := strings.LastIndex(value, "@"); index >= 0 {
		value = value[index+1:]
	}
	value = strings.TrimSuffix(value, ".")
	if value == "" {
		return "", errors.New("crawl: website is empty")
	}
	parsed, err := url.Parse("https://" + value)
	if err != nil || parsed.Hostname() == "" {
		return "", fmt.Errorf("crawl: invalid website %q", website)
	}
	return value, nil
}

func candidates(host string) []string {
	alternate := "www." + host
	if bare, ok := strings.CutPrefix(host, "www."); ok {
		alternate = bare
	}
	return []string{"https://" + host, "https://" + alternate, "http://" + host}
}

func (r *run) homeNormalized() string {
	normalized, _ := links.Normalize(r.homeURL, "")
	return normalized
}

func hostname(raw string) string {
	parsed, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	return strings.ToLower(parsed.Hostname())
}

func origin(raw string) string {
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Host == "" {
		return ""
	}
	return fmt.Sprintf("%s://%s", parsed.Scheme, parsed.Host)
}

func urlPath(raw string) string {
	parsed, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	return parsed.Path
}
