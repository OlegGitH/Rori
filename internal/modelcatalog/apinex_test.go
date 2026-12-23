package modelcatalog

import "testing"

func TestAPINexDoesNotInheritUpstreamPrices(t *testing.T) {
	for _, route := range []string{"apinex::gpt-5.6-sol", "apinex::free/claude-sonnet-4-6"} {
		if _, ok := Lookup(route); ok {
			t.Fatal("guessed gateway price", route)
		}
	}
	if Host("apinex", "") != "api.apinex.bond" || FunctionTools("apinex") {
		t.Fatal("wrong gateway capabilities")
	}
}
