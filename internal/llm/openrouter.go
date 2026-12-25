package llm

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"
)

type message struct {
	Role    string `json:"role"`
	Content any    `json:"content"`
}

type contentPart struct {
	Type         string        `json:"type"`
	Text         string        `json:"text"`
	CacheControl *cacheControl `json:"cache_control,omitempty"`
}

type cacheControl struct {
	Type string `json:"type"`
}

type jsonSchema struct {
	Name   string         `json:"name"`
	Strict bool           `json:"strict"`
	Schema map[string]any `json:"schema"`
}

type responseFormat struct {
	Type       string     `json:"type"`
	JSONSchema jsonSchema `json:"json_schema"`
}

type providerPreferences struct {
	RequireParameters bool   `json:"require_parameters"`
	Sort              string `json:"sort,omitempty"`
}

type completionRequest struct {
	Model          string              `json:"model"`
	Messages       []message           `json:"messages"`
	Temperature    *float64            `json:"temperature,omitempty"`
	ResponseFormat responseFormat      `json:"response_format"`
	Provider       providerPreferences `json:"provider"`
	Usage          *usageOption        `json:"usage,omitempty"`
	Reasoning      *reasoningOption    `json:"reasoning,omitempty"`
}

type reasoningOption struct {
	Enabled bool `json:"enabled"`
}

type usageOption struct {
	Include bool `json:"include"`
}

type providerError struct {
	Message string          `json:"message"`
	Code    json.RawMessage `json:"code"`
}

func (e *providerError) describe() string {
	if e == nil {
		return ""
	}
	text := e.Message
	if code := strings.Trim(string(e.Code), `"`); code != "" && code != "null" {
		text = code + ": " + text
	}
	return truncate(strings.TrimSpace(text), errorBodyBytes)
}

type completionChoice struct {
	Message struct {
		Content *string `json:"content"`
		Refusal *string `json:"refusal"`
	} `json:"message"`
	FinishReason string         `json:"finish_reason"`
	Error        *providerError `json:"error"`
}

type completionResponse struct {
	Error   *providerError     `json:"error"`
	Choices []completionChoice `json:"choices"`
	Usage   struct {
		Cost float64 `json:"cost"`
	} `json:"usage"`
}

var fixedTemperatureModels = regexp.MustCompile(`(^|/)(claude-(opus|sonnet|fable)-5|gpt-5)`)

func temperatureFor(model string) *float64 {
	if fixedTemperatureModels.MatchString(model) {
		return nil
	}
	zero := 0.0
	return &zero
}

func (c *Client) openRouterGenerate(ctx context.Context, call prompt) (string, float64, error) {
	request, err := c.openRouterRequest(ctx, call)
	if err != nil {
		return "", 0, err
	}
	response, err := c.http.Do(request)
	if err != nil {
		return "", 0, fmt.Errorf("llm: %s request: %w", call.name, err)
	}
	defer response.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(response.Body, maxResponseBytes))
	if err != nil {
		return "", 0, fmt.Errorf("llm: %s read response: %w", call.name, err)
	}
	envelope, err := openRouterEnvelope(call.name, response.StatusCode, raw)
	if err != nil {
		return "", 0, err
	}
	content, err := choiceContent(call.name, envelope.Choices[0])
	return content, envelope.Usage.Cost, err
}

func (c *Client) openRouterRequest(ctx context.Context, call prompt) (*http.Request, error) {
	body, err := json.Marshal(completionRequest{
		Usage:       &usageOption{Include: true},
		Model:       c.config.Model,
		Messages:    []message{{Role: "system", Content: []contentPart{{Type: "text", Text: call.system, CacheControl: &cacheControl{Type: "ephemeral"}}}}, {Role: "user", Content: call.user}},
		Temperature: temperatureFor(c.config.Model),
		ResponseFormat: responseFormat{
			Type:       "json_schema",
			JSONSchema: jsonSchema{Name: call.name, Strict: true, Schema: call.schema},
		},
		Provider:  providerPreferences{RequireParameters: true, Sort: providerSort(c.config.ProviderSort)},
		Reasoning: reasoningFor(c.config.NoThinking),
	})
	if err != nil {
		return nil, fmt.Errorf("llm: encode request: %w", err)
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, c.config.BaseURL+"/chat/completions", bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("llm: build request: %w", err)
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Accept", "application/json")
	request.Header.Set("X-Title", appTitle)
	if c.config.APIKey != "" {
		request.Header.Set("Authorization", "Bearer "+c.config.APIKey)
	}
	return request, nil
}

func openRouterEnvelope(name string, status int, raw []byte) (completionResponse, error) {
	var envelope completionResponse
	decodeErr := json.Unmarshal(raw, &envelope)
	if status < 200 || status > 299 {
		detail := truncate(strings.TrimSpace(string(raw)), errorBodyBytes)
		if decodeErr == nil && envelope.Error != nil {
			detail = envelope.Error.describe()
		}
		return envelope, fmt.Errorf("llm: %s provider status %d: %s", name, status, detail)
	}
	if decodeErr != nil {
		return envelope, fmt.Errorf("llm: %s decode response: %w", name, decodeErr)
	}
	if envelope.Error != nil {
		return envelope, fmt.Errorf("llm: %s provider error: %s", name, envelope.Error.describe())
	}
	if len(envelope.Choices) == 0 {
		return envelope, fmt.Errorf("llm: %s response has no choices", name)
	}
	return envelope, nil
}

func choiceContent(name string, choice completionChoice) (string, error) {
	if choice.Error != nil || choice.FinishReason == "error" {
		detail := choice.Error.describe()
		if detail == "" {
			detail = "finish_reason error"
		}
		return "", fmt.Errorf("llm: %s provider error: %s", name, detail)
	}
	if choice.Message.Refusal != nil && *choice.Message.Refusal != "" {
		return "", fmt.Errorf("llm: %s refused: %s", name, truncate(*choice.Message.Refusal, errorBodyBytes))
	}
	if choice.FinishReason == "length" {
		return "", fmt.Errorf("llm: %s response truncated", name)
	}
	if choice.Message.Content == nil || strings.TrimSpace(*choice.Message.Content) == "" {
		return "", fmt.Errorf("llm: %s response has empty content", name)
	}
	return *choice.Message.Content, nil
}

func reasoningFor(noThinking bool) *reasoningOption {
	if !noThinking {
		return nil
	}
	return &reasoningOption{Enabled: false}
}

func providerSort(sort string) string {
	if sort == "none" {
		return ""
	}
	return sort
}
