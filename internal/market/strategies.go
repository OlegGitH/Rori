package market

type Strategy struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	Family       string `json:"family"`
	Status       string `json:"status"`
	Logic        string `json:"logic"`
	Requirements string `json:"requirements"`
	Risk         string `json:"risk"`
}

// Catalog deliberately distinguishes computed observations from untested
// research definitions and user strategies whose rules have not been supplied.
func Catalog() []Strategy {
	return []Strategy{
		{"sma-trend", "20 / 50-day trend", "Trend", "observable", "Compare the last close, SMA20 and SMA50; above both with SMA20 > SMA50 indicates upward alignment.", "50 daily candles. Entry, exit and sizing must still be specified for testing.", "Lagging averages and whipsaws; no validated performance."},
		{"rsi14", "RSI reversal", "Mean reversion", "observable", "Wilder RSI14 below 30 indicates oversold conditions; above 70 indicates overbought conditions.", "50 daily candles. RSI is an observation, not an automatic trade trigger.", "Extreme conditions may persist during strong trends."},
		{"breakout20", "20-session breakout", "Breakout", "observable", "Compare the latest daily close to the highest high and lowest low of the preceding 20 sessions.", "50 daily OHLC bars in this pipeline; compares the close against 20 preceding sessions. Full risk/exit rules remain research work.", "False breakouts, gap risk and execution costs."},
		{"monaco", "Monaco", "Custom", "needs_rules", "User-defined trading strategy; no verified entry or exit rules supplied.", "Provide source, instruments, timeframe, entry, exit, invalidation and sizing rules.", "Cannot evaluate or backtest until the rules are defined."},
		{"dracula", "Dracula", "Custom", "needs_rules", "User-defined trading strategy; no verified entry or exit rules supplied.", "Provide source, instruments, timeframe, entry, exit, invalidation and sizing rules.", "Cannot evaluate or backtest until the rules are defined."},
		{"momentum", "Cross-sectional momentum", "Momentum", "research", "Rank instruments by past returns and compare to a baseline.", "Consistent multi-asset history; formation and holding periods.", "Crowding, reversals and turnover costs."},
		{"relative-strength", "Relative strength", "Momentum", "research", "Compare an instrument's return to a selected benchmark.", "Aligned benchmark prices and total-return treatment.", "Benchmark selection and regime sensitivity."},
		{"macd", "MACD crossover", "Trend", "observable", "Observe the relationship between fast and slow exponential averages.", "Daily EMA12/EMA26 and EMA9 signal, each seeded with its period mean; 50 bars minimum. Entry/exit rules still required.", "Late entries and noisy range-bound signals."},
		{"bollinger", "Bollinger mean reversion", "Mean reversion", "observable", "Study deviations from a rolling mean relative to volatility bands.", "20 closes; bands use population standard deviation and 2-sigma width. Entry/exit rules still required.", "A band touch is not evidence of reversal."},
		{"vwap", "VWAP pullback", "Intraday", "research", "Study pullbacks relative to session volume-weighted price.", "Intraday prices and volume; session calendar.", "Daily bars cannot establish this signal."},
		{"opening-range", "Opening-range breakout", "Intraday", "research", "Study breaks of the first session range.", "Intraday data, opening interval and session-specific costs.", "False breaks and spread/slippage."},
		{"support-resistance", "Support / resistance", "Price action", "research", "Test repeated price levels with explicitly defined tolerance.", "Deterministic level detection and confirmation rules.", "Subjective level selection and look-ahead bias."},
		{"double-top", "Double top / bottom", "Chart pattern", "research", "Test two comparable pivots and subsequent neckline confirmation.", "Pivot algorithm, tolerance, confirmation and stop rules.", "Pattern labels alone are not validated signals."},
		{"head-shoulders", "Head and shoulders", "Chart pattern", "research", "Test a three-pivot structure and neckline break.", "Objective pivot definitions and invalidation.", "Subjectivity and false confirmation."},
		{"triangle", "Triangle / wedge", "Chart pattern", "research", "Study converging highs and lows with confirmed breaks.", "Trendline fitting, lookback and breakout criteria.", "Overfitting and failed breaks."},
		{"flag", "Flag / pennant", "Chart pattern", "research", "Study consolidation following an impulse move.", "Impulse, consolidation and confirmation thresholds.", "Selection bias and continuation assumptions."},
		{"gap", "Gap continuation / fade", "Price action", "research", "Study opening gaps relative to prior close and liquidity.", "Opening prices, event calendar and intraday history.", "News risk and stops failing across gaps."},
		{"pairs", "Pairs trading", "Relative value", "research", "Study relative deviations between linked instruments.", "Cointegration checks, borrow availability and hedge sizing.", "Relationship breakdown and shorting risk."},
		{"value", "Value screening", "Fundamental", "research", "Compare valuation measures to peers and underlying quality.", "Dated financial statements and consistent valuation ratios.", "Value traps and accounting differences."},
		{"quality", "Quality factor", "Fundamental", "research", "Compare profitability, leverage and earnings stability.", "Point-in-time fundamentals and factor definitions.", "Premium valuations and sector bias."},
		{"dividend", "Dividend quality", "Income", "research", "Study payout sustainability and total return.", "Dividend, cash-flow, tax and corporate-action history.", "Cuts, concentration and tax drag."},
		{"etf-rotation", "ETF sector rotation", "Portfolio", "research", "Rank sectors under an explicit allocation and rebalance rule.", "ETF holdings, total-return history and trading costs.", "Concentration and regime changes."},
		{"risk-parity", "Risk parity", "Portfolio", "research", "Study allocations based on measured risk contributions.", "Covariance estimates and leverage constraints.", "Correlation changes and estimation error."},
		{"dca", "Periodic investing", "Portfolio", "research", "Study fixed periodic allocations against a stated baseline.", "Cash-flow schedule, fund costs and total-return data.", "Market loss remains possible; allocation matters."},
		{"event-driven", "Event-driven research", "Events", "research", "Study a dated economic or corporate event and a falsifiable thesis.", "Verified event timestamps, comparable cases and leakage checks.", "Unanticipated reactions and event uncertainty."},
		{"ema-trend", "12 / 26-day EMA trend", "Trend", "observable", "Compare EMA12 and EMA26, initialized from their period means, to the latest close.", "50 daily bars; no automatic entry or sizing.", "Lag, whipsaws and dependence on available history."},
		{"stochastic", "Fast stochastic 14 / 3", "Momentum", "observable", "Compare the latest close to the 14-session high-low range and its 3-value average.", "16 daily OHLC bars; flat ranges have no oscillator value.", "Extreme values can persist and are not trade instructions."},
		{"atr", "Wilder ATR 14", "Volatility", "observable", "Measure average true range including gaps against the previous close.", "15 daily OHLC bars; arithmetic seed then Wilder smoothing.", "Measures volatility, not direction or profit probability."},
		{"doji", "Doji candle", "Candlestick", "observable", "Identify a latest candle body no larger than 10% of its high-low range.", "One valid daily candle with nonzero range; disclosed local threshold, trend confirmation required.", "Indecision can have no predictive value."},
		{"engulfing", "Bullish / bearish engulfing", "Candlestick", "observable", "Compare opposite-direction candle bodies; the latest must contain the preceding body.", "Two valid daily candles; nonzero opposite bodies, inclusive containment and at least one strict boundary.", "Context and confirmation are missing; not a validated reversal."},
		{"hammer", "Hammer / shooting-star geometry", "Candlestick", "observable", "Find a small body with one wick at least twice its size and an opposite wick at most half its size.", "One daily candle; body at most 30% of range and nonzero. Geometry alone does not establish trend or reversal.", "Names depend on preceding trend; geometry is not an entry trigger."},
		{"morning-star", "Morning / evening star", "Candlestick", "research", "Study a three-candle reversal structure after a directional move.", "Define preceding trend, body thresholds, gaps and confirmation.", "Loose definitions create selection bias."},
		{"inside-bar", "Inside-bar breakout", "Price action", "research", "Study an inside candle followed by a confirmed range break.", "Explicit containment, breakout timing, stop and cancellation rules.", "False breaks and intrabar ambiguity."},
		{"ichimoku", "Ichimoku cloud", "Trend", "research", "Compare price with conversion/base lines and the displaced cloud.", "9/26/52 lookbacks, displacement, full history and explicit signal rules.", "Look-ahead bias if displaced values are aligned incorrectly."},
		{"adx", "ADX trend strength", "Trend", "research", "Study directional movement and smoothed trend strength.", "Wilder smoothing, sufficient warm-up and entry/exit rules.", "Strength does not determine future direction."},
		{"donchian55", "55-session channel breakout", "Breakout", "research", "Study breaks of preceding 55-session highs or lows.", "56 OHLC bars, excluding the current bar from the channel; exits and risk limits.", "Gap execution and repeated false breaks."},
		{"obv", "On-balance volume", "Volume", "research", "Accumulate signed volume to compare price and volume trends.", "Verified comparable volume; current daily adapter contains price only.", "Volume definitions and exchange coverage can differ."},
		{"earnings-drift", "Post-earnings announcement drift", "Events", "research", "Study returns after dated earnings surprises against a baseline.", "Point-in-time announcements, estimates, timestamps and corporate actions.", "Information leakage, costs and selection bias."},
		{"minimum-volatility", "Minimum-volatility portfolio", "Portfolio", "research", "Compare constrained portfolio variance against a stated benchmark.", "Aligned multi-asset total returns, covariance method and concentration limits.", "Unstable estimates and concentrated exposures."},
		{"volatility-targeting", "Volatility-targeted allocation", "Portfolio", "research", "Study exposure changes against a defined realized-volatility target.", "Return history, target, rebalance schedule, exposure caps and costs.", "Regime changes, turnover and procyclical selling."},
	}
}
func StrategyByID(id string) (Strategy, bool) {
	for _, s := range Catalog() {
		if s.ID == id {
			return s, true
		}
	}
	return Strategy{}, false
}

