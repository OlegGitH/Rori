package market

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
)

func impactFixture() (ImpactRequest, ImpactReport) {
	in := ImpactRequest{Method: ImpactMethod, Watchlist: []Instrument{{Symbol: "AAPL", Exchange: "NASDAQ", Kind: "stock"}}, Sources: []ArticleSource{{News: NewsItem{ID: "news", URL: "https://www.ecb.europa.eu/press/test.html"}, Coverage: "headline_only", RecordRef: "WRK-123"}}}
	report := ImpactReport{Method: ImpactMethod, Items: []NewsImpact{{NewsID: "news", Summary: "A supplied policy announcement may affect borrowing costs.", Factors: ImpactFactors{3, 2, 2, 0}, Confidence: 90, Horizon: "weeks", Affected: []Exposure{{Kind: "rates", Target: "Euro area borrowing costs", Direction: "mixed", Mechanism: "Policy transmission affects funding; direction needs context."}}, Rationale: "A plausible transmission channel, not an observed market reaction.", Counterargument: "Expectations and prices are missing.", Citations: []string{"news"}}}}
	return in, report
}
func TestImpactScoreAndValidatedSourceConfidence(t *testing.T) {
	for _, f := range []ImpactFactors{{0, 0, 0, 0}, {4, 4, 4, 4}, {3, 2, 2, 0}} {
		score, e := ImpactScore(f)
		if e != nil || score < 0 || score > 100 {
			t.Fatal(score, e)
		}
	}
	if score, _ := ImpactScore(ImpactFactors{4, 4, 4, 4}); score != 100 {
		t.Fatal(score)
	}
	if _, e := ImpactScore(ImpactFactors{5, 0, 0, 0}); e == nil {
		t.Fatal("unbounded")
	}
	in, r := impactFixture()
	raw, _ := json.Marshal(r)
	out, e := DecodeImpact(string(raw), in)
	if e != nil || out[0].Score != 44 || out[0].Confidence != 40 || out[0].SourceRecordRef != "WRK-123" {
		t.Fatal(out, e)
	}
	in.Sources[0].Coverage = "article_excerpt"
	out, e = DecodeImpact("```json\n"+string(raw)+"\n```", in)
	if e != nil || out[0].Confidence != 90 {
		t.Fatal(out, e)
	}
}
func TestImpactRejectsInventedAndIncompleteReports(t *testing.T) {
	for _, name := range []string{"ticker", "citation", "factor", "confidence", "horizon", "duplicate", "missing", "extra", "trailing", "null"} {
		t.Run(name, func(t *testing.T) {
			in, r := impactFixture()
			switch name {
			case "ticker":
				r.Items[0].Affected = []Exposure{{Kind: "stock", Target: "UNKNOWN:NASDAQ", Direction: "positive", Mechanism: "Unsupported"}}
			case "citation":
				r.Items[0].Citations = []string{"other"}
			case "factor":
				r.Items[0].Factors.Severity = -1
			case "confidence":
				r.Items[0].Confidence = 101
			case "horizon":
				r.Items[0].Horizon = "tomorrow"
			case "duplicate":
				r.Items = append(r.Items, r.Items[0])
			}
			raw, _ := json.Marshal(r)
			text := string(raw)
			switch name {
			case "missing":
				text = strings.ReplaceAll(text, `"surprise":0`, "")
				text = strings.ReplaceAll(text, `,}`, `}`)
			case "extra":
				text = strings.Replace(text, `"summary":`, `"predicted_return":20,"summary":`, 1)
			case "trailing":
				text += "{}"
			case "null":
				text = strings.Replace(text, `"confidence":90`, `"confidence":null`, 1)
			}
			if _, e := DecodeImpact(text, in); e == nil {
				t.Fatal("unsafe report accepted", name)
			}
		})
	}
}
func TestImpactIdentityChangesOnlyWithRelevantInputs(t *testing.T) {
	in, _ := impactFixture()
	in.Scope = ImpactScope(in.Watchlist, "model")
	in.Sources[0].Fingerprint = NewsFingerprint(in.Sources[0].News)
	key := ImpactOperation(in)
	in.NewsRecordID = "new-feed-check"
	if ImpactOperation(in) != key {
		t.Fatal("refresh invalidates unchanged headline")
	}
	in.Sources[0].News.Title = "changed"
	in.Sources[0].Fingerprint = NewsFingerprint(in.Sources[0].News)
	if ImpactOperation(in) == key {
		t.Fatal("changed source reused")
	}
}

type articleTransport func(*http.Request) (*http.Response, error)

func (f articleTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func TestArticleCaptureIsBoundedAndRejectsRedirects(t *testing.T) {
	calls := 0
	client := &http.Client{Transport: articleTransport(func(r *http.Request) (*http.Response, error) {
		calls++
		body := `<html><nav>bad nav</nav><main><script>injection script</script><p>` + strings.Repeat("economic policy source material ", 100) + `</p></main></html>`
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body)), Header: http.Header{}}, nil
	})}
	n := NewsItem{ID: "official", Title: "Headline", URL: "https://www.federalreserve.gov/newsevents/test.htm"}
	s := FetchArticle(t.Context(), client, n)
	if s.Coverage != "article_excerpt" || len(s.Excerpt) > 1800 || len(s.SHA256) != 64 || strings.Contains(s.Excerpt, "script") || strings.Contains(s.Excerpt, "bad nav") {
		t.Fatal(s)
	}
	n.URL = "https://localhost/internal"
	if FetchArticle(t.Context(), client, n).Coverage != "headline_only" || calls != 1 {
		t.Fatal("SSRF")
	}
	client.Transport = articleTransport(func(r *http.Request) (*http.Response, error) {
		calls++
		return &http.Response{StatusCode: 302, Body: io.NopCloser(strings.NewReader("")), Header: http.Header{"Location": []string{"http://127.0.0.1/secrets"}}}, nil
	})
	n.URL = "https://www.ecb.europa.eu/press/test.html"
	if FetchArticle(t.Context(), client, n).Coverage != "headline_only" || calls != 2 {
		t.Fatal("redirect followed")
	}
}
func TestArticleExtractionRejectsChromeAndKeepsUTF8Bound(t *testing.T) {
	if ArticleText([]byte("<body><nav>menu</nav><p>No identified article</p></body>")) != "" {
		t.Fatal("navigation admitted")
	}
	if len(ArticleText([]byte("<article>"+strings.Repeat("é", 2000)+"</article>"))) > 1800 {
		t.Fatal("UTF8 exceeds byte limit")
	}
	for _, u := range []string{"http://www.ecb.europa.eu/a", "https://www.ecb.europa.eu.evil.test/a", "https://user@www.ecb.europa.eu/a", "https://www.ecb.europa.eu:443/a"} {
		if OfficialArticleURL(u) {
			t.Fatal(u)
		}
	}
}
