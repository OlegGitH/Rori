package state

import (
	"testing"
	"time"
)

func testRadarArticle() RadarArticleInput {
	return RadarArticleInput{Slug: "quantum-sound", ProjectID: "project", OperationKey: "article-1", Content: RadarArticleContent{Title: "Quantum sound", Summary: "A measurement explainer", Discipline: "quantum", Format: "feature", Maturity: "Laboratory demonstration", WhyImportant: "Measurement", Limitations: "Needs replication", WatchNext: "Independent experiments", CheckedAt: time.Now().UTC().Add(-time.Minute), Sources: []RadarArticleSource{{ID: "paper", Title: "Primary reference", URL: "https://www.nature.com/example", Publisher: "Nature", PublishedDate: "2026-04-03", Access: "full_text", Kind: "paper"}}, Sections: []RadarArticleSection{{ID: "discovery", Title: "What happened", Body: "Observed motion", Kind: "reported", SourceIDs: []string{"paper"}}}}}
}
func TestValidateRadarArticle(t *testing.T) {
	if err := ValidateRadarArticle(testRadarArticle()); err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name   string
		change func(*RadarArticleInput)
	}{
		{"unsafe link", func(i *RadarArticleInput) { i.Content.Sources[0].URL = "javascript:alert(1)" }},
		{"local source", func(i *RadarArticleInput) { i.Content.Sources[0].URL = "https://127.0.0.1/key" }},
		{"credentials", func(i *RadarArticleInput) { i.Content.Sources[0].URL = "https://secret@nature.com/x" }},
		{"unknown citation", func(i *RadarArticleInput) { i.Content.Sections[0].SourceIDs = []string{"missing"} }},
		{"unsupported reported claim", func(i *RadarArticleInput) { i.Content.Sections[0].SourceIDs = nil }},
		{"duplicate source", func(i *RadarArticleInput) { i.Content.Sources = append(i.Content.Sources, i.Content.Sources[0]) }},
		{"duplicate section", func(i *RadarArticleInput) { i.Content.Sections = append(i.Content.Sections, i.Content.Sections[0]) }},
		{"future check", func(i *RadarArticleInput) { i.Content.CheckedAt = time.Now().Add(time.Hour) }},
		{"future publication", func(i *RadarArticleInput) { i.Content.Sources[0].PublishedDate = "2099-01-01" }},
		{"unknown discipline", func(i *RadarArticleInput) { i.Content.Discipline = "invented" }},
		{"oversize", func(i *RadarArticleInput) { i.Content.Sections[0].Body = string(make([]byte, 16001)) }},
		{"unsafe slug", func(i *RadarArticleInput) { i.Slug = "../secret" }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			i := testRadarArticle()
			tt.change(&i)
			if ValidateRadarArticle(i) == nil {
				t.Fatal("accepted invalid content")
			}
		})
	}
}
func TestRadarArticleReadingTime(t *testing.T) {
	a := RadarArticle{Content: testRadarArticle().Content}
	articleStats(&a)
	if a.WordCount < 10 || a.ReadingMinutes != 1 || a.EditorialStatus != "review_pending" {
		t.Fatal(a)
	}
}
