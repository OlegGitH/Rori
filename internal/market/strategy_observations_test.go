package market

import (
	"math"
	"strings"
	"testing"
)

func TestExtendedStrategyNumericObservations(t *testing.T) {
	cases := []struct {
		id   string
		bars []Candle
		want string
	}{
		{"ema-trend", prices(60, 1), "EMA12 253.5000; EMA26 246.5000"},
		{"macd", prices(60, 1), "MACD12/26 7.0000"},
		{"bollinger", prices(20, 1), "lower 197.9674; mean 209.5000; upper 221.0326"},
		{"stochastic", prices(16, 1), "%K14 93.33; %D3 93.33"},
		{"atr", prices(15, 1), "Wilder ATR14 2.0000"},
		{"doji", prices(1, 0), "doji geometry; indecision only"},
	}
	for _, tc := range cases {
		t.Run(tc.id, func(t *testing.T) {
			o := Observe(tc.id, tc.bars)
			if o.Status != "observed" || !strings.Contains(o.Text, tc.want) || !strings.Contains(o.Text, "no order, backtest or profit probability") {
				t.Fatal(o)
			}
		})
	}
	c := prices(16, 0)
	c[15].Open = 220
	c[15].High = 221
	c[15].Low = 219
	c[15].Close = 220
	if o := Observe("atr", c); !strings.Contains(o.Text, "3.3571") {
		t.Fatal("Wilder gap calculation", o)
	}
	if got := ema([]float64{1, 2, 3, 6}, 3); len(got) != 2 || got[0] != 2 || got[1] != 4 {
		t.Fatal("SMA seed and EMA smoothing", got)
	}
	if ema([]float64{1}, 3) != nil {
		t.Fatal("insufficient EMA")
	}
}

func TestCandleGeometryAndDegenerateWindows(t *testing.T) {
	c := prices(2, 0)
	c[0].Open = 202
	c[0].Close = 200
	c[0].High = 203
	c[0].Low = 199
	c[1].Open = 199
	c[1].Close = 203
	c[1].Low = 198
	c[1].High = 204
	if !strings.Contains(Observe("engulfing", c).Text, "bullish geometry") {
		t.Fatal("missing bullish containment")
	}
	c[1].Open = 203
	c[1].Close = 199
	c[0].Open = 200
	c[0].Close = 202
	if !strings.Contains(Observe("engulfing", c).Text, "bearish geometry") {
		t.Fatal("missing bearish containment")
	}
	c[1].Open = 200
	c[1].Close = 202
	if !strings.Contains(Observe("engulfing", c).Text, "No opposite-direction") {
		t.Fatal("same direction isn't engulfing")
	}
	bar := prices(1, 0)
	bar[0].Open = 200
	bar[0].Close = 201
	bar[0].High = 201.4
	bar[0].Low = 197
	if !strings.Contains(Observe("hammer", bar).Text, "hammer-like geometry") {
		t.Fatal("lower wick")
	}
	bar[0].High = 204
	bar[0].Low = 199.6
	if !strings.Contains(Observe("hammer", bar).Text, "shooting-star-like geometry") {
		t.Fatal("upper wick")
	}
	flat := prices(16, 0)
	for i := range flat {
		flat[i].High = flat[i].Close
		flat[i].Low = flat[i].Close
	}
	if !strings.Contains(Observe("stochastic", flat).Text, "undefined") || !strings.Contains(Observe("doji", flat).Text, "undefined") {
		t.Fatal("zero range must not fabricate values")
	}
}

func TestExtendedStrategiesRejectCorruptOrUnorderedData(t *testing.T) {
	for _, id := range []string{"ema-trend", "macd", "bollinger", "stochastic", "atr", "doji", "engulfing", "hammer"} {
		t.Run(id, func(t *testing.T) {
			for _, bad := range []string{"duplicate", "unordered", "nan", "ohlc"} {
				c := prices(60, 1)
				switch bad {
				case "duplicate":
					c[5] = c[4]
				case "unordered":
					c[4], c[5] = c[5], c[4]
				case "nan":
					c[3].Close = math.NaN()
				case "ohlc":
					c[3].High = c[3].Low - 1
				}
				if o := Observe(id, c); o.Status != "invalid_data" {
					t.Fatal(bad, o)
				}
			}
		})
	}
}
