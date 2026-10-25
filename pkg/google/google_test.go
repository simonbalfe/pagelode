package google

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/simonbalfe/pagelode/pkg/fetch"
)

const resultsPage = `<html><head><title>how do bees make honey - Google Search</title></head><body>
<div id="rso">
<div data-scope-id="turn">
  <div role="heading" aria-level="2"><strong>AI Overview</strong></div>
  <div><h3>AI Mode replied:</h3></div>
  <div><span><div style="display: contents"><div><span>Bees</span><div></div></div></div></span><span> make honey from nectar.</span><span><span><span><span><a aria-label="NHM" href="/goto?url=nhm"></a>NHM</span><span>+1</span></span></span></span></div>
  <div><span>Read <a href="/goto?url=guide">the guide</a>.</span></div>
  <ul>
    <li><span>Workers fan the nectar<div style="display: contents" id="sdh_1"></div></span><span><span><a aria-label="BBC" href="/goto?url=bbc"></a>BBC</span></span></li>
    <li><div style="display: contents" id="sdh_2"></div></li>
  </ul>
  <ul>
    <li><div><a aria-label="What is honey? | Natural History Museum" href="/goto?url=nhm"></a></div><div>Card snippet text</div></li>
    <li><div><a aria-label="Honey - Wikipedia" href="https://en.wikipedia.org/wiki/Honey"></a></div><div>Another card snippet</div></li>
  </ul>
  <div role="button">Show all</div>
  <div><div><span>AI responses may include mistakes.</span><a aria-label="Learn more about AI Mode" href="https://support.google.com/websearch?p=ai_overviews"></a></div><div>About this response</div></div>
</div>
<div><div><a href="/goto?url=wiki"><h3>Honey - <em>Wikipedia</em></h3><cite>https://en.wikipedia.org</cite></a></div><div data-sncf="1">Honey is a <em>sweet</em> substance made by bees.<span>Read more</span></div></div>
<div><div><a href="https://www.bbc.co.uk/honey"><h3>How bees make honey</h3></a></div><div data-sncf="1">Short</div><div data-sncf="2">Bees fan their wings to dry the nectar.</div></div>
<div><a href="/search?q=related"><h3>Related searches</h3></a></div>
<div><div><a href="/goto?url=wiki"><h3>Honey (duplicate link)</h3></a></div></div>
</div>
<script>(function(){var x=[[{id:'sdh_1'},function(){jsl.dh(this.id,' until it \x3cb\x3ethickens\x3c/b\x3e.');}],[{id:'sdh_2'},function(){jsl.dh(this.id,'\x3cdiv id\x3d\x22sdh_3\x22\x3e\x3c/div\x3e');}]];})();</script>
<script>jsl.dh("sdh_3","\x3cspan\x3eBees cap the cell with wax.\x3c/span\x3e");</script>
</body></html>`

const wallPage = `<html><head><title>Google Search</title></head><body>If you're having trouble accessing Google Search</body></html>`

const plainPage = `<html><head><title>facebook - Google Search</title></head><body><div id="rso"><div><a href="https://www.facebook.com/"><h3>Facebook</h3></a></div></div></body></html>`

var destinations = map[string]string{
	"https://www.google.com/goto?url=wiki":  "https://en.wikipedia.org/wiki/Honey",
	"https://www.google.com/goto?url=nhm":   "https://www.nhm.ac.uk/honey",
	"https://www.google.com/goto?url=guide": "https://example.org/guide",
}

const sorryPage = `<html><head><title>https://www.google.com/search?q=x</title></head><body>Our systems have detected unusual traffic</body></html>`

type recorder struct {
	mu        sync.Mutex
	calls     int
	pages     []string
	session   fetch.Session
	locations []fetch.Session
}

func (r *recorder) Fetch(context.Context, string, fetch.Session) (fetch.Document, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	page := r.pages[min(r.calls, len(r.pages)-1)]
	r.calls++
	if page == sorryPage {
		return fetch.Document{StatusCode: 429, FinalURL: "https://www.google.com/sorry/index?continue=x", HTML: page, Session: r.session}, nil
	}
	return fetch.Document{StatusCode: 200, HTML: page, Session: r.session}, nil
}

func (r *recorder) Locations(_ context.Context, targets []string, session fetch.Session) (map[string]string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.locations = append(r.locations, session)
	resolved := make(map[string]string)
	for _, target := range targets {
		if location, ok := destinations[target]; ok {
			resolved[target] = location
		}
	}
	return resolved, nil
}

