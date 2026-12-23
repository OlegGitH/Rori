package state

import (
	rp "github.com/OlegGitH/Rori/internal/runtimeprotocol"
	"testing"
)

func TestRuntimeFallbackValidationAndCompatibility(t *testing.T) {
	valid := RuntimeFallbackInput{TargetWorkerID: "target", Key: "save-one", Hours: 1, MaxTransfers: 3}
	if !valid.Validate() {
		t.Fatal("valid input rejected")
	}
	for _, change := range []func(*RuntimeFallbackInput){func(i *RuntimeFallbackInput) { i.Hours = 8 }, func(i *RuntimeFallbackInput) { i.MaxTransfers = 0 }, func(i *RuntimeFallbackInput) { i.Key = "" }, func(i *RuntimeFallbackInput) { i.BaseVersion = -1 }} {
		in := valid
		change(&in)
		if in.Validate() {
			t.Fatal("invalid policy accepted")
		}
	}
	source := rp.Worker{ID: "one", AgentID: "a", Runtime: "codex", ProjectID: "p", HostRef: "host", WorkspaceRef: "workspace"}
	target := rp.Worker{ID: "two", AgentID: "b", Runtime: "claude", Model: "claude-opus-5-5", ProjectID: "p", HostRef: "host", WorkspaceRef: "workspace"}
	if !fallbackCompatible(source, target) {
		t.Fatal("compatible worker rejected")
	}
	for name, change := range map[string]func(*rp.Worker){"host": func(w *rp.Worker) { w.HostRef = "another-host" }, "legacy": func(w *rp.Worker) { w.HostRef = "" }, "workspace": func(w *rp.Worker) { w.WorkspaceRef = "another-workspace" }, "project": func(w *rp.Worker) { w.ProjectID = "other" }, "model": func(w *rp.Worker) { w.Model = "" }, "runtime": func(w *rp.Worker) { w.Runtime = "codex" }} {
		t.Run(name, func(t *testing.T) {
			w := target
			change(&w)
			if fallbackCompatible(source, w) {
				t.Fatal("unsafe pairing accepted")
			}
		})
	}
}
