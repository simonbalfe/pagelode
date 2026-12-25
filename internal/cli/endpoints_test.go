package cli

import (
	"bytes"
	"encoding/json"
	"github.com/simonbalfe/pagelode/pkg/discovery"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestMapEndpointsCLIFromHAR(t *testing.T) {
	path := filepath.Join(t.TempDir(), "capture.har")
	data := `{"log":{"entries":[{"request":{"method":"GET","url":"https://example.com/api"},"response":{"status":200,"content":{"mimeType":"application/json","text":"{\"items\":[{\"id\":1}]}"}}}]}}`
	if err := os.WriteFile(path, []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
	app := &application{discoverer: discovery.New(nil)}
	var output bytes.Buffer
	if err := app.endpoints(Config{RequestTimeout: time.Second}, []string{"--har", path}, &output, &output); err != nil {
		t.Fatal(err)
	}
	var report discovery.Report
	if err := json.Unmarshal(output.Bytes(), &report); err != nil {
		t.Fatal(err)
	}
	if len(report.Endpoints) != 1 {
		t.Errorf("endpoints = %+v, want 1", report.Endpoints)
	}
}

func TestMapEndpointsCLIVerbosity(t *testing.T) {
	path := filepath.Join(t.TempDir(), "capture.har")
	if err := os.WriteFile(path, []byte(`{"log":{"entries":[{"request":{"method":"GET","url":"https://example.com/api"},"response":{"content":{"mimeType":"application/json"}}}]}}`), 0600); err != nil {
		t.Fatal(err)
	}
	app := &application{discoverer: discovery.New(nil)}
	for _, verbose := range []bool{false, true} {
		args := []string{"--har", path}
		if verbose {
			args = append([]string{"--verbose"}, args...)
		}
		var output bytes.Buffer
		if err := app.endpoints(Config{RequestTimeout: time.Second}, args, &output, &output); err != nil {
			t.Fatal(err)
		}
		if got := bytes.Contains(output.Bytes(), []byte(`"evidence"`)); got != verbose {
			t.Errorf("verbose=%t evidence present=%t", verbose, got)
		}
	}
}

func TestMapEndpointsCLIScriptsFromHAR(t *testing.T) {
	path := filepath.Join(t.TempDir(), "capture.har")
	data := `{"log":{"entries":[{"_resourceType":"script","request":{"method":"GET","url":"https://shop.acme.io/app.js"},"response":{"status":200,"content":{"mimeType":"application/javascript","text":"fetch(\"/api/cart\", {method: \"POST\"})"}}},{"request":{"method":"GET","url":"https://shop.acme.io/api/items"},"response":{"status":200,"content":{"mimeType":"application/json","text":"{\"items\":[]}"}}}]}}`
	if err := os.WriteFile(path, []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
	app := &application{discoverer: discovery.New(nil)}
	var output bytes.Buffer
	if err := app.endpoints(Config{RequestTimeout: time.Second}, []string{"--scripts", "--har", path, "https://shop.acme.io/"}, &output, &output); err != nil {
		t.Fatal(err)
	}
	var report discovery.Report
	if err := json.Unmarshal(output.Bytes(), &report); err != nil {
		t.Fatal(err)
	}
	if len(report.ScriptEndpoints) != 1 || report.ScriptEndpoints[0].URL != "https://shop.acme.io/api/cart" || report.ScriptEndpoints[0].Method != "POST" {
		t.Errorf("scriptEndpoints = %+v", report.ScriptEndpoints)
	}
}
