package browser

import (
	"context"
	"time"

	"github.com/simonbalfe/pagelode/internal/quickenrich/fetch"
)

type Lightpanda struct {
	client  *Client
	timeout time.Duration
}

func (c *Client) Lightpanda(timeout time.Duration) *Lightpanda {
	return &Lightpanda{client: c, timeout: timeout}
}

func (l *Lightpanda) Fetch(ctx context.Context, targetURL string, session fetch.Session) (fetch.Document, error) {
	request := renderRequest{
		Engine:    "lightpanda",
		URL:       targetURL,
		TimeoutMS: l.timeout.Milliseconds(),
		WaitUntil: "domcontentloaded",
		SettleMS:  l.client.settle.Milliseconds(),
		Cookies:   session.Cookies,
	}
	preferred := 0
	if l.client.identities != nil {
		var slot int
		slot, _, request.ProxyURL = l.client.identities.identity(hostname(targetURL))
		preferred = slot % len(l.client.nodes)
	}
	var response renderResponse
	if _, err := l.client.renderAnywhere(ctx, preferred, request, &response); err != nil {
		return fetch.Document{}, err
	}
	return fetch.Document{
		Provider:   fetch.ProviderLightpanda,
		StatusCode: response.StatusCode,
		FinalURL:   response.FinalURL,
		HTML:       response.HTML,
		Type:       fetch.ContentHTML,
		Headers:    response.Headers,
		Session:    session,
	}, nil
}