type Observation struct {
	StrategyID    string `json:"strategy_id"`
	Status        string `json:"status"`
	Text          string `json:"text"`
	InstrumentKey string `json:"instrument_key,omitempty"`
}

func Observe(id string, c []Candle) Observation {
	s, ok := StrategyByID(id)
	if !ok {
		return Observation{StrategyID: id, Status: "unavailable", Text: "Unknown strategy."}
	}
	if s.Status != "observable" {
		return Observation{StrategyID: id, Status: s.Status, Text: s.Requirements}
	}
	if result, handled := observeExtended(id, c); handled {
		return result
	}
	a := Analyze(c)
	if a.Score == nil {
		return Observation{StrategyID: id, Status: "insufficient_data", Text: "At least 50 valid daily observations are required."}
	}
	text := "Upward trend is not aligned."
	n := len(c)
	close := c[n-1].Close
	switch id {
	case "sma-trend":
		if close > *a.SMA20 && *a.SMA20 > *a.SMA50 {
			text = "Close > SMA20 > SMA50: upward trend alignment."
		}
	case "rsi14":
		text = "RSI is between the conventional extreme thresholds."
		if *a.RSI14 < 30 {
			text = "RSI below 30: oversold observation; reversal is unconfirmed."
		}
		if *a.RSI14 > 70 {
			text = "RSI above 70: overbought observation; reversal is unconfirmed."
		}
	case "breakout20":
		high, low := c[n-21].High, c[n-21].Low
		for _, b := range c[n-20 : n-1] {
			if b.High > high {
				high = b.High
			}
			if b.Low < low {
				low = b.Low
			}
		}
		text = "Latest close is inside the previous 20-session range."
		if close > high {
			text = "Latest close is above the previous 20-session high."
		}
		if close < low {
			text = "Latest close is below the previous 20-session low."
		}
	}
	return Observation{StrategyID: id, Status: "observed", Text: text + " Research observation; no order or backtest result."}
}