func minted(value string) fetch.Session {
	return fetch.Session{UserAgent: "Chrome/156", ProxyURL: "http://proxy.example:1000", Cookies: []fetch.Cookie{{Name: clearanceCookie, Value: value}}}
}

func newService(limit int, browser fetch.Fetcher, replay *recorder) (*Service, *Pool) {
	pool := NewPool(limit, true)
	return New(pool, browser, replay, fetch.NewLimiter(1, 1)), pool
}

func TestSearchReturnsOrganicResultsWithResolvedLinks(t *testing.T) {
	t.Parallel()
	replay := &recorder{pages: []string{wallPage}}
	service, _ := newService(40, &recorder{pages: []string{resultsPage}, session: minted("a")}, replay)

	result, err := service.Search(context.Background(), Request{Query: " how do bees make honey "})
	if err != nil {
		t.Fatalf("Search() error = %v", err)
	}
	if result.Query != "how do bees make honey" || result.Provider != fetch.ProviderPatchright || result.AIOverview != nil {
		t.Fatalf("Search() query, provider, overview = %q, %q, %+v; want trimmed query, patchright, no overview unless requested", result.Query, result.Provider, result.AIOverview)
	}
	want := []Result{
		{Position: 1, Title: "Honey - Wikipedia", URL: "https://en.wikipedia.org/wiki/Honey", Snippet: "Honey is a sweet substance made by bees."},
		{Position: 2, Title: "How bees make honey", URL: "https://www.bbc.co.uk/honey", Snippet: "Bees fan their wings to dry the nectar."},
	}
	if len(result.Results) != len(want) {
		t.Fatalf("Results = %+v; want %+v (AI Overview links, Google's own links, and duplicate URLs skipped)", result.Results, want)
	}
	for index := range want {
		if result.Results[index] != want[index] {
			t.Errorf("Results[%d] = %+v; want %+v", index, result.Results[index], want[index])
		}
	}
	if len(replay.locations) != 1 {
		t.Fatalf("redirect lookups = %d batches; want 1, so every goto link of a search shares one connection", len(replay.locations))
	}
	if session := replay.locations[0]; len(session.Cookies) != 0 || session.ProxyURL != "http://proxy.example:1000" {
		t.Errorf("redirect lookup session = %+v; want the search's proxy without its Google cookies", session)
	}
}

func TestAIOverviewOnRequestDropsCitationsCardsAndLabels(t *testing.T) {
	t.Parallel()
	service, _ := newService(40, &recorder{pages: []string{resultsPage}, session: minted("a")}, &recorder{pages: []string{wallPage}})

	result, err := service.Search(context.Background(), Request{Query: "how do bees make honey", AIOverview: true})
	if err != nil {
		t.Fatalf("Search() error = %v", err)
	}
	overview := result.AIOverview
	if overview == nil || !overview.Found {
		t.Fatalf("AIOverview = %+v; want a found overview", overview)
	}
	for _, want := range []string{"Bees make honey from nectar.", "Read [the guide](https://example.org/guide).", "Workers fan the nectar until it **thickens**.", "Bees cap the cell with wax."} {
		if !strings.Contains(overview.Markdown, want) {
			t.Errorf("Markdown = %q; want it to contain %q (inline entities kept, deferred fragments filled, links resolved)", overview.Markdown, want)
		}
	}
	for _, unwanted := range []string{"AI Overview", "AI Mode replied", "+1", "Card snippet", "Show all", "NHM", "BBC", "AI responses may include mistakes", "About this response"} {
		if strings.Contains(overview.Markdown, unwanted) {
			t.Errorf("Markdown contains %q: %q", unwanted, overview.Markdown)
		}
	}
	want := []Source{
		{Title: "What is honey? | Natural History Museum", URL: "https://www.nhm.ac.uk/honey"},
		{Title: "BBC", URL: "https://www.google.com/goto?url=bbc"},
		{Title: "Honey - Wikipedia", URL: "https://en.wikipedia.org/wiki/Honey"},
	}
	if len(overview.Sources) != len(want) {
		t.Fatalf("Sources = %+v; want %+v", overview.Sources, want)
	}
	for index := range want {
		if overview.Sources[index] != want[index] {
			t.Errorf("Sources[%d] = %+v; want %+v (an unresolvable goto link stays as it was)", index, overview.Sources[index], want[index])
		}
	}
	if len(result.Results) != 2 {
		t.Errorf("Results = %+v; want the organic results alongside the overview", result.Results)
	}
}

