package api

import (
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"html"
	"io"
	"net"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode"

	xhtml "golang.org/x/net/html"
	"golang.org/x/net/html/atom"
	"golang.org/x/sync/errgroup"

	"paro/internal/state"
)

type RadarSearchProvider interface {
	Search(context.Context) ([]state.RadarNewsItem, error)
}

type radarFeed struct {
	URL, Publisher, Domain, License string
}

type RSSRadarSearch struct {
	Client *http.Client
	Feeds  []radarFeed
}

func defaultRadarSearch() *RSSRadarSearch {
	return &RSSRadarSearch{
		Client: &http.Client{Timeout: 10 * time.Second},
		Feeds: []radarFeed{
			{URL: "https://feeds.bbci.co.uk/news/world/rss.xml", Publisher: "BBC News", Domain: "world", License: "Publisher-provided RSS thumbnail"},
			{URL: "https://feeds.bbci.co.uk/news/technology/rss.xml", Publisher: "BBC News", Domain: "technology", License: "Publisher-provided RSS thumbnail"},
			{URL: "https://feeds.bbci.co.uk/news/science_and_environment/rss.xml", Publisher: "BBC News", Domain: "science", License: "Publisher-provided RSS thumbnail"},
			{URL: "https://www.nasa.gov/feed/", Publisher: "NASA", Domain: "space", License: "NASA media usage guidelines"},
			{URL: "https://news.mit.edu/rss/topic/physics", Publisher: "MIT News", Domain: "physics", License: "Publisher-provided image; reuse rights not verified"},
			{URL: "https://news.mit.edu/rss/topic/neuroscience-neurology-and-cognitive-sciences", Publisher: "MIT News", Domain: "neuroscience", License: "Publisher-provided image; reuse rights not verified"},
			{URL: "https://news.mit.edu/rss/topic/materials-science-and-engineering", Publisher: "MIT News", Domain: "materials", License: "Publisher-provided image; reuse rights not verified"},
			{URL: "https://news.mit.edu/rss/topic/biology-and-genetics", Publisher: "MIT News", Domain: "biology", License: "Publisher-provided image; reuse rights not verified"},
			{URL: "https://news.mit.edu/rss/topic/climate-change-and-sustainability", Publisher: "MIT News", Domain: "earth-climate", License: "Publisher-provided image; reuse rights not verified"},
			{URL: "https://news.mit.edu/rss/topic/energy", Publisher: "MIT News", Domain: "energy", License: "Publisher-provided image; reuse rights not verified"},
			{URL: "https://news.mit.edu/rss/topic/chemistry", Publisher: "MIT News", Domain: "chemistry", License: "Publisher-provided image; reuse rights not verified"},
		},
	}
}

type rssDocument struct {
	Channel struct {
		Items []struct {
			Title       string `xml:"title"`
			Description string `xml:"description"`
			Link        string `xml:"link"`
			Published   string `xml:"pubDate"`
			Content     string `xml:"encoded"`
			Thumbnail   struct {
				URL string `xml:"url,attr"`
			} `xml:"thumbnail"`
		} `xml:"item"`
	} `xml:"channel"`
}

func (s *RSSRadarSearch) Search(ctx context.Context) ([]state.RadarNewsItem, error) {
	if s == nil || s.Client == nil || len(s.Feeds) == 0 {
		return nil, errors.New("Radar search provider is not configured")
	}
	results := make([][]state.RadarNewsItem, len(s.Feeds))
	group, groupCtx := errgroup.WithContext(ctx)
	var failures []error
	var failureMu sync.Mutex
	for index, feed := range s.Feeds {
		index, feed := index, feed
		group.Go(func() error {
			items, err := s.readFeed(groupCtx, feed)
			if err != nil {
				failureMu.Lock()
				failures = append(failures, fmt.Errorf("%s: %w", feed.Publisher, err))
				failureMu.Unlock()
				return nil
			}
			results[index] = items
			return nil
		})
	}
	_ = group.Wait()
	seen := map[string]bool{}
	items := make([]state.RadarNewsItem, 0, 24)
	for _, batch := range results {
		for _, item := range batch {
			if seen[item.URL] {
				continue
			}
			seen[item.URL] = true
			items = append(items, item)
		}
	}
	sort.Slice(items, func(i, j int) bool { return items[i].PublishedAt.After(items[j].PublishedAt) })
	if len(items) > 24 {
		items = balancedRadarNews(items, 24)
	}
	if len(items) == 0 {
		if len(failures) > 0 {
			return nil, fmt.Errorf("all approved feeds failed: %w", errors.Join(failures...))
		}
		return nil, errors.New("approved feeds returned no articles")
	}
	return items, nil
}

func (s *RSSRadarSearch) readFeed(ctx context.Context, feed radarFeed) ([]state.RadarNewsItem, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, feed.URL, nil)
	if err != nil {
		return nil, err
	}
	request.Header.Set("User-Agent", "WorldFutureRadar/0.2 (+local intelligence workspace)")
	response, err := s.Client.Do(request)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("feed returned HTTP %d", response.StatusCode)
	}
	var document rssDocument
	decoder := xml.NewDecoder(io.LimitReader(response.Body, 4<<20))
	if err = decoder.Decode(&document); err != nil {
		return nil, fmt.Errorf("decode RSS: %w", err)
	}
	items := make([]state.RadarNewsItem, 0, 6)
	for _, entry := range document.Channel.Items {
		articleURL := safePublicHTTPS(entry.Link)
		published := parseFeedTime(entry.Published)
		if articleURL == "" || strings.TrimSpace(entry.Title) == "" || published.IsZero() {
			continue
		}
		imageURL, imageAlt := safePublicHTTPS(entry.Thumbnail.URL), ""
		if imageURL == "" && entry.Content != "" {
			imageURL, imageAlt = firstHTMLImage(entry.Content)
		}
		validated := imageURL != ""
		if imageAlt == "" {
			imageAlt = strings.TrimSpace(html.UnescapeString(entry.Title))
		}
		item := state.RadarNewsItem{
			ID: state.ID(), URL: articleURL, Title: cleanFeedText(entry.Title), Summary: cleanFeedText(entry.Description),
			Publisher: feed.Publisher, Domain: classifyRadarDomain(entry.Title+" "+entry.Description, feed.Domain), Language: "en", PublishedAt: published,
			ImageURL: imageURL, ImageAlt: imageAlt, ImageAttribution: feed.Publisher, ImageSourceURL: articleURL,
			ImageLicense: feed.License, ImageValidated: validated,
		}
		items = append(items, item)
		if len(items) == 6 {
			break
		}
	}
	return items, nil
}

