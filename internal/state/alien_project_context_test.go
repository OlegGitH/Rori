package state

import (
	"errors"
	"strings"
	"testing"
)

func TestValidateAlienProjectContext(t *testing.T) {
	valid := AlienProjectContextInput{AlienProjectContent: AlienProjectContent{Goal: "Deliver Radar", Rules: "No deployment; verify sources", References: []string{"docs/radar.md"}}, Key: "v1"}
	if err := ValidateAlienProjectContext(valid); err != nil {
		t.Fatal(err)
	}
	for name, change := range map[string]func(*AlienProjectContextInput){"goal": func(v *AlienProjectContextInput) { v.Goal = " " }, "rules": func(v *AlienProjectContextInput) { v.Rules = "" }, "version": func(v *AlienProjectContextInput) { v.BaseVersion = -1 }, "key": func(v *AlienProjectContextInput) { v.Key = "" }, "bounded": func(v *AlienProjectContextInput) { v.Setup = strings.Repeat("x", 12001) }, "references": func(v *AlienProjectContextInput) { v.References = []string{" "} }} {
		t.Run(name, func(t *testing.T) {
			v := valid
			change(&v)
			if !errors.Is(ValidateAlienProjectContext(v), ErrInvalid) {
				t.Fatal("accepted invalid input")
			}
		})
	}
}
