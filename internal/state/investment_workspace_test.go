package state

import "testing"

func TestInvestmentMarketConfigurationValidation(t *testing.T) {
	c := DefaultMarketConfig()
	if c.Validate() != nil {
		t.Fatal(c)
	}
	for _, change := range []func(*MarketConfig){func(c *MarketConfig) { c.Provider = "arbitrary" }, func(c *MarketConfig) { c.StrategyID = "imaginary" }, func(c *MarketConfig) { c.Watchlist = nil }, func(c *MarketConfig) { c.Watchlist = append(c.Watchlist, c.Watchlist[0]) }, func(c *MarketConfig) { c.Watchlist[0].Symbol = "AAPL&apikey=secret" }, func(c *MarketConfig) { c.Watchlist[0].Region = "other" }} {
		c := DefaultMarketConfig()
		change(&c)
		if c.Validate() == nil {
			t.Fatal(c)
		}
	}
}
