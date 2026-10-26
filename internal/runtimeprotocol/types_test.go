package runtimeprotocol

import (
	"strings"
	"testing"
)

func TestRegistrationAndManifestRejectAuthorityAndUnboundedInputs(t *testing.T) {
	in := Registration{ID: "worker", Runtime: "gemini", Version: "fixture", AccountRef: "account", WorkspaceRef: "workspace", RequestedMode: "read-only", Hours: 7, MaxTasks: 50, MaxChunks: 20, ChunkMinutes: 60, Instance: "instance", AuthState: "ready"}
	if err := in.Validate(); err != nil {
		t.Fatal(err)
	}
	for name, mutate := range map[string]func(*Registration){"unknown runtime": func(v *Registration) { v.Runtime = "arbitrary-program" }, "unbounded hours": func(v *Registration) { v.Hours = 8 }, "missing instance": func(v *Registration) { v.Instance = "" }, "injected account": func(v *Registration) { v.AccountRef = "account/../../admin" }, "excess concurrency work": func(v *Registration) { v.MaxTasks = 51 }, "unsafe mode": func(v *Registration) { v.RequestedMode = "danger-full-access" }} {
		t.Run(name, func(t *testing.T) {
			value := in
			mutate(&value)
			if value.Validate() == nil {
				t.Fatal("invalid registration accepted")
			}
		})
	}
	manifest := Manifest{Schema: 1, Runtime: "codex", WorkerID: "worker", AttemptID: "attempt", WorkspaceRef: "workspace", Mode: "read-only", PolicyVersion: 1, Phase: "progress"}
	if !manifest.Validate() {
		t.Fatal("valid checkpoint rejected")
	}
	manifest.SessionID = "https://provider.invalid?token=secret"
	if manifest.Validate() {
		t.Fatal("session reference accepted a credential URL")
	}
	manifest.SessionID = "session"
	manifest.CompletedSteps = []string{strings.Repeat("x", 1001)}
	if manifest.Validate() {
		t.Fatal("unbounded checkpoint")
	}
}