func TestRequestedOverviewMissingIsNotFound(t *testing.T) {
	t.Parallel()
	service, _ := newService(40, &recorder{pages: []string{plainPage}, session: minted("a")}, &recorder{pages: []string{wallPage}})
	result, err := service.Search(context.Background(), Request{Query: "facebook", AIOverview: true})
	if err != nil || result.AIOverview == nil || result.AIOverview.Found || len(result.Results) != 1 {
		t.Fatalf("Search() = %+v, %v; want one result and an overview marked not found", result, err)
	}
}

func TestMintedCookieIsReplayedUntilItsSearchLimit(t *testing.T) {
	t.Parallel()
	browser := &recorder{pages: []string{resultsPage}, session: minted("first")}
	replay := &recorder{pages: []string{resultsPage}}
	service, pool := newService(3, browser, replay)

	providers := make([]fetch.Provider, 0, 4)
	for range 4 {
		result, err := service.Search(context.Background(), Request{Query: "how do bees make honey"})
		if err != nil {
			t.Fatalf("Search() error = %v", err)
		}
		providers = append(providers, result.Provider)
	}
	want := []fetch.Provider{fetch.ProviderPatchright, fetch.ProviderReplay, fetch.ProviderReplay, fetch.ProviderPatchright}
	for index := range want {
		if providers[index] != want[index] {
			t.Fatalf("providers = %v; want %v (mint counts as the first of 3 searches)", providers, want)
		}
	}
	if browser.calls != 2 || replay.calls != 2 || pool.Size() != 1 {
		t.Errorf("browser calls = %d, replay calls = %d, pool size = %d; want 2, 2, 1", browser.calls, replay.calls, pool.Size())
	}
}

func TestBlockedCookieIsRetiredAndANewOneMinted(t *testing.T) {
	t.Parallel()
	browser := &recorder{pages: []string{resultsPage}, session: minted("fresh")}
	replay := &recorder{pages: []string{wallPage, resultsPage}}
	service, pool := newService(40, browser, replay)
	pool.add(minted("stale"))

	result, err := service.Search(context.Background(), Request{Query: "how do bees make honey"})
	if err != nil || result.Provider != fetch.ProviderPatchright {
		t.Fatalf("Search() = %q, %v; want a browser mint after the only cookie was blocked", result.Provider, err)
	}
	if replay.calls != 1 || pool.Size() != 1 {
		t.Fatalf("replay calls = %d, pool size = %d; want 1, 1", replay.calls, pool.Size())
	}
	taken, ok := pool.take()
	if !ok || taken.session.Cookies[0].Value != "fresh" {
		t.Errorf("pool cookie = %+v; want only the freshly minted cookie", taken.session.Cookies)
	}
}

func TestBlockedBrowserSearchFailsWithoutPoolingTheCookie(t *testing.T) {
	t.Parallel()
	service, pool := newService(40, &recorder{pages: []string{wallPage}, session: minted("a")}, &recorder{pages: []string{wallPage}})
	_, err := service.Search(context.Background(), Request{Query: "how do bees make honey"})
	if !errors.Is(err, ErrBlocked) || pool.Size() != 0 {
		t.Fatalf("Search() error = %v, pool size = %d; want ErrBlocked and an empty pool", err, pool.Size())
	}
}

func TestSorryOnTheMachineIPKeepsTheCookieAndDoesNotMint(t *testing.T) {
	t.Parallel()
	browser := &recorder{pages: []string{resultsPage}, session: minted("fresh")}
	replay := &recorder{pages: []string{sorryPage}}
	service, pool := newService(40, browser, replay)
	direct := minted("pooled")
	direct.ProxyURL = ""
	pool.add(direct)

	_, err := service.Search(context.Background(), Request{Query: "how do bees make honey"})
	if !errors.Is(err, ErrBlocked) {
		t.Fatalf("Search() error = %v; want ErrBlocked when Google answers /sorry for the shared exit IP", err)
	}
	if replay.calls != 1 || browser.calls != 0 || pool.Size() != 1 {
		t.Errorf("replay calls = %d, browser calls = %d, pool size = %d; want 1, 0, 1 (a shared-IP block is not the cookie's fault)", replay.calls, browser.calls, pool.Size())
	}
}

func TestSorryOnACookiesOwnProxyRetiresOnlyThatCookie(t *testing.T) {
	t.Parallel()
	browser := &recorder{pages: []string{resultsPage}, session: minted("fresh")}
	replay := &recorder{pages: []string{sorryPage, resultsPage}}
	service, pool := newService(40, browser, replay)
	pool.add(minted("blocked-ip"))
	pool.add(minted("healthy-ip"))

	result, err := service.Search(context.Background(), Request{Query: "how do bees make honey"})
	if err != nil || result.Provider != fetch.ProviderReplay {
		t.Fatalf("Search() = %q, %v; want a replay on the next cookie's proxy", result.Provider, err)
	}
	if replay.calls != 2 || browser.calls != 0 || pool.Size() != 1 {
		t.Errorf("replay calls = %d, browser calls = %d, pool size = %d; want 2, 0, 1", replay.calls, browser.calls, pool.Size())
	}
}

