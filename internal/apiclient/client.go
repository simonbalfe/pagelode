package apiclient

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/simonbalfe/pagelode/internal/config"
)

type Client struct {
	baseURL string
	key     string
	http    *http.Client
}

func New(configuration config.Config) (*Client, error) {
	if configuration.APIURL == "" {
		return nil, errors.New("set PAGELODE_API_URL to the API base URL")
	}
	if configuration.APIKey == "" {
		return nil, errors.New("set PAGELODE_API_KEY to your API key")
	}
	return &Client{baseURL: configuration.APIURL, key: configuration.APIKey, http: &http.Client{}}, nil
}

func (c *Client) Call(ctx context.Context, method string, path string, body any, out io.Writer) error {
	var payload io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return err
		}
		payload = bytes.NewReader(raw)
	}
	request, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, payload)
	if err != nil {
		return err
	}
	request.Header.Set("Authorization", "Bearer "+c.key)
	if body != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	response, err := c.http.Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if response.StatusCode >= http.StatusMultipleChoices {
		return fmt.Errorf("%s %s: %s: %s", method, path, response.Status, errorMessage(response.Body))
	}
	_, err = io.Copy(out, response.Body)
	return err
}

func errorMessage(body io.Reader) string {
	raw, _ := io.ReadAll(io.LimitReader(body, 4<<10))
	var decoded struct {
		Error string `json:"error"`
	}
	if json.Unmarshal(raw, &decoded) == nil && decoded.Error != "" {
		return decoded.Error
	}
	return strings.TrimSpace(string(raw))
}
