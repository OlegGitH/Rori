package state

import (
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"
)

func TestValidateWorkingRules(t *testing.T) {
	valid := WorkingRulesInput{WorkingRulesContent: WorkingRulesContent{Rules: "Run checks", BumpVersion: true, VerifyDeployment: true}, Key: "save"}
	if ValidateWorkingRules(valid) != nil {
		t.Fatal("valid rules rejected")
	}
	for name, mutate := range map[string]func(*WorkingRulesInput){
		"negative_revision": func(in *WorkingRulesInput) { in.BaseVersion = -1 },
		"revision_overflow": func(in *WorkingRulesInput) { in.BaseVersion = 1000000 },
		"missing_key":       func(in *WorkingRulesInput) { in.Key = " " },
		"long_key":          func(in *WorkingRulesInput) { in.Key = strings.Repeat("x", 129) },
		"oversize_rules":    func(in *WorkingRulesInput) { in.Rules = strings.Repeat("x", 12001) },
	} {
		t.Run(name, func(t *testing.T) {
			in := valid
			mutate(&in)
			if !errors.Is(ValidateWorkingRules(in), ErrInvalid) {
				t.Fatal("invalid rules accepted")
			}
		})
	}
	// Clearing a policy is an explicit audited revision, not a deletion.
	if ValidateWorkingRules(WorkingRulesInput{Key: "clear", BaseVersion: 1}) != nil {
		t.Fatal("cannot clear standing rules")
	}
}

func TestWorkingContextPreservesLegacyConfigAndAuthority(t *testing.T) {
	original := Config{Executive: "executive", Specialists: map[string]string{"engineering": "engineer", "critic": "critic"}, MaxJobs: 12}
	if got := applyWorkingContext(original, WorkingRules{}, nil); !reflect.DeepEqual(got, original) {
		t.Fatal("unconfigured rules changed legacy prompt")
	}
	rules := WorkingRules{ID: "rule", Version: 2, Content: WorkingRulesContent{Rules: "Never export secrets", BumpVersion: true, VerifyDeployment: true}}
	project := &AlienProjectContext{Version: 3, Content: AlienProjectContent{Goal: "Ship Radar", Rules: "Production deployment prohibited"}}
	got := applyWorkingContext(original, rules, project)
	for _, prompt := range []string{got.Executive, got.Specialists["engineering"], got.Specialists["critic"]} {
		for _, expected := range []string{"revision 2", "semantic version", "already authorized", "An HTTP 200 alone", "stricter project-specific restrictions", "Production deployment prohibited"} {
			if !strings.Contains(prompt, expected) {
				t.Errorf("missing %q", expected)
			}
		}
	}
	if original.Specialists["engineering"] != "engineer" {
		t.Fatal("mutated shared run template")
	}
	if got.MaxJobs != 12 || len(got.Tools) != 0 {
		t.Fatal("rules expanded authority")
	}
	if got.WorkingRules.Version != 2 || got.ProjectContext.Version != 3 {
		t.Fatal("lost frozen provenance")
	}
	raw, _ := json.Marshal(got)
	rules.Content.Rules = "new rules"
	var resumed Config
	if json.Unmarshal(raw, &resumed) != nil || resumed.WorkingRules.Content.Rules != "Never export secrets" {
		t.Fatal("saved config did not retain rules")
	}
}

func TestWorkingRulesIndependentToggles(t *testing.T) {
	for _, tc := range []struct{ bump, deploy bool }{{false, false}, {true, false}, {false, true}, {true, true}} {
		prompt := WorkingRulesInstructions(WorkingRules{Version: 1, Content: WorkingRulesContent{BumpVersion: tc.bump, VerifyDeployment: tc.deploy}})
		if strings.Contains(prompt, "semantic version") != tc.bump || strings.Contains(prompt, "Verify the deployed") != tc.deploy {
			t.Fatal("toggle ignored", tc)
		}
		if !strings.Contains(prompt, "do not grant") {
			t.Fatal("missing authority boundary")
		}
	}
}
