package recovery

import (
	"github.com/jackc/pgx/v5"
	"strings"
	"testing"
	"time"
)

func fixture() Snapshot {
	now := time.Date(2026, 10, 22, 12, 0, 0, 0, time.UTC)
	s := Snapshot{Version: SnapshotVersion, Database: "source", SchemaVersion: 41, ApplicationRoleSafe: true, EventWatermark: &now, Tables: map[string]Table{}}
	for _, name := range []string{"organizations", "projects", "runs", "jobs", "results", "events", "artifacts", "decisions", "provider_credentials"} {
		s.Tables[tableKey(name)] = Table{Rows: 2, Private: name != "organizations", RLSEnabled: true, ForcedRLS: true, Kind: "r", PolicyHash: strings.Repeat("a", 64)}
	}
	return s
}

func TestRestoreValidationRequiresEvidenceAndExactIsolation(t *testing.T) {
	for _, test := range []struct {
		name   string
		mutate func(*Snapshot)
	}{
		{"changed schema", func(s *Snapshot) { s.SchemaVersion++ }},
		{"unsafe application role", func(s *Snapshot) { s.ApplicationRoleSafe = false }},
		{"missing records", func(s *Snapshot) { v := s.Tables[tableKey("projects")]; v.Rows--; s.Tables[tableKey("projects")] = v }},
		{"missing RLS", func(s *Snapshot) {
			v := s.Tables[tableKey("runs")]
			v.ForcedRLS = false
			s.Tables[tableKey("runs")] = v
		}},
		{"unscoped rows", func(s *Snapshot) { v := s.Tables[tableKey("jobs")]; v.Unscoped = 1; s.Tables[tableKey("jobs")] = v }},
		{"missing table", func(s *Snapshot) { delete(s.Tables, tableKey("events")) }},
		{"watermark loss", func(s *Snapshot) { old := s.EventWatermark.Add(-time.Second); s.EventWatermark = &old }},
	} {
		t.Run(test.name, func(t *testing.T) {
			b, r := fixture(), fixture()
			r.Database = "rori_restore_fixture"
			test.mutate(&r)
			if Validate(b, r, r.Database) == nil {
				t.Fatal("false recovery pass")
			}
		})
	}
	b, r := fixture(), fixture()
	r.Database = "rori_restore_fixture"
	if err := Validate(b, r, r.Database); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"paro", "jarvis", "", "rori_restore_"} {
		r.Database = name
		if Validate(b, r, name) == nil {
			t.Fatal("unapproved restore target", name)
		}
	}
	delete(b.Tables, tableKey("decisions"))
	delete(r.Tables, tableKey("decisions"))
	r.Database = "rori_restore_fixture"
	if Validate(b, r, r.Database) == nil {
		t.Fatal("incomplete baseline accepted")
	}
}

func tableKey(name string) string { return pgx.Identifier{"public", name}.Sanitize() }

func TestRecoverySecurityInventoryCannotBeDowngraded(t *testing.T) {
	cases := []struct {
		name   string
		change func(*Snapshot)
	}{
		{"old baseline", func(s *Snapshot) { s.Version = 1 }},
		{"missing policy digest", func(s *Snapshot) { v := s.Tables[tableKey("runs")]; v.PolicyHash = ""; s.Tables[tableKey("runs")] = v }},
		{"same flags different policy", func(s *Snapshot) {
			v := s.Tables[tableKey("runs")]
			v.PolicyHash = strings.Repeat("b", 64)
			s.Tables[tableKey("runs")] = v
		}},
		{"disabled RLS", func(s *Snapshot) {
			v := s.Tables[tableKey("runs")]
			v.RLSEnabled = false
			s.Tables[tableKey("runs")] = v
		}},
		{"relation kind changed", func(s *Snapshot) { v := s.Tables[tableKey("runs")]; v.Kind = "p"; s.Tables[tableKey("runs")] = v }},
		{"partition detached", func(s *Snapshot) { v := s.Tables[tableKey("runs")]; v.Partition = true; s.Tables[tableKey("runs")] = v }},
		{"parent changed", func(s *Snapshot) {
			v := s.Tables[tableKey("runs")]
			v.Parents = []string{tableKey("jobs")}
			s.Tables[tableKey("runs")] = v
		}},
		{"partition bound changed", func(s *Snapshot) {
			v := s.Tables[tableKey("runs")]
			v.PartitionBound = "FOR VALUES FROM (0) TO (10)"
			s.Tables[tableKey("runs")] = v
		}},
		{"extra non-public table", func(s *Snapshot) { s.Tables[`"private"."news"`] = s.Tables[tableKey("runs")] }},
		{"unscoped baseline", func(s *Snapshot) { v := s.Tables[tableKey("jobs")]; v.Unscoped = 1; s.Tables[tableKey("jobs")] = v }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			baseline, restored := fixture(), fixture()
			restored.Database = "rori_restore_fixture"
			tc.change(&restored)
			if Validate(baseline, restored, restored.Database) == nil {
				t.Fatal("unsafe recovery inventory accepted")
			}
		})
	}
	t.Run("old source baseline cannot be upgraded implicitly", func(t *testing.T) {
		b, r := fixture(), fixture()
		b.Version = 1
		r.Database = "rori_restore_fixture"
		if Validate(b, r, r.Database) == nil {
			t.Fatal("old baseline accepted")
		}
	})
	t.Run("source role must also be safe", func(t *testing.T) {
		b, r := fixture(), fixture()
		b.ApplicationRoleSafe = false
		r.Database = "rori_restore_fixture"
		if Validate(b, r, r.Database) == nil {
			t.Fatal("unsafe source accepted")
		}
	})
}

func TestMembershipRLSExemptionIsSchemaSpecific(t *testing.T) {
	b, r := fixture(), fixture()
	r.Database = "rori_restore_fixture"
	global := b.Tables[tableKey("runs")]
	global.ForcedRLS = false
	global.RLSEnabled = false
	b.Tables[tableKey("organization_memberships")] = global
	r.Tables[tableKey("organization_memberships")] = global
	if err := Validate(b, r, r.Database); err != nil {
		t.Fatal(err)
	}
	b.Tables[`"other"."organization_memberships"`] = global
	r.Tables[`"other"."organization_memberships"`] = global
	if Validate(b, r, r.Database) == nil {
		t.Fatal("global exemption leaked to another schema")
	}
}

func TestFailedSignInsRestoreWithoutTenantPolicy(t *testing.T) {
	b, r := fixture(), fixture()
	r.Database = "rori_restore_fixture"
	failures := b.Tables[tableKey("runs")]
	failures.ForcedRLS, failures.RLSEnabled, failures.Unscoped = false, false, 3
	b.Tables[tableKey("auth_failures")] = failures
	r.Tables[tableKey("auth_failures")] = failures
	if err := Validate(b, r, r.Database); err != nil {
		t.Fatal("failed sign-ins from unknown tokens must restore:", err)
	}
	// Memberships are shared, but a membership without an organization is not.
	members := failures
	b.Tables[tableKey("organization_memberships")] = members
	r.Tables[tableKey("organization_memberships")] = members
	if Validate(b, r, r.Database) == nil {
		t.Fatal("a membership without an organization was accepted")
	}
}

func TestParentInventoryComparesEveryParent(t *testing.T) {
	if !equalParents(nil, []string{}) || !equalParents([]string{"a", "b"}, []string{"a", "b"}) || equalParents([]string{"a", "b"}, []string{"a", "c"}) || equalParents([]string{"a"}, nil) {
		t.Fatal("incorrect parent comparison")
	}
}
