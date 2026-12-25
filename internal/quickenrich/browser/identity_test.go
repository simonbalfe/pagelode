package browser

import (
	"context"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/simonbalfe/pagelode/internal/quickenrich/fetch"
)

func TestRepeatedBlocksRotateToNewIdentityAndSession(t *testing.T) {
	server, requests := fakeService(t, http.StatusOK, `{"status_code":403}`)
	identities, err := NewIdentities("http://user-{session}:secret@proxy.example:1000", 1)
	if err != nil {
		t.Fatal(err)
	}
	client, err := New([]string{server.URL}, "", 0, Slots{Patchright: 4, Lightpanda: 4}, identities)
	if err != nil {
		t.Fatal(err)
	}
	identities.Escalate("shop.example")
	ctx := context.Background()

	fetchItem(t, client, ctx)
	first := <-requests
	firstKey, firstProxy := first.body["identity"].(string), first.body["proxy_url"].(string)
	if firstKey == "" || strings.Contains(firstProxy, "{session}") || !strings.HasPrefix(firstProxy, "http://user-") {
		t.Fatalf("first render identity = %q, proxy = %q; want a key and a concrete session proxy", firstKey, firstProxy)
	}

	fetchItem(t, client, ctx)
	if second := <-requests; second.body["identity"] != firstKey {
		t.Fatalf("second render identity = %v, want %q before rotation", second.body["identity"], firstKey)
	}
	if rotation := <-requests; rotation.method != http.MethodDelete || rotation.path != "/v1/identities/"+firstKey {
		t.Fatalf("after two blocks request = %s %s, want DELETE /v1/identities/%s", rotation.method, rotation.path, firstKey)
	}

	fetchItem(t, client, ctx)
	third := <-requests
	if third.body["identity"] == firstKey || third.body["proxy_url"] == firstProxy {
		t.Errorf("after rotation identity = %v, proxy = %v; want a new key and session", third.body["identity"], third.body["proxy_url"])
	}
}

func TestBlocksWithoutStickyProxyKeepIdentity(t *testing.T) {
	server, requests := fakeService(t, http.StatusOK, `{"status_code":403}`)
	client := newClient(t, server.URL, "", "http://user:secret@proxy.example:1000")
	ctx := context.Background()
	for range 3 {
		fetchItem(t, client, ctx)
	}
	keys := map[any]bool{}
	for range 3 {
		record := <-requests
		if record.method != http.MethodPost {
			t.Fatalf("request = %s %s; want only renders when the proxy cannot change session", record.method, record.path)
		}
		keys[record.body["identity"]] = true
	}
	if len(keys) != 1 {
		t.Errorf("identities used = %v, want one", keys)
	}
}

func fetchItem(t *testing.T, client *Client, ctx context.Context) {
	t.Helper()
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if _, err := client.Fetch(ctx, "https://shop.example/item", fetch.Session{}); err != nil {
		t.Fatal(err)
	}
}

const stickyTemplate = "http://user-{session}:secret@proxy.example:1000"

func TestIdentitiesMapHostsToStableSlots(t *testing.T) {
	identities, err := NewIdentities(stickyTemplate, 4)
	if err != nil {
		t.Fatal(err)
	}
	proxies := map[int]string{}
	for index := range 64 {
		host := fmt.Sprintf("host-%d.example", index)
		identities.Escalate(host)
		slot, key, proxyURL := identities.identity(host)
		againSlot, againKey, againProxy := identities.identity(strings.ToUpper(host))
		if againSlot != slot || againKey != key || againProxy != proxyURL {
			t.Errorf("identity(%q) = %d %s %s, identity(upper) = %d %s %s; want the same identity", host, slot, key, proxyURL, againSlot, againKey, againProxy)
		}
		if got := identities.ProxyFor(host); got != proxyURL {
			t.Errorf("ProxyFor(%q) = %q, want the browser identity's proxy %q", host, got, proxyURL)
		}
		proxies[slot] = proxyURL
	}
	if got, want := len(proxies), 4; got != want {
		t.Fatalf("slots used by 64 hosts = %d, want %d", got, want)
	}
	if got := slices.Compact(slices.Sorted(maps.Values(proxies))); len(got) != 4 {
		t.Errorf("distinct slot proxies = %v, want one session per slot", got)
	}
}

