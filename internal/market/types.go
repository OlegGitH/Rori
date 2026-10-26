// Package market contains read-only market research adapters. It has no order,
// account, payment or execution interfaces.
package market

import (
	"fmt"
	"math"
	"regexp"
	"time"
)

type Instrument struct {
	Symbol   string `json:"symbol"`
	Exchange string `json:"exchange"`
	Name     string `json:"name"`
	Region   string `json:"region"`
	Kind     string `json:"kind"`
}

var symbolPattern = regexp.MustCompile(`^[A-Z0-9][A-Z0-9.\-]{0,23}$`)
var exchangePattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9 .\-]{0,39}$`)

func (i Instrument) Validate() error {
	if !symbolPattern.MatchString(i.Symbol) || !exchangePattern.MatchString(i.Exchange) || len(i.Name) > 120 || (i.Region != "US" && i.Region != "Europe") || (i.Kind != "stock" && i.Kind != "etf") {
		return fmt.Errorf("invalid instrument")
	}
	return nil
}
func (i Instrument) Key() string { return i.Symbol + ":" + i.Exchange }

type Candle struct {
	Date  string  `json:"date"`
	Open  float64 `json:"open"`
	High  float64 `json:"high"`
	Low   float64 `json:"low"`
	Close float64 `json:"close"`
}

func (c Candle) Validate() error {
	if _, err := time.Parse("2006-01-02", c.Date); err != nil {
		return err
	}
	for _, v := range []float64{c.Open, c.High, c.Low, c.Close} {
		if math.IsNaN(v) || math.IsInf(v, 0) || v <= 0 {
			return fmt.Errorf("invalid price")
		}
	}
	if c.High < math.Max(c.Open, c.Close) || c.Low > math.Min(c.Open, c.Close) || c.High < c.Low {
		return fmt.Errorf("inconsistent candle")
	}
	return nil
}

type Series struct {
	Instrument  Instrument `json:"instrument"`
	Currency    string     `json:"currency"`
	Exchange    string     `json:"exchange"`
	Provider    string     `json:"provider"`
	Interval    string     `json:"interval"`
	Freshness   string     `json:"freshness"`
	RetrievedAt time.Time  `json:"retrieved_at"`
	Candles     []Candle   `json:"candles"`
}
type Analysis struct {
	Method       string   `json:"method"`
	Score        *int     `json:"score"`
	SMA20        *float64 `json:"sma20"`
	SMA50        *float64 `json:"sma50"`
	RSI14        *float64 `json:"rsi14"`
	Momentum20   *float64 `json:"momentum20_percent"`
	Label        string   `json:"label"`
	Observations []string `json:"observations"`
}
type Snapshot struct {
	ID       string   `json:"id"`
	Ref      string   `json:"ref"`
	ConfigID string   `json:"config_id"`
	Series   Series   `json:"series"`
	Analysis Analysis `json:"analysis"`
}
