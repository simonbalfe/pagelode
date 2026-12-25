package shard

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/simonbalfe/pagelode/internal/model"
)

func TestBuildHardPoolClassifiesSites(t *testing.T) {
	yes := true
	sites := map[string]model.Site{
		"1": {CompanyID: "1", Website: "clean.com", CrawlStatus: model.StatusPagesCrawled},
		"2": {CompanyID: "2", Website: "js.com", CrawlStatus: model.StatusPagesCrawled, RenderSkipped: true},
		"3": {CompanyID: "3", Website: "cf.com", CrawlStatus: model.StatusBlocked, Blocked: true, HasCloudflare: &yes},
		"4": {CompanyID: "4", Website: "dd.com", CrawlStatus: model.StatusBlocked, Blocked: true, AntibotVendor: "datadome"},
		"5": {CompanyID: "5", Website: "slow.com", CrawlStatus: model.StatusPagesCrawled, SiteTimeout: true},
		"6": {CompanyID: "6", Website: "err.com", CrawlStatus: model.StatusError},
	}
	csvBytes, count, err := buildHardPool(sites)
	if err != nil {
		t.Fatalf("buildHardPool: %v", err)
	}
	if count != 5 {
		t.Fatalf("count = %d, want 5", count)
	}
	body := string(csvBytes)
	for _, want := range []string{"company_id,website,reason", "2,js.com,needs_js", "3,cf.com,blocked:cloudflare", "4,dd.com,blocked:datadome", "5,slow.com,site_timeout", "6,err.com,error"} {
		if !strings.Contains(body, want) {
			t.Fatalf("missing %q in:\n%s", want, body)
		}
	}
	if strings.Contains(body, "clean.com") {
		t.Fatalf("clean site should not be in hard pool:\n%s", body)
	}
}

func TestCircuitBreaker(t *testing.T) {
	small := Counts{Sites: 50, Status: map[string]int{string(model.StatusBlocked): 45}}
	if err := checkCircuitBreaker(1, small); err != nil {
		t.Fatalf("small shard should not trip: %v", err)
	}
	ok := Counts{Sites: 1000, Status: map[string]int{string(model.StatusBlocked): 200, string(model.StatusError): 50}}
	if err := checkCircuitBreaker(1, ok); err != nil {
		t.Fatalf("25%% failure should not trip: %v", err)
	}
	bad := Counts{Sites: 1000, Status: map[string]int{string(model.StatusBlocked): 700, string(model.StatusError): 120}}
	if err := checkCircuitBreaker(2, bad); err == nil {
		t.Fatal("82% failure should trip circuit breaker")
	}
	slow := Counts{Sites: 1000, SiteTimeout: 260, Status: map[string]int{string(model.StatusPagesCrawled): 700}}
	if err := checkCircuitBreaker(3, slow); err == nil {
		t.Fatal("26% site_timeout should trip circuit breaker")
	}
	deadSpike := Counts{Sites: 1000, Status: map[string]int{string(model.StatusDead): 650, string(model.StatusPagesCrawled): 350}}
	if err := checkCircuitBreaker(4, deadSpike); err == nil {
		t.Fatal("65% dead should trip circuit breaker")
	}
}

func TestSlackAlerterPostsJSON(t *testing.T) {
	var received string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var payload struct {
			Text string `json:"text"`
		}
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Errorf("decode: %v", err)
		}
		received = payload.Text
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	newAlerter(server.URL, "", "").notify(context.Background(), "shard 1 done")
	if received != "shard 1 done" {
		t.Fatalf("received %q, want %q", received, "shard 1 done")
	}
}

func TestSlackBotAlerterPostsMessage(t *testing.T) {
	var auth, channel, text string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth = r.Header.Get("Authorization")
		var payload struct {
			Channel string `json:"channel"`
			Text    string `json:"text"`
		}
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Errorf("decode: %v", err)
		}
		channel, text = payload.Channel, payload.Text
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer server.Close()

	a := newAlerter("", "xoxb-test", "D12345")
	a.apiURL = server.URL
	a.notify(context.Background(), "shard 2 done")
	if auth != "Bearer xoxb-test" || channel != "D12345" || text != "shard 2 done" {
		t.Fatalf("got auth=%q channel=%q text=%q", auth, channel, text)
	}
}
