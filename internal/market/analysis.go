package market

import "math"

// Analyze applies a disclosed equal-weight trend/momentum rubric to daily
// observations. The number is an index, not a forecast or probability of profit.
func Analyze(candles []Candle) Analysis {
	a := Analysis{Method: "daily-trend-momentum/v1", Label: "Insufficient data", Observations: []string{}}
	if len(candles) < 50 {
		a.Observations = append(a.Observations, "At least 50 daily observations are required.")
		return a
	}
	for i, c := range candles {
		if c.Validate() != nil || (i > 0 && c.Date <= candles[i-1].Date) {
			a.Label = "Invalid data"
			return a
		}
	}
	n := len(candles)
	close := candles[n-1].Close
	mean := func(count int) float64 {
		sum := 0.0
		for _, c := range candles[n-count:] {
			sum += c.Close
		}
		return sum / float64(count)
	}
	short, long := mean(20), mean(50)
	momentum := (close/candles[n-21].Close - 1) * 100
	a.SMA20 = &short
	a.SMA50 = &long
	a.Momentum20 = &momentum
	// Wilder RSI initialization followed by smoothing over the available series.
	gain, loss := 0.0, 0.0
	for i := 1; i <= 14; i++ {
		d := candles[i].Close - candles[i-1].Close
		gain += math.Max(d, 0) / 14
		loss += math.Max(-d, 0) / 14
	}
	for i := 15; i < n; i++ {
		d := candles[i].Close - candles[i-1].Close
		gain = (gain*13 + math.Max(d, 0)) / 14
		loss = (loss*13 + math.Max(-d, 0)) / 14
	}
	rsi := 50.0
	if loss > 0 {
		rsi = 100 - 100/(1+gain/loss)
	} else if gain > 0 {
		rsi = 100
	}
	a.RSI14 = &rsi
	score := 0
	if close > short {
		score += 25
		a.Observations = append(a.Observations, "Latest close is above the 20-day mean.")
	} else {
		a.Observations = append(a.Observations, "Latest close is at or below the 20-day mean.")
	}
	if short > long {
		score += 25
		a.Observations = append(a.Observations, "20-day mean is above the 50-day mean.")
	}
	if momentum > 0 {
		score += 25
		a.Observations = append(a.Observations, "20-session price momentum is positive.")
	}
	if rsi >= 50 && rsi <= 70 {
		score += 25
		a.Observations = append(a.Observations, "RSI is between 50 and 70.")
	}
	a.Score = &score
	a.Label = "Mixed technical conditions"
	if score >= 75 {
		a.Label = "Stronger technical alignment"
	} else if score <= 25 {
		a.Label = "Weaker technical alignment"
	}
	a.Observations = append(a.Observations, "Each of four conditions contributes 25 points. No fundamentals, fees, dividends, FX or predictive calibration are included.")
	return a
}
