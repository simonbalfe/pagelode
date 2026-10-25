package browser

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"slices"
	"sync"

	"github.com/simonbalfe/pagelode/pkg/fetch"
)

type OneOff struct {
	client    *Client
	tasks     Tasks
	submitter Submitter
}

func NewOneOff(client *Client, tasks Tasks, submitter Submitter) *OneOff {
	return &OneOff{client: client, tasks: tasks, submitter: submitter}
}

func (o *OneOff) Fetch(ctx context.Context, targetURL string, session fetch.Session) (fetch.Document, error) {
	pinned, err := o.client.isolate()
	if err != nil {
		return fetch.Document{}, err
	}
	defer func() {
		closeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), rotationTimeout)
		defer cancel()
		if err := pinned.close(closeCtx); err != nil {
			slog.Warn("one-off identity not deleted by browser service", "identity", pinned.key, "error", err)
		}
	}()
	return NewSolver(pinned, o.tasks, o.submitter).Fetch(ctx, targetURL, session)
}

type isolated struct {
	client   *Client
	key      string
	proxyURL string

	mu    sync.Mutex
	nodes []*node
}

func (c *Client) isolate() (*isolated, error) {
	seed := make([]byte, 8)
	if _, err := rand.Read(seed); err != nil {
		return nil, fmt.Errorf("patchright: choose one-off identity: %w", err)
	}
	pinned := &isolated{client: c, key: fmt.Sprintf("once-%x", seed)}
	if c.identities != nil {
		pinned.proxyURL = c.identities.seededProxy(pinned.key)
	}
	return pinned, nil
}

func (i *isolated) Fetch(ctx context.Context, targetURL string, session fetch.Session) (fetch.Document, error) {
	return i.client.render(ctx, targetURL, session, nil, nil, i)
}

func (i *isolated) Capture(ctx context.Context, targetURL string, session fetch.Session, options fetch.CaptureOptions) (fetch.Document, error) {
	return i.client.render(ctx, targetURL, session, &options, nil, i)
}

func (i *isolated) served(target *node) {
	i.mu.Lock()
	defer i.mu.Unlock()
	if !slices.Contains(i.nodes, target) {
		i.nodes = append(i.nodes, target)
	}
}

func (i *isolated) close(ctx context.Context) error {
	i.mu.Lock()
	nodes := slices.Clone(i.nodes)
	i.mu.Unlock()
	var failures []error
	for _, target := range nodes {
		if err := i.client.do(ctx, target, http.MethodDelete, "/v1/identities/"+url.PathEscape(i.key), nil, nil); err != nil {
			failures = append(failures, err)
		}
	}
	return errors.Join(failures...)
}
