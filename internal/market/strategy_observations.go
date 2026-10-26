package market

import (
	"fmt"
	"math"
)

// Observations use disclosed formulas; no execution or return claim is implied.
func observeExtended(id string, c []Candle) (Observation, bool) {
	minimum := map[string]int{"macd": 50, "ema-trend": 50, "bollinger": 20, "stochastic": 16, "atr": 15, "doji": 1, "engulfing": 2, "hammer": 1}
	count, handled := minimum[id]
	if !handled {
		return Observation{}, false
	}
	result := Observation{StrategyID: id, Status: "insufficient_data", Text: fmt.Sprintf("At least %d valid daily observations are required.", count)}
	if len(c) < count {
		return result, true
	}
	for i, bar := range c {
		if bar.Validate() != nil || (i > 0 && bar.Date <= c[i-1].Date) {
			result.Status = "invalid_data"
			result.Text = "Invalid or unordered daily observations."
			return result, true
		}
	}
	result.Status = "observed"
	latest := c[len(c)-1]
	switch id {
	case "macd", "ema-trend":
		result.Text = observeEMA(id, c)
	case "bollinger":
		result.Text = observeBands(c)
	case "stochastic":
		result.Text = observeStochastic(c)
	case "atr":
		result.Text = observeATR(c)
	case "doji":
		rangeSize := latest.High - latest.Low
		result.Text = "Latest body exceeds 10% of its range: no doji geometry."
		if rangeSize == 0 {
			result.Text = "Zero-range candle: doji geometry is undefined."
		} else if math.Abs(latest.Close-latest.Open) <= rangeSize*0.1 {
			result.Text = "Latest body is at most 10% of its range: doji geometry; indecision only."
		}
	case "engulfing":
		result.Text = observeEngulfing(c[len(c)-2], latest)
	case "hammer":
		result.Text = observeWicks(latest)
	}
	result.Text += " Research observation; no order, backtest or profit probability."
	return result, true
}

func ema(values []float64, period int) []float64 {
	if len(values) < period {
		return nil
	}
	seed := 0.0
	for _, v := range values[:period] {
		seed += v / float64(period)
	}
	out := []float64{seed}
	alpha := 2.0 / float64(period+1)
	for _, v := range values[period:] {
		seed += alpha * (v - seed)
		out = append(out, seed)
	}
	return out
}
func observeEMA(id string, c []Candle) string {
	values := make([]float64, len(c))
	for i, b := range c {
		values[i] = b.Close
	}
	fast, slow := ema(values, 12), ema(values, 26)
	if id == "ema-trend" {
		return fmt.Sprintf("EMA12 %.4f; EMA26 %.4f; latest close %.4f. Values describe trend alignment.", fast[len(fast)-1], slow[len(slow)-1], values[len(values)-1])
	}
	macd := make([]float64, len(slow))
	for i, v := range slow {
		macd[i] = fast[i+14] - v
	}
	signal := ema(macd, 9)
	m, sg := macd[len(macd)-1], signal[len(signal)-1]
	relation := "at"
	if m > sg {
		relation = "above"
	} else if m < sg {
		relation = "below"
	}
	cross := "No latest signal-line crossover."
	previous := macd[len(macd)-2] - signal[len(signal)-2]
	current := m - sg
	if previous <= 0 && current > 0 {
		cross = "Latest upward signal-line crossover."
	} else if previous >= 0 && current < 0 {
		cross = "Latest downward signal-line crossover."
	}
	return fmt.Sprintf("MACD12/26 %.4f is %s EMA9 signal %.4f; histogram %.4f. %s", m, relation, sg, current, cross)
}
func observeBands(c []Candle) string {
	window := c[len(c)-20:]
	mean := 0.0
	for _, b := range window {
		mean += b.Close / 20
	}
	variance := 0.0
	for _, b := range window {
		variance += (b.Close - mean) * (b.Close - mean) / 20
	}
	deviation := math.Sqrt(variance)
	low, high := mean-2*deviation, mean+2*deviation
	relation := "inside"
	close := c[len(c)-1].Close
	if close > high {
		relation = "above"
	} else if close < low {
		relation = "below"
	}
	return fmt.Sprintf("Close is %s 20-session, 2-sigma bands: lower %.4f; mean %.4f; upper %.4f. Population deviation; no reversal established.", relation, low, mean, high)
}
func observeStochastic(c []Candle) string {
	values := []float64{}
	for end := len(c) - 2; end <= len(c); end++ {
		window := c[end-14 : end]
		high, low := window[0].High, window[0].Low
		for _, b := range window[1:] {
			high = math.Max(high, b.High)
			low = math.Min(low, b.Low)
		}
		if high == low {
			return "A zero-range 14-session window makes %K or its 3-session %D undefined."
		}
		values = append(values, 100*(window[13].Close-low)/(high-low))
	}
	return fmt.Sprintf("Fast stochastic %%K14 %.2f; %%D3 %.2f. Conventional 20/80 thresholds describe extremes, not a confirmed reversal.", values[2], (values[0]+values[1]+values[2])/3)
}
func observeATR(c []Candle) string {
	atr := 0.0
	for i := 1; i < len(c); i++ {
		tr := math.Max(c[i].High-c[i].Low, math.Max(math.Abs(c[i].High-c[i-1].Close), math.Abs(c[i].Low-c[i-1].Close)))
		if i <= 14 {
			atr += tr / 14
		} else {
			atr = (atr*13 + tr) / 14
		}
	}
	return fmt.Sprintf("Wilder ATR14 %.4f (%.2f%% of latest close). Includes gaps; measures range, not direction.", atr, atr/c[len(c)-1].Close*100)
}
func observeEngulfing(previous, current Candle) string {
	oldBody, newBody := previous.Close-previous.Open, current.Close-current.Open
	oldLow, oldHigh := math.Min(previous.Open, previous.Close), math.Max(previous.Open, previous.Close)
	newLow, newHigh := math.Min(current.Open, current.Close), math.Max(current.Open, current.Close)
	if oldBody*newBody < 0 && newLow <= oldLow && newHigh >= oldHigh && (newLow < oldLow || newHigh > oldHigh) {
		direction := "bearish"
		if newBody > 0 {
			direction = "bullish"
		}
		return "Latest opposite-direction body engulfs the preceding body: " + direction + " geometry; trend confirmation required."
	}
	return "No opposite-direction engulfing body under the disclosed containment rule."
}
func observeWicks(c Candle) string {
	body, span := math.Abs(c.Close-c.Open), c.High-c.Low
	if body == 0 || span == 0 || body > span*0.3 {
		return "No hammer/shooting-star geometry under the disclosed body and wick thresholds."
	}
	upper, lower := c.High-math.Max(c.Open, c.Close), math.Min(c.Open, c.Close)-c.Low
	if lower >= body*2 && upper <= body*0.5 {
		return "Long lower wick with small upper wick: hammer-like geometry. Preceding trend and confirmation are not established."
	}
	if upper >= body*2 && lower <= body*0.5 {
		return "Long upper wick with small lower wick: shooting-star-like geometry. Preceding trend and confirmation are not established."
	}
	return "No hammer/shooting-star geometry under the disclosed body and wick thresholds."
}