func TestRotationOnlyMovesBlockedSlot(t *testing.T) {
	base := "pl-" + shortHash(stickyTemplate)
	initialKeys := []string{base + "-g0", base + "-s1-g0", base + "-s2-g0"}
	for _, test := range []struct {
		name     string
		blocked  int
		wantKeys []string
	}{
		{name: "slot 0", blocked: 0, wantKeys: []string{base + "-g1", base + "-s1-g0", base + "-s2-g0"}},
		{name: "slot 2", blocked: 2, wantKeys: []string{base + "-g0", base + "-s1-g0", base + "-s2-g1"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			identities, err := NewIdentities(stickyTemplate, 3)
			if err != nil {
				t.Fatal(err)
			}
			hosts := hostPerSlot(t, identities)
			if got := slotKeys(identities, hosts); !slices.Equal(got, initialKeys) {
				t.Fatalf("initial keys = %v, want %v", got, initialKeys)
			}
			host := hosts[test.blocked]
			var retired string
			for range rotateAfterBlocks {
				_, key, _ := identities.identity(host)
				retired, _ = identities.observe(key, host, true)
			}
			if retired != initialKeys[test.blocked] {
				t.Errorf("retired = %q, want %q", retired, initialKeys[test.blocked])
			}
			if got := slotKeys(identities, hosts); !slices.Equal(got, test.wantKeys) {
				t.Errorf("keys after rotation = %v, want %v", got, test.wantKeys)
			}
		})
	}
}

func TestBlockedHostTrackingIsBounded(t *testing.T) {
	sticky, err := NewIdentities(stickyTemplate, 1)
	if err != nil {
		t.Fatal(err)
	}
	plain, err := NewIdentities("http://user:secret@proxy.example:1000", 1)
	if err != nil {
		t.Fatal(err)
	}
	for _, identities := range []*Identities{sticky, plain} {
		for index := range 3 * maxTrackedBlockedHosts {
			host := fmt.Sprintf("blocked-%d.example", index)
			_, key, _ := identities.identity(host)
			identities.observe(key, host, true)
		}
		if got := len(identities.slots[0].blocks); got > maxTrackedBlockedHosts {
			t.Errorf("tracked blocked hosts = %d, want at most %d", got, maxTrackedBlockedHosts)
		}
	}
	if got := len(plain.slots[0].blocks); got != 0 {
		t.Errorf("tracked blocked hosts without a sticky proxy = %d, want 0", got)
	}
}

func TestHostsGoDirectUntilBlocked(t *testing.T) {
	identities, err := NewIdentities(stickyTemplate, 2)
	if err != nil {
		t.Fatal(err)
	}
	if got := identities.ProxyFor("shop.example"); got != "" {
		t.Fatalf("ProxyFor before a block = %q, want direct", got)
	}
	if !identities.Escalate("Shop.Example") {
		t.Fatal("first Escalate = false, want true")
	}
	if identities.Escalate("shop.example") {
		t.Error("second Escalate = true, want false so the caller retries once")
	}
	if got := identities.ProxyFor("shop.example"); !strings.HasPrefix(got, "http://user-") {
		t.Errorf("ProxyFor after a block = %q, want a session proxy", got)
	}
	if got := identities.ProxyFor("other.example"); got != "" {
		t.Errorf("ProxyFor another host = %q, want direct", got)
	}
	direct, err := NewIdentities("", 1)
	if err != nil {
		t.Fatal(err)
	}
	if direct.Escalate("shop.example") {
		t.Error("Escalate without a proxy = true, want false")
	}
}

func hostPerSlot(t *testing.T, identities *Identities) []string {
	t.Helper()
	hosts := make([]string, len(identities.slots))
	for index := 0; index < 1000 && slices.Contains(hosts, ""); index++ {
		host := fmt.Sprintf("site-%d.example", index)
		if slot := identities.slotFor(host); hosts[slot] == "" {
			hosts[slot] = host
		}
	}
	if slices.Contains(hosts, "") {
		t.Fatalf("hosts per slot = %q, want every slot covered", hosts)
	}
	return hosts
}

func slotKeys(identities *Identities, hosts []string) []string {
	keys := make([]string, len(hosts))
	for index, host := range hosts {
		_, keys[index], _ = identities.identity(host)
	}
	return keys
}
