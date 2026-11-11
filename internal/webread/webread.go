// Package webread retrieves one public web page as plain text for a
// specialist. It only reads: one GET, no cookies, no credentials, bounded
// size. The caller supplies the HTTP client, so the organization's egress
// rules and connection-time address checks apply to every hop.
package webread

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"

	"golang.org/x/net/html"
	"golang.org/x/net/html/charset"
)

const (
	defaultMaxBytes = 2 << 20
	defaultMaxText  = 12000
	maxURLLength    = 2048
	maxRedirects    = 5
)

// ErrRefused matches every request refused before or during retrieval for a
// reason the caller can explain to the model: an invalid or disallowed URL, a
// refused redirect, an unsupported content type or an error status.
var ErrRefused = errors.New("web read refused")

func refuse(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrRefused, fmt.Sprintf(format, args...))
}

// Page is the saved observation of one retrieval.
type Page struct {
	URL         string    `json:"url"`
	FinalURL    string    `json:"final_url"`
	Status      int       `json:"status"`
	ContentType string    `json:"content_type"`
	Title       string    `json:"title"`
	Text        string    `json:"text"`
	Truncated   bool      `json:"truncated"`
	Bytes       int       `json:"bytes"`
	SHA256      string    `json:"sha256"`
	FetchedAt   time.Time `json:"fetched_at"`
}

// Fetcher holds trusted construction inputs, never request-provided authority.
type Fetcher struct {
	// Client sends the requests. Its cookie jar and redirect policy are ignored.
	Client *http.Client
	// Allow decides whether a host may be read. It is asked for the requested
	// host and for every redirect hop. Nil allows every host the client reaches.
	Allow func(ctx context.Context, host string) error
	// AllowHTTP permits plain HTTP. It exists for local test endpoints.
	AllowHTTP bool
	MaxBytes  int64
	MaxText   int
}

var readable = map[string]bool{
	"text/html": true, "application/xhtml+xml": true, "text/plain": true, "text/markdown": true, "text/csv": true,
	"application/json": true, "application/xml": true, "text/xml": true, "application/rss+xml": true, "application/atom+xml": true,
}

func (f *Fetcher) check(ctx context.Context, u *url.URL) error {
	if u.Scheme != "https" && !(f.AllowHTTP && u.Scheme == "http") {
		return refuse("only https URLs can be read")
	}
	if u.Hostname() == "" || u.User != nil {
		return refuse("the URL must name a host and must not contain credentials")
	}
	if f.Allow != nil {
		if err := f.Allow(ctx, strings.ToLower(u.Hostname())); err != nil {
			return refuse("%s", err.Error())
		}
	}
	return nil
}