func TestPoolRestoresOnlyCookiesForItsProxyMode(t *testing.T) {
	t.Parallel()
	store := &memoryStore{cookies: make(map[int64]*Cookie), blocked: make(map[int64]bool)}
	direct := minted("direct")
	direct.ProxyURL = ""
	for _, session := range []fetch.Session{direct, minted("proxied")} {
		if _, err := store.SaveGoogleCookie(Cookie{Session: session, Searches: 1}); err != nil {
			t.Fatal(err)
		}
	}
	for _, proxied := range []bool{false, true} {
		pool := NewPool(40, proxied)
		if err := pool.Restore(store); err != nil {
			t.Fatal(err)
		}
		taken, ok := pool.take()
		if pool.Size() != 1 || !ok || (taken.session.ProxyURL != "") != proxied {
			t.Errorf("NewPool(proxied=%v) restored %d cookies, took %+v; want only the matching cookie", proxied, pool.Size(), taken.session)
		}
	}
}

func TestMintPoolsOnlyBrowserCookies(t *testing.T) {
	t.Parallel()
	service, pool := newService(40, &recorder{pages: []string{resultsPage}, session: minted("a")}, &recorder{pages: []string{wallPage}})
	if err := service.Mint(context.Background(), "how do bees make honey"); err != nil || pool.Size() != 1 {
		t.Fatalf("Mint() error = %v, pool size = %d; want nil, 1", err, pool.Size())
	}

	cookieless, emptyPool := newService(40, &recorder{pages: []string{resultsPage}, session: fetch.Session{UserAgent: "Chrome/156"}}, &recorder{pages: []string{wallPage}})
	if err := cookieless.Mint(context.Background(), "how do bees make honey"); !errors.Is(err, ErrBlocked) || emptyPool.Size() != 0 {
		t.Fatalf("Mint() without a %s cookie error = %v, pool size = %d; want ErrBlocked, 0", clearanceCookie, err, emptyPool.Size())
	}
	result, err := cookieless.Search(context.Background(), Request{Query: "how do bees make honey"})
	if err != nil || len(result.Results) != 2 {
		t.Fatalf("Search() without a %s cookie = %+v, %v; want the results page anyway", clearanceCookie, result, err)
	}
}

type memoryStore struct {
	mu      sync.Mutex
	cookies map[int64]*Cookie
	blocked map[int64]bool
	next    int64
}

func (m *memoryStore) LoadGoogleCookies(limit int) ([]Cookie, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var loaded []Cookie
	for id := int64(1); id <= m.next; id++ {
		if cookie := m.cookies[id]; cookie != nil && !m.blocked[id] && cookie.Searches < limit {
			loaded = append(loaded, *cookie)
		}
	}
	return loaded, nil
}

func (m *memoryStore) SaveGoogleCookie(cookie Cookie) (int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.next++
	cookie.ID = m.next
	m.cookies[cookie.ID] = &cookie
	return cookie.ID, nil
}

func (m *memoryStore) UpdateGoogleCookie(id int64, searches int, _ time.Time, blocked bool) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.cookies[id].Searches = max(m.cookies[id].Searches, searches)
	m.blocked[id] = m.blocked[id] || blocked
	return nil
}

func TestRestoredPoolKeepsSearchCountsAndSkipsBlockedCookies(t *testing.T) {
	t.Parallel()
	store := &memoryStore{cookies: make(map[int64]*Cookie), blocked: make(map[int64]bool)}
	first := NewPool(3, true)
	if err := first.Restore(store); err != nil {
		t.Fatal(err)
	}
	first.add(minted("used"))
	first.add(minted("blocked"))
	taken, _ := first.take()
	first.finish(taken, false)
	taken, _ = first.take()
	first.finish(taken, true)

	second := NewPool(3, true)
	if err := second.Restore(store); err != nil {
		t.Fatal(err)
	}
	if second.Size() != 1 {
		t.Fatalf("restored pool size = %d; want 1 (the blocked cookie stays retired)", second.Size())
	}
	restored, _ := second.take()
	if restored.searches != 3 {
		t.Errorf("restored cookie searches after one more take = %d; want 3 (2 persisted + 1)", restored.searches)
	}
	if second.Size() != 0 {
		t.Errorf("pool size after reaching the limit = %d; want 0", second.Size())
	}
}
