package state

import (
	"errors"
	"math"
	"strings"
	"testing"
)

func flyTestInput() FlyWorkspaceInput {
	return FlyWorkspaceInput{Key: "stable-delivery", Ideas: []FlyIdea{{ID: "custom-idea", Title: "Persist this project idea", ShortDescription: "A project draft, not a successful experiment.", Status: "Researching", Phase: "Learn", X: 30, Y: 40, ImpactScore: 70, Tags: []string{"research"}, Dependencies: []string{}}}}
}
func TestFlyWorkspaceValidation(t *testing.T) {
	if err := ValidateFlyWorkspace(flyTestInput()); err != nil {
		t.Fatal(err)
	}
	empty := flyTestInput()
	empty.Ideas = []FlyIdea{}
	if err := ValidateFlyWorkspace(empty); err != nil {
		t.Fatal("intentional empty workspace rejected", err)
	}
	cases := map[string]func(*FlyWorkspaceInput){"missing key": func(i *FlyWorkspaceInput) { i.Key = "" }, "negative base": func(i *FlyWorkspaceInput) { i.BaseVersion = -1 }, "null collection": func(i *FlyWorkspaceInput) { i.Ideas = nil }, "duplicate": func(i *FlyWorkspaceInput) { i.Ideas = append(i.Ideas, i.Ideas[0]) }, "unsafe ID": func(i *FlyWorkspaceInput) { i.Ideas[0].ID = "../other" }, "oversized title": func(i *FlyWorkspaceInput) { i.Ideas[0].Title = strings.Repeat("a", 241) }, "status": func(i *FlyWorkspaceInput) { i.Ideas[0].Status = "executed by AI" }, "phase": func(i *FlyWorkspaceInput) { i.Ideas[0].Phase = "Unknown" }, "score": func(i *FlyWorkspaceInput) { i.Ideas[0].ImpactScore = 101 }, "NaN": func(i *FlyWorkspaceInput) { i.Ideas[0].Priority = math.NaN() }, "NUL": func(i *FlyWorkspaceInput) { i.Ideas[0].Notes = "bad\x00text" }, "dependency": func(i *FlyWorkspaceInput) { i.Ideas[0].Dependencies = []string{strings.Repeat("x", 201)} }, "payload": func(i *FlyWorkspaceInput) {
		for n := 0; n < 1000; n++ {
			j := i.Ideas[0]
			j.ID = ID()
			j.Notes = strings.Repeat("x", 1000)
			i.Ideas = append(i.Ideas, j)
		}
	}}
	for name, change := range cases {
		t.Run(name, func(t *testing.T) {
			input := flyTestInput()
			change(&input)
			if !errors.Is(ValidateFlyWorkspace(input), ErrInvalid) {
				t.Fatal("invalid workspace accepted")
			}
		})
	}
}
