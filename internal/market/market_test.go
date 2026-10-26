package market

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"strings"
	"testing"
	"time"
)

type transport func(*http.Request) (*http.Response, error)

func (f transport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func prices(n int, step float64) []Candle {
	out := []Candle{}
	for i := 0; i < n; i++ {
		p := 200 + float64(i)*step
		out = append(out, Candle{Date: time.Date(2026, 1, 1+i, 0, 0, 0, 0, time.UTC).Format("2006-01-02"), Open: p, High: p + 1, Low: p - 1, Close: p})
	}
	return out
}
func TestAnalysisConditionsAndUnknowns(t *testing.T) {
	for _, tc := range []struct {
		name  string
		step  float64
		score int
		rsi   float64
	}{{"rising", 1, 75, 100}, {"falling", -1, 0, 0}, {"flat", 0, 25, 50}} {
		t.Run(tc.name, func(t *testing.T) {
			a := Analyze(prices(60, tc.step))
			if a.Score == nil || *a.Score != tc.score || *a.RSI14 != tc.rsi || a.Method != "daily-trend-momentum/v1" {
				t.Fatal(a)
			}
		})
	}
	for _, c := range [][]Candle{nil, prices(49, 1), append(prices(59, 1), Candle{Date: "invalid", Close: math.NaN()})} {
		if Analyze(c).Score != nil {
			t.Fatal("invented score")
		}
	}
	c := prices(60, 1)
	c[5] = c[4]
	if Analyze(c).Score != nil {
		t.Fatal("duplicate dates")
	}
}
func TestCatalogAndStrategies(t *testing.T) {
	seen := map[string]bool{}
	for _, s := range Catalog() {
		if seen[s.ID] || s.Logic == "" || s.Requirements == "" || s.Risk == "" {
			t.Fatal(s)
		}
		seen[s.ID] = true
		if _, ok := StrategyByID(s.ID); !ok {
			t.Fatal(s)
		}
	}
	if len(seen) != 40 {
		t.Fatal(len(seen))
	}
	for _, id := range []string{"monaco", "dracula"} {
		if Observe(id, prices(60, 1)).Status != "needs_rules" {
			t.Fatal("invented custom rules")
		}
	}
	for _, id := range []string{"sma-trend", "rsi14", "breakout20", "macd", "bollinger", "ema-trend", "stochastic", "atr", "doji", "engulfing", "hammer"} {
		if Observe(id, prices(60, 1)).Status != "observed" || Observe(id, nil).Status != "insufficient_data" {
			t.Fatal(id)
		}
	}
	if Observe("value", prices(60, 1)).Status != "research" || Observe("bad", nil).Status != "unavailable" {
		t.Fatal("unsupported strategy computed")
	}
}
func TestInstrumentAndCandleValidation(t *testing.T) {
	valid := Instrument{Symbol: "AAPL", Exchange: "NASDAQ", Region: "US", Kind: "stock"}
	if valid.Validate() != nil {
		t.Fatal(valid)
	}
	for _, symbol := range []string{"", "../secrets", "AAPL,MSFT", "AAPL&apikey=bad"} {
		i := valid
		i.Symbol = symbol
		if i.Validate() == nil {
			t.Fatal(symbol)
		}
	}
	c := prices(1, 1)[0]
	c.High = c.Close - 1
	if c.Validate() == nil {
		t.Fatal("invalid OHLC")
	}
	if ValidateSeries(Series{}) == nil {
		t.Fatal("empty series")
	}
}
func fixtureResponse() string {
	values := []map[string]string{}
	for _, c := range prices(60, 1) {
		values = append(values, map[string]string{"datetime": c.Date, "open": fmt.Sprint(c.Open), "high": fmt.Sprint(c.High), "low": fmt.Sprint(c.Low), "close": fmt.Sprint(c.Close)})
	}
	b, _ := json.Marshal(map[string]any{"status": "ok", "meta": map[string]string{"symbol": "AAPL", "currency": "USD", "exchange": "NASDAQ", "interval": "1day"}, "values": values})
	return string(b)
}
func TestTwelveDataContractAndSanitizedFailures(t *testing.T) {
	i := Instrument{Symbol: "AAPL", Exchange: "NASDAQ", Region: "US", Kind: "stock"}
	secret := "never-expose-this-key"
	for _, tc := range []struct {
		name, body, code string
		status           int
		network          bool
	}{{"success", fixtureResponse(), "", 200, false}, {"auth", "", "access_denied", 401, false}, {"forbidden", "", "access_denied", 403, false}, {"throttle", "", "rate_limited", 429, false}, {"outage", "", "unavailable", 503, false}, {"provider-throttle", `{"status":"error","code":429,"message":"never-expose-this-key"}`, "rate_limited", 200, false}, {"provider-error", `{"status":"error","code":400,"message":"never-expose-this-key"}`, "provider_rejected", 200, false}, {"malformed", "{", "invalid_response", 200, false}, {"oversized", strings.Repeat("a", 128*1024+2), "invalid_response", 200, false}, {"network", "", "unavailable", 0, true}, {"wrong-symbol", strings.ReplaceAll(fixtureResponse(), "AAPL", "MSFT"), "invalid_response", 200, false}, {"wrong-exchange", strings.ReplaceAll(fixtureResponse(), "NASDAQ", "NYSE"), "invalid_response", 200, false}, {"invalid-number", strings.Replace(fixtureResponse(), `"close":"200"`, `"close":"NaN"`, 1), "invalid_response", 200, false}} {
		t.Run(tc.name, func(t *testing.T) {
			count := 0
			client := &http.Client{Transport: transport(func(r *http.Request) (*http.Response, error) {
				count++
				if r.Method != "GET" || r.URL.Host != "api.twelvedata.com" || r.URL.Query().Get("apikey") != secret || r.URL.Query().Get("outputsize") != "60" {
					t.Fatal("request contract")
				}
				if tc.network {
					return nil, fmt.Errorf("network url contains %s", secret)
				}
				return &http.Response{StatusCode: tc.status, Body: io.NopCloser(strings.NewReader(tc.body)), Header: http.Header{}, Request: r}, nil
			})}
			out, err := TwelveDataDaily(context.Background(), client, secret, i)
			if count != 1 {
				t.Fatal(count)
			}
			if tc.code == "" {
				if err != nil || ValidateSeries(out) != nil || len(out.Candles) != 60 {
					t.Fatal(err, out)
				}
				return
			}
			var e *Error
			if !errors.As(err, &e) || e.Code != tc.code || strings.Contains(err.Error(), secret) {
				t.Fatal(err)
			}
		})
	}
}
func TestTwelveDataRejectsRedirectAndInvalidConfiguration(t *testing.T) {
	i := Instrument{Symbol: "AAPL", Exchange: "NASDAQ", Region: "US", Kind: "stock"}
	client := &http.Client{Transport: transport(func(r *http.Request) (*http.Response, error) {
		if r.URL.Host != "api.twelvedata.com" {
			t.Fatal("key followed redirect")
		}
		return &http.Response{StatusCode: 302, Header: http.Header{"Location": []string{"https://evil.example"}}, Body: io.NopCloser(strings.NewReader("")), Request: r}, nil
	})}
	if _, err := TwelveDataDaily(t.Context(), client, "secret", i); err == nil {
		t.Fatal("accepted redirect")
	}
	if _, err := TwelveDataDaily(t.Context(), client, "", i); err == nil {
		t.Fatal("missing key")
	}
}
func TestNewsProvenanceAndUnsafeLinks(t *testing.T) {
	f := Feeds()[2]
	raw := `<rss><channel><item><title><![CDATA[<b>Person Name: Monetary policy</b>]]></title><link>https://www.ecb.europa.eu/press/key/date/2026/example.html</link><pubDate>Thu, 08 Oct 2026 08:00:00 +0200</pubDate></item><item><title>Malicious</title><link>https://evil.example/payload</link></item><item><title>Script</title><link>javascript:alert(1)</link></item><item><title>Duplicate</title><link>https://www.ecb.europa.eu/press/key/date/2026/example.html</link></item></channel></rss>`
	items, err := ParseFeed(f, []byte(raw))
	if err != nil || len(items) != 1 || items[0].Speaker != "Person Name" || items[0].Kind != "commentary" || items[0].Topic != "Monetary policy" || items[0].PublishedAt == nil || strings.Contains(items[0].Title, "<") {
		t.Fatal(items, err)
	}
	n := News{Items: append(items, items...)}
	SortNews(&n)
	if len(n.Items) != 1 {
		t.Fatal("duplicate news")
	}
	if _, err = ParseFeed(f, []byte("malformed")); err == nil {
		t.Fatal("invalid XML")
	}
}
func TestNewsFetchAndPartialFailure(t *testing.T) {
	for _, status := range []int{200, 403} {
		client := &http.Client{Transport: transport(func(r *http.Request) (*http.Response, error) {
			if r.Header.Get("User-Agent") == "" {
				t.Fatal("missing user agent")
			}
			return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(`<rss><channel/></rss>`)), Request: r}, nil
		})}
		_, err := FetchFeed(t.Context(), client, Feeds()[0])
		if (err == nil) != (status == 200) {
			t.Fatal(err)
		}
	}
}
