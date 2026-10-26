package state

import (
	"encoding/json"
	"strings"
	"testing"
)

func mobileFixture() MobileIdeaInput {
	return MobileIdeaInput{Title: "Offline learning inbox", Key: "fixture", Content: MobileContent{Problem: "Notes get lost", Audience: "Readers", Solution: "An offline reading queue", Platforms: []string{"ios", "android"}, Sources: []string{"https://example.com/source"}, Origin: "manual"}}
}
func mobileResult(i MobileIdea) MobileAssessment {
	return MobileAssessment{SnapshotHash: "snapshot", Summary: "Compare unvalidated hypotheses; interview users first.", Rankings: []MobileRanking{{IdeaID: i.ID, Demand: 50, Feasibility: 80, Differentiation: 30, Value: 70, Risk: 20, Confidence: 40, Rationale: "Feasible but demand unknown.", Plan: "Build a local prototype and test persistence. No release until signed build and approval.", SourceRefs: i.Content.Sources}}}
}
func TestMobileAssessmentValidationAndRanking(t *testing.T) {
	i := MobileIdea{ID: "one", Content: mobileFixture().Content}
	valid := mobileResult(i)
	raw, _ := json.Marshal(valid)
	r, e := parseMobileAssessment(string(raw), "snapshot", []MobileIdea{i})
	if e != nil || r.Rankings[0].Score() != 60.5 {
		t.Fatal(r, e)
	}
	cases := map[string]func(*MobileAssessment){"wrong snapshot": func(r *MobileAssessment) { r.SnapshotHash = "other" }, "invented research": func(r *MobileAssessment) { r.LiveResearch = true }, "unknown idea": func(r *MobileAssessment) { r.Rankings[0].IdeaID = "foreign" }, "invented source": func(r *MobileAssessment) { r.Rankings[0].SourceRefs = []string{"https://fabricated.example"} }, "range": func(r *MobileAssessment) { r.Rankings[0].Confidence = 101 }, "missing plan": func(r *MobileAssessment) { r.Rankings[0].Plan = "" }, "missing idea": func(r *MobileAssessment) { r.Rankings = nil }, "duplicate idea": func(r *MobileAssessment) { r.Rankings = append(r.Rankings, r.Rankings[0]) }}
	for name, change := range cases {
		t.Run(name, func(t *testing.T) {
			r := mobileResult(i)
			change(&r)
			b, _ := json.Marshal(r)
			if _, err := parseMobileAssessment(string(b), "snapshot", []MobileIdea{i}); err == nil {
				t.Fatal("invalid report accepted")
			}
		})
	}
	for _, r := range []string{string(raw) + " {}", strings.TrimSuffix(string(raw), "}") + `,"unknown":true}`, strings.Repeat("x", 24001)} {
		if _, err := parseMobileAssessment(r, "snapshot", []MobileIdea{i}); err == nil {
			t.Fatal("malformed report accepted")
		}
	}
	two := i
	two.ID = "two"
	r = mobileResult(i)
	r.Rankings = append(r.Rankings, r.Rankings[0])
	r.Rankings[1].IdeaID = "two"
	r.Rankings[1].Demand = 100
	b, _ := json.Marshal(r)
	r, e = parseMobileAssessment(string(b), "snapshot", []MobileIdea{i, two})
	if e != nil || r.Rankings[0].IdeaID != "two" {
		t.Fatal("weighted sort", r, e)
	}
}
func TestMobileIdeaValidation(t *testing.T) {
	if !mobileFixture().Validate() {
		t.Fatal("valid fixture")
	}
	for _, change := range []func(*MobileIdeaInput){func(i *MobileIdeaInput) { i.Content.Platforms = []string{"ios", "ios"} }, func(i *MobileIdeaInput) { i.Content.RepositoryURL = "javascript:alert(1)" }, func(i *MobileIdeaInput) { i.Content.Sources = []string{"https://user:password@example.com"} }, func(i *MobileIdeaInput) { i.Content.BudgetPLN = -1 }, func(i *MobileIdeaInput) { i.Key = "has/slash" }, func(i *MobileIdeaInput) { i.Content.Audience = "" }} {
		i := mobileFixture()
		change(&i)
		if i.Validate() {
			t.Fatal("invalid idea accepted", i)
		}
	}
}
