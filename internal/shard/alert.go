package shard

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"time"

	"github.com/simonbalfe/pagelode/internal/model"
)

const (
	alertTimeout          = 10 * time.Second
	pingTimeout           = 3 * time.Second
	heartbeatEvery        = 60 * time.Second
	pingEvery             = 5 * time.Second
	circuitBreakerMinSite = 100
	circuitBreakerRate    = 0.80
	timeoutBreakerRate    = 0.25
	deadBreakerRate       = 0.60
	slackPostMessageURL   = "https://slack.com/api/chat.postMessage"
)

type livePing struct {
	Run          string  `json:"run"`
	Worker       string  `json:"worker"`
	Shard        int     `json:"shard"`
	SitesDone    int     `json:"sites_done"`
	Rate         float64 `json:"rate"`
	CrawlSeconds float64 `json:"crawl_seconds"`
}

type telemetryClient struct {
	url    string
	key    string
	worker string
	client *http.Client
}

func newTelemetry(url string, key string) telemetryClient {
	name, _ := os.Hostname()
	if name == "" {
		name = "worker"
	}
	return telemetryClient{
		url:    url,
		key:    key,
		worker: name,
		client: &http.Client{Timeout: pingTimeout},
	}
}

func (t telemetryClient) ping(ctx context.Context, payload livePing) {
	if t.url == "" || t.key == "" {
		return
	}
	payload.Worker = t.worker
	body, err := json.Marshal(payload)
	if err != nil {
		return
	}
	reqCtx, cancel := context.WithTimeout(ctx, pingTimeout)
	defer cancel()
	request, err := http.NewRequestWithContext(reqCtx, http.MethodPost, t.url, bytes.NewReader(body))
	if err != nil {
		return
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Authorization", "Bearer "+t.key)
	response, err := t.client.Do(request)
	if err != nil {
		return
	}
	_ = response.Body.Close()
}

type Heartbeat struct {
	Run          string    `json:"run"`
	Shard        int       `json:"shard"`
	Pending      int       `json:"pending"`
	Total        int       `json:"total"`
	SitesDone    int       `json:"sites_done"`
	Restarts     int       `json:"restarts"`
	CrawlSeconds float64   `json:"crawl_seconds"`
	UpdatedAt    time.Time `json:"updated_at"`
}

func countLines(path string) int {
	file, err := os.Open(path)
	if err != nil {
		return 0
	}
	defer file.Close()
	buf := make([]byte, 32*1024)
	count := 0
	for {
		n, err := file.Read(buf)
		if n > 0 {
			count += bytes.Count(buf[:n], []byte{'\n'})
		}
		if err == io.EOF || err != nil {
			return count
		}
	}
}

type alerter struct {
	webhookURL string
	botToken   string
	channel    string
	apiURL     string
	client     *http.Client
}

func newAlerter(webhookURL string, botToken string, channel string) alerter {
	return alerter{
		webhookURL: webhookURL,
		botToken:   botToken,
		channel:    channel,
		apiURL:     slackPostMessageURL,
		client:     &http.Client{Timeout: alertTimeout},
	}
}

func (a alerter) notify(ctx context.Context, text string) {
	switch {
	case a.botToken != "" && a.channel != "":
		a.postBot(ctx, text)
	case a.webhookURL != "":
		a.postWebhook(ctx, text)
	}
}

func (a alerter) postBot(ctx context.Context, text string) {
	body, err := json.Marshal(struct {
		Channel string `json:"channel"`
		Text    string `json:"text"`
	}{Channel: a.channel, Text: text})
	if err != nil {
		slog.Warn("slack_alert_marshal", "error", err.Error())
		return
	}
	reqCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), alertTimeout)
	defer cancel()
	request, err := http.NewRequestWithContext(reqCtx, http.MethodPost, a.apiURL, bytes.NewReader(body))
	if err != nil {
		slog.Warn("slack_alert_request", "error", err.Error())
		return
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Authorization", "Bearer "+a.botToken)
	response, err := a.client.Do(request)
	if err != nil {
		slog.Warn("slack_alert_failed", "error", err.Error())
		return
	}
	defer response.Body.Close()
	var reply struct {
		OK    bool   `json:"ok"`
		Error string `json:"error"`
	}
	if err := json.NewDecoder(response.Body).Decode(&reply); err != nil {
		slog.Warn("slack_alert_decode", "error", err.Error())
		return
	}
	if !reply.OK {
		slog.Warn("slack_alert_rejected", "error", reply.Error)
	}
}

func (a alerter) postWebhook(ctx context.Context, text string) {
	body, err := json.Marshal(struct {
		Text string `json:"text"`
	}{Text: text})
	if err != nil {
		slog.Warn("slack_alert_marshal", "error", err.Error())
		return
	}
	reqCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), alertTimeout)
	defer cancel()
	request, err := http.NewRequestWithContext(reqCtx, http.MethodPost, a.webhookURL, bytes.NewReader(body))
	if err != nil {
		slog.Warn("slack_alert_request", "error", err.Error())
		return
	}
	request.Header.Set("Content-Type", "application/json")
	response, err := a.client.Do(request)
	if err != nil {
		slog.Warn("slack_alert_failed", "error", err.Error())
		return
	}
	defer response.Body.Close()
	if response.StatusCode >= 300 {
		slog.Warn("slack_alert_status", "status", response.StatusCode)
	}
}

func checkCircuitBreaker(shard int, counts Counts) error {
	if counts.Sites < circuitBreakerMinSite {
		return nil
	}
	failed := counts.Status[string(model.StatusBlocked)] + counts.Status[string(model.StatusError)]
	rate := float64(failed) / float64(counts.Sites)
	if rate >= circuitBreakerRate {
		return fmt.Errorf("shard %d circuit breaker tripped: %d of %d sites (%.1f%%) blocked or errored", shard, failed, counts.Sites, rate*100)
	}
	timeoutRate := float64(counts.SiteTimeout) / float64(counts.Sites)
	if timeoutRate >= timeoutBreakerRate {
		return fmt.Errorf("shard %d circuit breaker tripped: %d of %d sites (%.1f%%) hit site_timeout (box overloaded or timeout too tight)", shard, counts.SiteTimeout, counts.Sites, timeoutRate*100)
	}
	dead := counts.Status[string(model.StatusDead)]
	deadRate := float64(dead) / float64(counts.Sites)
	if deadRate >= deadBreakerRate {
		return fmt.Errorf("shard %d circuit breaker tripped: %d of %d sites (%.1f%%) marked dead (possible HTTP/DNS outage)", shard, dead, counts.Sites, deadRate*100)
	}
	return nil
}