func parseFeedTime(value string) time.Time {
	for _, layout := range []string{time.RFC1123Z, time.RFC1123, time.RFC822Z, time.RFC822, time.RFC3339} {
		if parsed, err := time.Parse(layout, strings.TrimSpace(value)); err == nil {
			return parsed.UTC()
		}
	}
	return time.Time{}
}

func safePublicHTTPS(value string) string {
	parsed, err := url.Parse(strings.TrimSpace(html.UnescapeString(value)))
	if err != nil || parsed.Scheme != "https" || parsed.Hostname() == "" || parsed.User != nil {
		return ""
	}
	host := strings.ToLower(parsed.Hostname())
	if host == "localhost" || strings.HasSuffix(host, ".local") || net.ParseIP(host) != nil {
		return ""
	}
	return parsed.String()
}

func firstHTMLImage(fragment string) (string, string) {
	tokenizer := xhtml.NewTokenizer(strings.NewReader(fragment))
	for {
		switch tokenizer.Next() {
		case xhtml.ErrorToken:
			return "", ""
		case xhtml.StartTagToken, xhtml.SelfClosingTagToken:
			token := tokenizer.Token()
			if token.DataAtom != atom.Img {
				continue
			}
			var source, altText string
			for _, attribute := range token.Attr {
				if attribute.Key == "src" {
					source = safePublicHTTPS(attribute.Val)
				} else if attribute.Key == "alt" {
					altText = cleanFeedText(attribute.Val)
				}
			}
			if source != "" {
				return source, altText
			}
		}
	}
}

func cleanFeedText(value string) string {
	tokenizer := xhtml.NewTokenizer(strings.NewReader(html.UnescapeString(value)))
	parts := []string{}
	for {
		switch tokenizer.Next() {
		case xhtml.ErrorToken:
			result := strings.Join(parts, " ")
			return strings.Join(strings.Fields(result), " ")
		case xhtml.TextToken:
			parts = append(parts, string(tokenizer.Text()))
		}
	}
}

func classifyRadarDomain(text, fallback string) string {
	value := " " + strings.ToLower(strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return r
		}
		return ' '
	}, text)) + " "
	rules := []struct {
		domain string
		terms  []string
	}{
		{"quantum", []string{"quantum", "qubit"}},
		{"space", []string{"space", "nasa", "satellite", "orbit", "rocket"}},
		{"agent-security", []string{"cyber", "security", "hack", "malware", "prompt injection"}},
		{"neuroscience", []string{"neuroscience", "brain", "neuron", "cognitive"}},
		{"physics", []string{"phonon", "neutrino", "particle", "superconduct"}},
		{"ai-agents", []string{"artificial intelligence", " ai ", "ai agent", "language model", "openai", "machine learning"}},
		{"materials", []string{"material", "nanostructure", "graphite", "semiconductor"}},
		{"chemistry", []string{"chemistry", "chemical", "catalyst", "molecule"}},
		{"biology", []string{"biology", "rna", "protein", "genetics", "cell"}},
		{"energy", []string{"energy", "electricity", "grid", "power plant"}},
		{"critical-minerals", []string{"mineral", "rare earth", "lithium", "cobalt"}},
		{"robotics", []string{"robot", "automation", "autonomous vehicle"}},
		{"biotech", []string{"biotech", "cancer", "vaccine", " gene ", "clinical trial"}},
		{"health", []string{"health", "disease", "medicine", "virus", "hospital"}},
		{"earth-climate", []string{"climate", "weather", "temperature", "food", "crop", "flood"}},
		{"defence", []string{"defence", "defense", "military", "missile", "war", "weapon"}},
		{"macro", []string{"economy", "economic", "debt", "inflation", "trade", "market", "bank"}},
	}
	for _, rule := range rules {
		for _, term := range rule.terms {
			if strings.Contains(value, " "+strings.TrimSpace(term)+" ") {
				return rule.domain
			}
		}
	}
	return fallback
}

// Select one item per discipline per round before filling the remaining slots.
// Recency sorting alone would allow a busy AI feed to crowd out other sciences.
func balancedRadarNews(items []state.RadarNewsItem, limit int) []state.RadarNewsItem {
	groups := map[string][]state.RadarNewsItem{}
	order := []string{}
	for _, item := range items {
		if _, ok := groups[item.Domain]; !ok {
			order = append(order, item.Domain)
		}
		groups[item.Domain] = append(groups[item.Domain], item)
	}
	out := make([]state.RadarNewsItem, 0, limit)
	for len(out) < limit {
		progress := false
		for _, domain := range order {
			batch := groups[domain]
			if len(batch) == 0 {
				continue
			}
			out = append(out, batch[0])
			groups[domain] = batch[1:]
			progress = true
			if len(out) == limit {
				break
			}
		}
		if !progress {
			break
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].PublishedAt.After(out[j].PublishedAt) })
	return out
}
