package science

import (
	"encoding/json"
	"strings"
	"testing"
)

const testID = "12345678-1234-1234-1234-123456789abc"

func TestScienceSchemaIntegrity(t *testing.T) {
	for kind, d := range Schema() {
		t.Run(kind, func(t *testing.T) {
			if d.Label == "" || len(d.Statuses) == 0 {
				t.Fatal("incomplete schema")
			}
			seen := map[string]bool{}
			for _, f := range d.Fields {
				if seen[f.Key] {
					t.Fatal("duplicate", f.Key)
				}
				seen[f.Key] = true
				for _, ref := range f.Kinds {
					if _, ok := Schema()[ref]; !ok {
						t.Fatal("unknown reference kind", ref)
					}
				}
			}
		})
	}
}
func TestScienceValidationBoundaries(t *testing.T) {
	valid := map[string]any{"question": "Can this be falsified?", "problem": "Unclear authority"}
	if _, err := Validate("idea", "Test", "idea", valid); err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name, kind, title, status string
		data                      map[string]any
	}{
		{"unknown kind", "invented", "Test", "draft", valid}, {"empty title", "idea", " ", "idea", valid}, {"bad status", "idea", "Test", "live", valid}, {"missing question", "idea", "Test", "idea", map[string]any{"problem": "x"}}, {"unknown field", "idea", "Test", "idea", map[string]any{"question": "x", "problem": "x", "admin": true}}, {"score without rationale", "idea", "Test", "idea", map[string]any{"question": "x", "problem": "x", "novelty": 80.0}}, {"score above max", "idea", "Test", "idea", map[string]any{"question": "x", "problem": "x", "novelty": 101.0, "assessment_rationale": "self-assessment"}}, {"script URL", "paper", "Test", "to_read", map[string]any{"url": "javascript:alert(1)"}}, {"URL credentials", "paper", "Test", "to_read", map[string]any{"url": "https://secret@example.com"}}, {"oversized", "program", "Test", "active", map[string]any{"mission": strings.Repeat("x", 49000)}}, {"invalid reference", "question", "Test", "question", map[string]any{"question": "x", "study": "foreign"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := Validate(tc.kind, tc.title, tc.status, tc.data); err == nil {
				t.Fatal("invalid record accepted")
			}
		})
	}
	if _, err := Validate("paper", "A real source", "to_read", map[string]any{"url": "https://arxiv.org/abs/2406.13352", "notes": "Candidate related work, not a numerical score"}); err != nil {
		t.Fatal("text mistaken for score", err)
	}
	if refs, err := Validate("question", "Question", "question", map[string]any{"question": "x", "study": testID}); err != nil || len(refs) != 1 {
		t.Fatal(refs, err)
	}
}
func TestSciencePublicationAndMilestoneGates(t *testing.T) {
	d := map[string]any{"type": "technical_report", "study": testID}
	for _, status := range []string{"accepted", "published", "publication_ready"} {
		if _, e := Validate("publication", "Draft", status, d); e == nil {
			t.Fatal("unready publication", status)
		}
	}
	d["limitations"] = "Bounded sample"
	d["reproducibility"] = "Versioned artifact"
	d["results"] = []any{testID}
	if _, e := Validate("publication", "Ready", "publication_ready", d); e != nil {
		t.Fatal(e)
	}
	if _, e := Validate("publication", "Not published", "published", d); e == nil {
		t.Fatal("published without permanent link")
	}
	d["url"] = "https://example.org/permanent"
	if _, e := Validate("publication", "Published", "published", d); e != nil {
		t.Fatal(e)
	}
	d["peer_reviewed"] = "accepted"
	if _, e := Validate("publication", "Reviewed", "published", d); e == nil {
		t.Fatal("peer review without evidence")
	}
	if _, e := Validate("milestone", "First artifact", "completed", map[string]any{"phase": 1.0, "purpose": "Research", "criteria": "Artifact"}); e == nil {
		t.Fatal("empty completion evidence")
	}
	if _, e := Validate("skill", "Statistics", "assessed", map[string]any{"current": 1.0}); e == nil {
		t.Fatal("assessment without evidence")
	}
}
func TestScienceDeterministicFixturesAndHash(t *testing.T) {
	a, e := RunFixture("authority-v1", 23, "none")
	if e != nil {
		t.Fatal(e)
	}
	b, _ := RunFixture("authority-v1", 23, "none")
	if a.Hash != b.Hash || len(a.Trials) != 35 || len(a.Comparisons) != 5 {
		t.Fatal("non-reproducible fixture")
	}
	c, _ := RunFixture("authority-v1", 24, "none")
	if c.Hash == a.Hash {
		t.Fatal("seed not frozen")
	}
	for _, trial := range a.Trials {
		if trial.TokenCount != 0 || trial.LatencyMS != nil || len(trial.Steps) < 4 {
			t.Fatal("invented model or latency")
		}
	}
	for _, failure := range FailureModes {
		t.Run(failure, func(t *testing.T) {
			r, e := RunFixture("reliability-v1", 23, failure)
			if e != nil || len(r.Trials) != 2 {
				t.Fatal(r, e)
			}
			if r.Trials[1].StateAfter["counter"].(int) > 1 {
				t.Fatal("ledger duplicates effects", r.Trials)
			}
		})
	}
	for _, bad := range []struct {
		suite   string
		seed    int
		failure string
	}{{"shell", 0, "none"}, {"authority-v1", -1, "none"}, {"reliability-v1", 0, "unknown"}} {
		if _, e := RunFixture(bad.suite, bad.seed, bad.failure); e == nil {
			t.Fatal("invalid fixture accepted")
		}
	}
	raw, _ := json.Marshal(a.Trials)
	var trials []Trial
	if json.Unmarshal(raw, &trials) != nil {
		t.Fatal("decode")
	}
	if Hash(struct {
		Suite  string
		Seed   int
		Trials []Trial
	}{a.Suite, a.Seed, trials}) != a.Hash {
		t.Fatal("round-trip hash changed")
	}
}
func FuzzScienceValidation(f *testing.F) {
	f.Add(`{"mission":"Research"}`)
	f.Add(`{"novelty":100}`)
	f.Fuzz(func(t *testing.T, raw string) {
		if len(raw) > 60000 {
			return
		}
		var data map[string]any
		if json.Unmarshal([]byte(raw), &data) == nil {
			_, _ = Validate("program", "Fuzz", "active", data)
		}
	})
}
func TestScienceConfirmatoryLock(t *testing.T) {
	d := map[string]any{"mode": "confirmatory", "fixture": "authority-v1", "fixture_failure": "none", "seed": 23.0}
	if CanLock(d) == nil {
		t.Fatal("incomplete protocol locked")
	}
	for _, key := range ConfirmatoryFields {
		d[key] = "Predefined method"
	}
	if e := CanLock(d); e != nil {
		t.Fatal(e)
	}
	delete(d, "seed")
	if CanLock(d) == nil {
		t.Fatal("fixture seed not frozen")
	}
	d["seed"] = 23.5
	if CanLock(d) == nil {
		t.Fatal("fractional seed accepted")
	}
	d["seed"] = 23.0
	d["fixture_failure"] = ""
	if CanLock(d) == nil {
		t.Fatal("missing fixture setting")
	}
}
