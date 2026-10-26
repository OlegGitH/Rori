package market

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"time"
)

const TwelveDataURL = "https://api.twelvedata.com/time_series"

type Error struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func (e *Error) Error() string { return e.Message }

// TwelveDataDaily makes exactly one bounded read. Query keys, provider error
// bodies and URLs containing keys never escape this adapter.
func TwelveDataDaily(ctx context.Context, client *http.Client, secret string, instrument Instrument) (Series, error) {
	var out Series
	if instrument.Validate() != nil || secret == "" {
		return out, &Error{"invalid_configuration", "Select an instrument and a saved Twelve Data credential."}
	}
	u, _ := url.Parse(TwelveDataURL)
	q := u.Query()
	q.Set("symbol", instrument.Symbol)
	q.Set("exchange", instrument.Exchange)
	q.Set("interval", "1day")
	q.Set("outputsize", "60")
	q.Set("apikey", secret)
	u.RawQuery = q.Encode()
	ctx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	copyClient := *client
	copyClient.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	r, err := copyClient.Do(req)
	if err != nil {
		return out, &Error{"unavailable", "Market provider request failed or timed out."}
	}
	defer r.Body.Close()
	if r.StatusCode == 401 || r.StatusCode == 403 {
		return out, &Error{"access_denied", "The key or exchange entitlement was rejected."}
	}
	if r.StatusCode == 429 {
		return out, &Error{"rate_limited", "Market provider quota is exhausted; wait before refreshing."}
	}
	if r.StatusCode != 200 {
		return out, &Error{"unavailable", "Market provider is unavailable."}
	}
	b, err := io.ReadAll(io.LimitReader(r.Body, 128*1024+1))
	if err != nil || len(b) > 128*1024 {
		return out, &Error{"invalid_response", "Market provider response exceeded limits."}
	}
	var raw struct {
		Status string `json:"status"`
		Code   int    `json:"code"`
		Meta   struct {
			Symbol   string `json:"symbol"`
			Currency string `json:"currency"`
			Exchange string `json:"exchange"`
			Interval string `json:"interval"`
		} `json:"meta"`
		Values []struct {
			Date  string `json:"datetime"`
			Open  string `json:"open"`
			High  string `json:"high"`
			Low   string `json:"low"`
			Close string `json:"close"`
		} `json:"values"`
	}
	if json.Unmarshal(b, &raw) != nil {
		return out, &Error{"invalid_response", "Market provider returned malformed data."}
	}
	if raw.Status == "error" {
		code := "provider_rejected"
		if raw.Code == 429 {
			code = "rate_limited"
		}
		return out, &Error{code, "Provider rejected this symbol, key, quota or exchange entitlement; check the provider dashboard."}
	}
	if raw.Status != "ok" || raw.Meta.Symbol != instrument.Symbol || raw.Meta.Interval != "1day" || raw.Meta.Exchange != instrument.Exchange || len(raw.Meta.Currency) != 3 || len(raw.Values) == 0 || len(raw.Values) > 60 {
		return out, &Error{"invalid_response", "Provider did not return the requested daily instrument, exchange and currency."}
	}
	out = Series{Instrument: instrument, Provider: "twelvedata", Currency: raw.Meta.Currency, Exchange: raw.Meta.Exchange, Interval: "1day", Freshness: "Daily observations · latest session may be incomplete; exchange delay and entitlements depend on your plan", RetrievedAt: time.Now().UTC(), Candles: []Candle{}}
	for _, v := range raw.Values {
		c := Candle{Date: v.Date}
		fields := []*float64{&c.Open, &c.High, &c.Low, &c.Close}
		for i, s := range []string{v.Open, v.High, v.Low, v.Close} {
			value, e := strconv.ParseFloat(s, 64)
			if e != nil {
				return Series{}, &Error{"invalid_response", "Provider returned a non-numeric price."}
			}
			*fields[i] = value
		}
		if c.Validate() != nil {
			return Series{}, &Error{"invalid_response", "Provider returned invalid daily observations."}
		}
		out.Candles = append(out.Candles, c)
	}
	sort.Slice(out.Candles, func(i, j int) bool { return out.Candles[i].Date < out.Candles[j].Date })
	for i := 1; i < len(out.Candles); i++ {
		if out.Candles[i].Date == out.Candles[i-1].Date {
			return Series{}, &Error{"invalid_response", "Provider returned duplicate observations."}
		}
	}
	return out, nil
}

func ValidateSeries(s Series) error {
	if s.Provider != "twelvedata" || s.Interval != "1day" || s.Instrument.Validate() != nil || len(s.Candles) == 0 || len(s.Candles) > 60 || len(s.Currency) != 3 || s.RetrievedAt.IsZero() {
		return fmt.Errorf("invalid series")
	}
	for i, c := range s.Candles {
		if c.Validate() != nil || (i > 0 && c.Date <= s.Candles[i-1].Date) {
			return fmt.Errorf("invalid candles")
		}
	}
	return nil
}
