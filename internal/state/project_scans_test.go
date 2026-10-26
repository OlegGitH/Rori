package state

import (
	"errors"
	"math"
	"testing"
)

func testScanConfig() ProjectScanConfig {
	return ProjectScanConfig{Name: "Task watcher", Kind: "tasks", ProjectIDs: []string{"p1"}, IntervalMinutes: 15, LookbackHours: 24, StaleHours: 24, CostThresholdUSD: 10}
}
func TestProjectScanValidation(t *testing.T) {
	for _, tc := range []struct {
		name   string
		change func(*ProjectScanConfig)
	}{
		{"empty targets", func(c *ProjectScanConfig) { c.ProjectIDs = nil }},
		{"duplicate targets", func(c *ProjectScanConfig) { c.ProjectIDs = []string{"p1", "p1"} }},
		{"blank name", func(c *ProjectScanConfig) { c.Name = " " }},
		{"arbitrary execution", func(c *ProjectScanConfig) { c.Kind = "shell" }},
		{"busy loop", func(c *ProjectScanConfig) { c.IntervalMinutes = 0 }},
		{"unbounded history", func(c *ProjectScanConfig) { c.LookbackHours = 721 }},
		{"invalid stale time", func(c *ProjectScanConfig) { c.StaleHours = 0 }},
		{"NaN cost", func(c *ProjectScanConfig) { c.CostThresholdUSD = math.NaN() }},
		{"infinite cost", func(c *ProjectScanConfig) { c.CostThresholdUSD = math.Inf(1) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := testScanConfig()
			tc.change(&c)
			if err := ValidateProjectScanConfig(c); !errors.Is(err, ErrInvalid) {
				t.Fatalf("%v", err)
			}
		})
	}
	for _, kind := range []string{"tasks", "spend", "security"} {
		c := testScanConfig()
		c.Kind = kind
		if err := ValidateProjectScanConfig(c); err != nil {
			t.Fatal(err)
		}
	}
}
