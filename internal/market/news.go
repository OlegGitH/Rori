package market

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/xml"
	"html"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strings"
	"time"
)

type Feed struct {
	Name   string `json:"name"`
	URL    string `json:"url"`
	Region string `json:"region"`
	Kind   string `json:"kind"`
}

func Feeds() []Feed {
	return []Feed{
		{"Federal Reserve", "https://www.federalreserve.gov/feeds/press_all.xml", "US", "release"},
		{"Federal Reserve speakers", "https://www.federalreserve.gov/feeds/speeches.xml", "US", "commentary"},
		{"European Central Bank", "https://www.ecb.europa.eu/rss/press.html", "Europe", "release"},
	}
}

type NewsItem struct {
	ID          string     `json:"id"`
	Title       string     `json:"title"`
	URL         string     `json:"url"`
	Source      string     `json:"source"`
	Region      string     `json:"region"`
	Kind        string     `json:"kind"`
	Speaker     string     `json:"speaker"`
	Topic       string     `json:"topic"`
	Relevance   string     `json:"relevance"`
	PublishedAt *time.Time `json:"published_at"`
}
type FeedState struct {
	Name   string `json:"name"`
	URL    string `json:"url"`
	Status string `json:"status"`
	Count  int    `json:"count"`
}
type News struct {
	ID          string      `json:"id"`
	Ref         string      `json:"ref"`
	RetrievedAt time.Time   `json:"retrieved_at"`
	Items       []NewsItem  `json:"items"`
	Feeds       []FeedState `json:"feeds"`
}

var tags = regexp.MustCompile(`<[^>]*>`)

func clean(s string, limit int) string {
	s = strings.Join(strings.Fields(html.UnescapeString(tags.ReplaceAllString(s, ""))), " ")
	r := []rune(s)
	if len(r) > limit {
		s = string(r[:limit])
	}
	return s
}
func ParseFeed(f Feed, b []byte) ([]NewsItem, error) {
	var rss struct {
		Channel struct {
			Items []struct {
				Title string `xml:"title"`
				Link  string `xml:"link"`
				Date  string `xml:"pubDate"`
			} `xml:"item"`
		} `xml:"channel"`
	}
	if err := xml.Unmarshal(bytes.TrimPrefix(b, []byte{0xef, 0xbb, 0xbf}), &rss); err != nil {
		return nil, err
	}
	out := []NewsItem{}
	seen := map[string]bool{}
	sourceURL, _ := url.Parse(f.URL)
	for _, r := range rss.Channel.Items {
		u, err := url.Parse(strings.TrimSpace(r.Link))
		if err != nil || u.Scheme != "https" || u.Hostname() != sourceURL.Hostname() || u.User != nil || len(r.Link) > 2048 || seen[u.String()] {
			continue
		}
		seen[u.String()] = true
		title := clean(r.Title, 500)
		if title == "" {
			continue
		}
		hash := sha256.Sum256([]byte(u.String()))
		item := NewsItem{ID: hex.EncodeToString(hash[:12]), Title: title, URL: u.String(), Source: f.Name, Region: f.Region, Kind: f.Kind, Topic: "Economic policy", Relevance: "Official communication; review the source before inferring market impact."}
		for _, layout := range []string{time.RFC1123Z, time.RFC1123, time.RFC822Z, time.RFC822} {
			if t, e := time.Parse(layout, strings.TrimSpace(r.Date)); e == nil {
				t = t.UTC()
				item.PublishedAt = &t
				break
			}
		}
		lower := strings.ToLower(title)
		if strings.Contains(u.Path, "/speech") || strings.Contains(u.Path, "/key/") || strings.Contains(u.Path, "/inter/") {
			item.Kind = "commentary"
		}
		if item.Kind == "commentary" {
			if speaker, _, ok := strings.Cut(title, ":"); ok {
				item.Speaker = clean(speaker, 100)
			}
		}
		for _, v := range []struct{ word, topic, why string }{{"inflation", "Inflation", "May inform inflation expectations and real returns; direction is not scored."}, {"interest rate", "Rates", "May affect discount rates and financing conditions; inspect the actual decision."}, {"monetary", "Monetary policy", "Policy context may affect rates and valuations; no price prediction is implied."}, {"supervision", "Regulation", "May affect supervised firms and compliance costs; exposure must be verified."}, {"credit", "Credit", "May inform lending conditions and financial-sector risk."}, {"growth", "Growth", "May inform demand and earnings assumptions; source data and revisions matter."}} {
			if strings.Contains(lower, v.word) {
				item.Topic = v.topic
				item.Relevance = v.why
				break
			}
		}
		out = append(out, item)
		if len(out) >= 12 {
			break
		}
	}
	return out, nil
}

func FetchFeed(ctx context.Context, client *http.Client, f Feed) ([]NewsItem, error) {
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, f.URL, nil)
	req.Header.Set("User-Agent", "Rori-Investment-Research/1.0 (+https://www.federalreserve.gov/feeds/feeds.htm)")
	c := *client
	c.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	r, err := c.Do(req)
	if err != nil {
		return nil, &Error{"unavailable", "Source could not be reached."}
	}
	defer r.Body.Close()
	if r.StatusCode != 200 {
		return nil, &Error{"unavailable", "Source rejected the request."}
	}
	b, err := io.ReadAll(io.LimitReader(r.Body, 1024*1024+1))
	if err != nil || len(b) > 1024*1024 {
		return nil, &Error{"invalid_response", "Feed exceeded limits."}
	}
	return ParseFeed(f, b)
}
func SortNews(n *News) {
	seen := map[string]bool{}
	items := []NewsItem{}
	for _, v := range n.Items {
		if !seen[v.ID] {
			seen[v.ID] = true
			items = append(items, v)
		}
	}
	sort.SliceStable(items, func(i, j int) bool {
		if items[i].PublishedAt == nil {
			return false
		}
		if items[j].PublishedAt == nil {
			return true
		}
		return items[i].PublishedAt.After(*items[j].PublishedAt)
	})
	// Keep the persisted input inside the 16 KiB work brief bound.
	if len(items) > 18 {
		items = items[:18]
	}
	n.Items = items
}
