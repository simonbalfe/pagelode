package llm

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestMeterCostSumsOpenRouterUsage(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var request completionRequest
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil || request.Usage == nil || !request.Usage.Include {
			t.Errorf("usage not requested: %v", err)
		}
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"{}"},"finish_reason":"stop"}],"usage":{"cost":0.0015}}`))
	}))
	defer server.Close()
	client := New(Config{BaseURL: server.URL, Model: "openai/gpt-oss-20b"})
	ctx, spent := MeterCost(context.Background())
	for range 2 {
		var out map[string]any
		if err := client.complete(ctx, prompt{name: "test", schema: map[string]any{}}, &out); err != nil {
			t.Fatal(err)
		}
	}
	if got := spent(); got != 0.003 {
		t.Fatalf("spent %v, want 0.003", got)
	}
	var out map[string]any
	if err := client.complete(context.Background(), prompt{name: "unmetered", schema: map[string]any{}}, &out); err != nil {
		t.Fatal(err)
	}
	if got := spent(); got != 0.003 {
		t.Fatalf("an unmetered call changed the meter: %v", got)
	}
}
