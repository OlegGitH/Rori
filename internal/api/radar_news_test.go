package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"paro/internal/state"
	"testing"
	"time"
)

func TestRSSRadarSearchParsesProvenanceAndImage(t *testing.T) {
	feed := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/rss+xml")
		_, _ = w.Write([]byte(`<?xml version="1.0"?><rss xmlns:media="http://search.yahoo.com/mrss/"><channel><item>
			<title>Quantum benchmark improves</title><description>Researchers published a new qubit result.</description>
			<link>https://news.example.test/quantum</link><pubDate>Wed, 23 Sep 2026 18:15:31 GMT</pubDate>
			<media:thumbnail url="https://images.example.test/quantum.jpg" />
		</item></channel></rss>`))
	}))
	defer feed.Close()
	search := &RSSRadarSearch{Client: feed.Client(), Feeds: []radarFeed{{URL: feed.URL, Publisher: "Test Publisher", Domain: "science", License: "Test feed rights"}}}
	items, err := search.Search(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 || items[0].Domain != "quantum" || !items[0].ImageValidated || items[0].ImageAttribution != "Test Publisher" {
		t.Fatalf("unexpected item: %#v", items)
	}
}

func TestRadarNewsRejectsUnsafeURLsAndClassifiesDomains(t *testing.T) {
	for _, value := range []string{"http://example.com/a", "https://localhost/a", "https://127.0.0.1/a", "javascript:alert(1)"} {
		if safePublicHTTPS(value) != "" {
			t.Fatalf("unsafe URL accepted: %s", value)
		}
	}
	if safePublicHTTPS("https://example.com/article") == "" {
		t.Fatal("public HTTPS URL was rejected")
	}
	if domain := classifyRadarDomain("Power grid capacity expands", "world"); domain != "energy" {
		t.Fatalf("domain = %s", domain)
	}
	if domain := classifyRadarDomain("General diplomatic update", "world"); domain != "world" {
		t.Fatalf("fallback domain = %s", domain)
	}
}

func TestRSSRadarSearchKeepsSuccessfulFeedsWhenOneSourceFails(t *testing.T) {
	good := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`<?xml version="1.0"?><rss><channel><item><title>Climate signal</title><description>Measured temperature change.</description><link>https://news.example.test/climate</link><pubDate>Wed, 23 Sep 2026 18:15:31 GMT</pubDate></item></channel></rss>`))
	}))
	defer good.Close()
	bad := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { http.Error(w, "down", http.StatusBadGateway) }))
	defer bad.Close()
	search := &RSSRadarSearch{Client: good.Client(), Feeds: []radarFeed{
		{URL: bad.URL, Publisher: "Unavailable", Domain: "world"},
		{URL: good.URL, Publisher: "Available", Domain: "science"},
	}}
	items, err := search.Search(context.Background())
	if err != nil || len(items) != 1 || items[0].Publisher != "Available" {
		t.Fatalf("partial search = %#v, %v", items, err)
	}
}

func TestRadarScienceClassificationAvoidsModelFalsePositives(t *testing.T) {
	for _, tt := range []struct{ text, fallback, want string }{
		{"A model of phonon heat transport", "science", "physics"},
		{"New model of biological cells", "biology", "biology"},
		{"Climate models improve predictions", "earth-climate", "earth-climate"},
		{"A workspace for analysts", "science", "science"},
		{"A large language model released", "technology", "ai-agents"},
		{"How the brain makes decisions", "science", "neuroscience"},
	} {
		if got := classifyRadarDomain(tt.text, tt.fallback); got != tt.want {
			t.Errorf("%q: got %s, want %s", tt.text, got, tt.want)
		}
	}
}
func TestBalancedRadarNewsKeepsScientificBreadth(t *testing.T) {
	var items []state.RadarNewsItem
	for i := 0; i < 30; i++ {
		items = append(items, state.RadarNewsItem{Domain: "ai-agents", PublishedAt: time.Now().Add(time.Duration(-i) * time.Minute)})
	}
	for _, domain := range []string{"physics", "biology", "materials", "energy", "space"} {
		items = append(items, state.RadarNewsItem{Domain: domain, PublishedAt: time.Now().Add(-24 * time.Hour)})
	}
	got := balancedRadarNews(items, 24)
	seen := map[string]bool{}
	for _, i := range got {
		seen[i.Domain] = true
	}
	if len(got) != 24 || len(seen) != 6 {
		t.Fatal("science crowded out", len(got), seen)
	}
}

func TestLiveApprovedScienceFeeds(t *testing.T) {
	if os.Getenv("TEST_RADAR_LIVE_FEEDS") != "1" {
		t.Skip("opt-in source collection, no model calls")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	items, e := defaultRadarSearch().Search(ctx)
	if e != nil {
		t.Fatal(e)
	}
	seen := map[string]bool{}
	for _, i := range items {
		seen[i.Domain] = true
	}
	if len(items) == 0 || len(seen) < 5 {
		t.Fatal("insufficient source breadth", len(items), seen)
	}
	t.Logf("%d source cards across %d disciplines; no paid provider calls", len(items), len(seen))
}
