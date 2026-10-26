package market

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"golang.org/x/net/html"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

func OfficialArticleURL(target string) bool {
	u, err := url.Parse(target)
	return err == nil && u.Scheme == "https" && u.User == nil && u.Port() == "" && (u.Hostname() == "www.federalreserve.gov" || u.Hostname() == "www.ecb.europa.eu") && len(target) <= 2048
}
func ArticleText(raw []byte) string {
	n, err := html.Parse(strings.NewReader(string(raw)))
	if err != nil {
		return ""
	}
	var article *html.Node
	var find func(*html.Node)
	find = func(n *html.Node) {
		if article != nil {
			return
		}
		if n.Type == html.ElementNode {
			if n.Data == "article" || n.Data == "main" {
				article = n
				return
			}
			for _, a := range n.Attr {
				if (a.Key == "id" && (a.Val == "content" || a.Val == "article" || a.Val == "main-content")) || (a.Key == "role" && a.Val == "main") {
					article = n
					return
				}
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			find(c)
		}
	}
	find(n)
	// Navigation and cookie text are not admitted as purported article evidence.
	if article == nil {
		return ""
	}
	var b strings.Builder
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.ElementNode {
			switch n.Data {
			case "script", "style", "nav", "footer", "header", "aside", "form":
				return
			}
		}
		if n.Type == html.TextNode {
			b.WriteString(n.Data)
			b.WriteByte(' ')
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(article)
	text := clean(b.String(), 1800)
	runes := []rune(text)
	for len(string(runes)) > 1800 {
		runes = runes[:len(runes)-1]
	}
	return string(runes)
}
func HeadlineSource(item NewsItem) ArticleSource {
	return ArticleSource{News: item, Fingerprint: NewsFingerprint(item), Coverage: "headline_only", Excerpt: item.Title, RetrievedAt: time.Now().UTC()}
}
func FetchArticle(ctx context.Context, client *http.Client, item NewsItem) ArticleSource {
	out := HeadlineSource(item)
	if !OfficialArticleURL(item.URL) {
		return out
	}
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, "GET", item.URL, nil)
	req.Header.Set("User-Agent", "Rori-Investment-Research/1.0 (+https://www.federalreserve.gov/feeds/feeds.htm)")
	c := *client
	c.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	response, err := c.Do(req)
	if err != nil {
		return out
	}
	defer response.Body.Close()
	if response.StatusCode != 200 {
		return out
	}
	raw, err := io.ReadAll(io.LimitReader(response.Body, 1024*1024+1))
	if err != nil || len(raw) > 1024*1024 {
		return out
	}
	text := ArticleText(raw)
	if len(text) < 150 {
		return out
	}
	hash := sha256.Sum256(raw)
	out.SHA256 = hex.EncodeToString(hash[:])
	out.Coverage = "article_excerpt"
	out.Excerpt = text
	return out
}
