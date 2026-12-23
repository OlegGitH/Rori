package state

import "testing"

func TestIntegrationSecurityFindingsOptionalKinds(t *testing.T) {
	_, app, ctx, other, _, _ := alienIntegration(t)
	for _, in := range []FindingInput{
		{Kind: "threat", Rule: "test-login", Severity: "medium", Title: "Login fixture", Fingerprint: ID()},
		{Kind: "swarm", Rule: "test-loop", Severity: "high", Title: "Loop fixture", Fingerprint: ID()},
	} {
		if _, err := app.RecordFinding(ctx, in); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := app.RecordFinding(other, FindingInput{Kind: "threat", Rule: "foreign", Severity: "critical", Title: "Other organization", Fingerprint: ID()}); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name   string
		filter FindingFilter
		want   int
	}{
		{"omitted kinds", FindingFilter{Status: "open"}, 2},
		{"empty kinds", FindingFilter{Kinds: []string{}, Status: "open"}, 2},
		{"explicit kind", FindingFilter{Kinds: []string{"swarm"}, Status: "open"}, 1},
		{"unmatched kind", FindingFilter{Kinds: []string{"unknown"}}, 0},
		{"bounded result", FindingFilter{Limit: 1}, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rows, err := app.Findings(ctx, tc.filter)
			if err != nil || len(rows) != tc.want {
				t.Fatalf("want %d findings, got %d: %v", tc.want, len(rows), err)
			}
			for _, row := range rows {
				if row.Rule == "foreign" {
					t.Fatal("findings crossed the organization boundary")
				}
			}
		})
	}
	rows, err := app.Findings(ctx, FindingFilter{Kinds: []string{"threat"}})
	if err != nil || len(rows) != 1 {
		t.Fatal(rows, err)
	}
	if _, err = app.UpdateFindingStatus(ctx, rows[0].ID, "resolved"); err != nil {
		t.Fatal(err)
	}
	remaining, err := app.Findings(ctx, FindingFilter{Status: "open"})
	if err != nil || len(remaining) != 1 || remaining[0].Kind != "swarm" {
		t.Fatal("status filter did not retain the open finding", remaining, err)
	}
	foreign, err := app.Findings(other, FindingFilter{})
	if err != nil || len(foreign) != 1 || foreign[0].Rule != "foreign" {
		t.Fatal("other organization did not retain its own finding", foreign, err)
	}
}
