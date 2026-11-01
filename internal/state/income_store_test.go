package state

import (
	"strings"
	"testing"
)

func TestIncomeProductPublicationInputs(t *testing.T) {
	valid := IncomeProductInput{Title: "Original template", Description: "Description", PriceGrosz: 9900, AssetName: "template.md", AssetText: "Original material"}
	if valid.Validate() != nil {
		t.Fatal("valid rejected")
	}
	for _, change := range []func(*IncomeProductInput){func(p *IncomeProductInput) { p.AssetName = "../secrets.txt" }, func(p *IncomeProductInput) { p.PriceGrosz = 0 }, func(p *IncomeProductInput) { p.AssetName = "index.html" }, func(p *IncomeProductInput) { p.AssetText = strings.Repeat("x", 48001) }, func(p *IncomeProductInput) { p.Title = " " }} {
		v := valid
		change(&v)
		if v.Validate() == nil {
			t.Fatal("invalid accepted")
		}
	}
	if IncomeHash(valid) == IncomeHash(IncomeProductInput{Title: "altered"}) {
		t.Fatal("approval hashes collide")
	}
}
func TestIncomeShopOriginBoundary(t *testing.T) {
	for _, v := range []string{"https://shop.example", "http://127.0.0.1:3500", "http://localhost:3500"} {
		if !ValidShopOrigin(v) {
			t.Fatal(v)
		}
	}
	for _, v := range []string{"http://example.com", "https://user:secret@example.com", "https://example.com/redirect", "https://example.com?next=evil", "javascript:evil"} {
		if ValidShopOrigin(v) {
			t.Fatal(v)
		}
	}
}