// Fetch retrieves raw and returns its readable text. Errors matching
// ErrRefused are safe to show to the model; other errors are transport
// failures.
func (f *Fetcher) Fetch(ctx context.Context, raw string) (Page, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" || len(raw) > maxURLLength {
		return Page{}, refuse("the URL must be 1-%d characters", maxURLLength)
	}
	target, err := url.Parse(raw)
	if err != nil {
		return Page{}, refuse("the URL is not valid")
	}
	target.Fragment = ""
	if err = f.check(ctx, target); err != nil {
		return Page{}, err
	}
	client := http.Client{}
	if f.Client != nil {
		client = *f.Client
	}
	client.Jar = nil
	client.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if len(via) > maxRedirects {
			return refuse("more than %d redirects", maxRedirects)
		}
		return f.check(req.Context(), req.URL)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target.String(), nil)
	if err != nil {
		return Page{}, refuse("the URL is not valid")
	}
	req.Header.Set("User-Agent", "Rori-web-read/1.0")
	req.Header.Set("Accept", "text/html,application/xhtml+xml,text/plain,application/json;q=0.9,*/*;q=0.1")
	response, err := client.Do(req)
	if err != nil {
		if errors.Is(err, ErrRefused) {
			return Page{}, refuse("%s", strings.TrimPrefix(errors.Unwrap(err).Error(), ErrRefused.Error()+": "))
		}
		return Page{}, err
	}
	defer response.Body.Close()
	page := Page{URL: target.String(), FinalURL: response.Request.URL.String(), Status: response.StatusCode, FetchedAt: time.Now().UTC()}
	if response.StatusCode < 200 || response.StatusCode > 299 {
		return page, refuse("the server answered HTTP %d", response.StatusCode)
	}
	header := response.Header.Get("Content-Type")
	mediaType, _, _ := mime.ParseMediaType(header)
	if !readable[mediaType] {
		return page, refuse("content type %q is not readable text", mediaType)
	}
	page.ContentType = mediaType
	limit := f.MaxBytes
	if limit <= 0 {
		limit = defaultMaxBytes
	}
	body, err := io.ReadAll(io.LimitReader(response.Body, limit+1))
	if err != nil {
		return page, err
	}
	if int64(len(body)) > limit {
		body, page.Truncated = body[:limit], true
	}
	sum := sha256.Sum256(body)
	page.Bytes, page.SHA256 = len(body), hex.EncodeToString(sum[:])
	decoded := body
	if reader, e := charset.NewReader(strings.NewReader(string(body)), header); e == nil {
		if converted, e := io.ReadAll(reader); e == nil {
			decoded = converted
		}
	}
	text := strings.ToValidUTF8(string(decoded), "�")
	if mediaType == "text/html" || mediaType == "application/xhtml+xml" {
		page.Title, text = extract(text)
	}
	text = tidy(text)
	maxText := f.MaxText
	if maxText <= 0 {
		maxText = defaultMaxText
	}
	if len(text) > maxText {
		cut := maxText
		for cut > 0 && !utf8.RuneStart(text[cut]) {
			cut--
		}
		text, page.Truncated = text[:cut], true
	}
	page.Text = text
	return page, nil
}

var skipped = map[string]bool{"script": true, "style": true, "noscript": true, "template": true, "svg": true, "iframe": true, "head": true, "nav": true, "form": true}
var block = map[string]bool{"p": true, "div": true, "br": true, "li": true, "tr": true, "h1": true, "h2": true, "h3": true, "h4": true, "h5": true, "h6": true,
	"section": true, "article": true, "header": true, "footer": true, "blockquote": true, "pre": true, "table": true, "ul": true, "ol": true, "main": true, "title": true}

// extract returns the document title and the visible text of an HTML page.
// Scripts, styles, navigation, forms and other non-content elements are dropped.
func extract(document string) (title, text string) {
	tokenizer := html.NewTokenizer(strings.NewReader(document))
	var out strings.Builder
	skipping, depth, inTitle := "", 0, false
	for {
		switch tokenizer.Next() {
		case html.ErrorToken:
			return strings.Join(strings.Fields(title), " "), out.String()
		case html.StartTagToken:
			name, _ := tokenizer.TagName()
			tag := string(name)
			switch {
			case tag == "title":
				inTitle = true
			case skipping == tag:
				depth++
			case skipping != "":
			case skipped[tag]:
				skipping, depth = tag, 1
			case block[tag]:
				out.WriteByte('\n')
			}
		case html.EndTagToken:
			name, _ := tokenizer.TagName()
			tag := string(name)
			switch {
			case tag == "title":
				inTitle = false
			case skipping == tag:
				if depth--; depth == 0 {
					skipping = ""
				}
			case skipping != "":
			case block[tag]:
				out.WriteByte('\n')
			}
		case html.SelfClosingTagToken:
			if name, _ := tokenizer.TagName(); skipping == "" && block[string(name)] {
				out.WriteByte('\n')
			}
		case html.TextToken:
			// The title lives inside head, which is otherwise skipped.
			if inTitle {
				title += string(tokenizer.Text())
			} else if skipping == "" {
				out.Write(tokenizer.Text())
			}
		}
	}
}

// tidy collapses runs of spaces and keeps at most one blank line.
func tidy(text string) string {
	var lines []string
	blank := true
	for _, line := range strings.Split(strings.ReplaceAll(text, "\r", "\n"), "\n") {
		line = strings.Join(strings.Fields(line), " ")
		if line == "" {
			if !blank {
				lines = append(lines, "")
			}
			blank = true
			continue
		}
		lines, blank = append(lines, line), false
	}
	return strings.TrimSpace(strings.Join(lines, "\n"))
}
