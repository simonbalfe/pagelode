package llm

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"
)

type Config struct {
	BaseURL        string
	APIKey         string
	Model          string
	MaxInputTokens int
	Timeout        time.Duration
	NoThinking     bool
	ProviderSort   string
}

type Client struct {
	config Config
	http   *http.Client
}

const (
	defaultBaseURL     = "https://openrouter.ai/api/v1"
	appTitle           = "pagelode-quickenrich"
	defaultInputTokens = 3000
	maxInputTokens     = 12000
	defaultTimeout     = 60 * time.Second
	charsPerToken      = 4
	maxResponseBytes   = 4 << 20
	errorBodyBytes     = 512
)

type prompt struct {
	name   string
	system string
	user   string
	schema map[string]any
}

func New(config Config) *Client {
	config.BaseURL = strings.TrimRight(strings.TrimSpace(config.BaseURL), "/")
	if config.BaseURL == "" {
		config.BaseURL = defaultBaseURL
	}
	if config.MaxInputTokens <= 0 {
		config.MaxInputTokens = defaultInputTokens
	}
	config.MaxInputTokens = min(config.MaxInputTokens, maxInputTokens)
	if config.Timeout <= 0 {
		config.Timeout = defaultTimeout
	}
	return &Client{config: config, http: &http.Client{Timeout: config.Timeout}}
}

func (c *Client) budget() int {
	return c.config.MaxInputTokens * charsPerToken
}

func (c *Client) complete(ctx context.Context, request prompt, out any) error {
	if c.config.Model == "" {
		return errors.New("llm: model not configured")
	}
	content, _, err := c.generate(ctx, request)
	if err != nil {
		return err
	}
	return decodeOutput(request.name, content, out)
}

func (c *Client) generate(ctx context.Context, call prompt) (string, float64, error) {
	switch {
	case isClaudeCode(c.config.Model):
		content, err := c.claudeCodeGenerate(ctx, call)
		return content, 0, err
	case isPi(c.config.Model):
		content, err := c.piGenerate(ctx, call)
		return content, 0, err
	default:
		content, cost, err := c.openRouterGenerate(ctx, call)
		addCost(ctx, cost)
		return content, cost, err
	}
}

func decodeOutput(name string, content string, out any) error {
	decoder := json.NewDecoder(strings.NewReader(content))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(out); err != nil {
		return fmt.Errorf("llm: %s decode output: %w", name, err)
	}
	return nil
}
