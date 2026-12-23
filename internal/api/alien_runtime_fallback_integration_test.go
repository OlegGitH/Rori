package api

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/OlegGitH/Rori/internal/connector"
	"github.com/OlegGitH/Rori/internal/state"
)

type fallbackProcess struct {
	snapshot connector.Snapshot
	done     chan error
}

func (p *fallbackProcess) Snapshot() connector.Snapshot { return p.snapshot }
func (p *fallbackProcess) Done() <-chan error           { return p.done }
func (p *fallbackProcess) Stop()                        {}

type fallbackRunner struct {
	quota  bool
	prompt string
	args   []string
}

func (r *fallbackRunner) Start(_ context.Context, spec connector.CommandSpec) (connector.Running, error) {
	r.prompt = spec.Input
	r.args = spec.Args
	snap := connector.Snapshot{SessionID: "primary-native-session", Text: "Checkpoint: SOURCE_STEP_SAVED", ErrorCode: "quota"}
	if !r.quota {
		snap = connector.Snapshot{SessionID: "standby-native-session", Text: `{"status":"completed","summary":"Continued SOURCE_STEP_SAVED from persisted context","next_steps":"Independent review","tests":["Deterministic provider fixture; no live model or shell tests"],"artifacts":[]}`}
	}
	p := &fallbackProcess{snapshot: snap, done: make(chan error, 1)}
	p.done <- nil
	return p, nil
}

func TestIntegrationRuntimeFallbackSupervisorsThroughAuthenticatedHTTP(t *testing.T) {
	server, owner := integrationServer(t)
	status, project := call(t, server.URL, owner, "POST", "/v1/projects", map[string]string{"title": "Fallback connector HTTP fixture"}, nil)
	if status != 201 {
		t.Fatal(status, project)
	}
	workspace := t.TempDir()
	private := t.TempDir()
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	type connected struct {
		s      *connector.Supervisor
		runner *fallbackRunner
		done   chan error
		agent  string
		token  string
	}
	start := func(kind string, quota bool) connected {
		provider := "openai"
		if kind == "claude" {
			provider = "anthropic"
		}
		status, a := call(t, server.URL, owner, "POST", "/v1/alien-agents", map[string]any{"name": "HTTP fixture " + kind, "provider": provider, "runtime": kind, "project_ids": []string{project["id"].(string)}, "max_concurrency": 1}, nil)
		if status != 201 {
			t.Fatal(status, a)
		}
		agent := a["id"].(string)
		status, token := call(t, server.URL, owner, "POST", "/v1/alien-agents/"+agent+"/tokens", map[string]int{"hours": 1}, nil)
		if status != 201 {
			t.Fatal(status, token)
		}
		client, err := connector.NewClient(server.URL, token["token"].(string))
		if err != nil {
			t.Fatal(err)
		}
		c := connector.Config{ID: state.ID(), Server: server.URL, Runtime: kind, Model: "fixture-" + kind, AccountRef: state.ID(), Workspace: workspace, TokenFile: filepath.Join(private, kind+".token"), StateDir: filepath.Join(private, kind+"-state"), Mode: "read-only", Hours: 1, MaxTasks: 3, MaxChunks: 3, ChunkMinutes: 1, Resume: true}
		if err = os.WriteFile(c.TokenFile, []byte(token["token"].(string)), 0600); err != nil {
			t.Fatal(err)
		}
		runner := &fallbackRunner{quota: quota}
		s := &connector.Supervisor{Config: c, API: client, Runner: runner, Once: true, Interval: 10 * time.Millisecond, Doctor: func(context.Context, string) connector.DoctorResult {
			return connector.DoctorResult{State: "ready", Version: "fixture", Runtime: kind}
		}}
		done := make(chan error, 1)
		go func() { done <- s.Run(ctx) }()
		ready := false
		for i := 0; i < 100; i++ {
			_, raw := callJSON(t, server.URL, owner, "GET", "/v1/alien-runtime-workers", nil)
			for _, v := range raw.([]any) {
				w := v.(map[string]any)
				if w["id"] == c.ID {
					ready = true
				}
			}
			if ready {
				break
			}
			time.Sleep(10 * time.Millisecond)
		}
		if !ready {
			t.Fatal("supervisor did not register")
		}
		status, _ = callJSON(t, server.URL, owner, "POST", "/v1/alien-runtime-workers/"+c.ID+"/resume", nil)
		if status != 204 {
			t.Fatal(status)
		}
		return connected{s, runner, done, agent, token["token"].(string)}
	}
	primary := start("codex", true)
	standby := start("claude", false)
	input := state.RuntimeFallbackInput{TargetWorkerID: standby.s.Config.ID, Enabled: true, Hours: 1, MaxTransfers: 1, Key: state.ID()}
	status, p := call(t, server.URL, owner, "PUT", "/v1/alien-runtime-workers/"+primary.s.Config.ID+"/fallback", input, nil)
	if status != 200 {
		t.Fatal(status, p)
	}
	status, _ = call(t, server.URL, standby.token, "PUT", "/v1/alien-runtime-workers/"+primary.s.Config.ID+"/fallback", input, nil)
	if status != 403 {
		t.Fatal("guest changed fallback", status)
	}
	status, task := call(t, server.URL, owner, "POST", "/v1/alien-tasks", state.AlienTaskInput{AgentID: primary.agent, ProjectID: project["id"].(string), Title: "Continue after quota", Instructions: "Read persisted context; no external effects", Criteria: []string{"Context retained"}, Collaborators: []string{"jarvis", "engineering"}, Key: state.ID()}, nil)
	if status != 201 {
		t.Fatal(status, task)
	}
	select {
	case err := <-primary.done:
		if err != nil {
			t.Fatal(err)
		}
	case <-ctx.Done():
		t.Fatal("primary did not checkpoint")
	}
	store, err := state.Open(ctx, os.Getenv("TEST_DATABASE_URL"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	if err = store.TickRuntimeFallbacks(state.WithOrganization(ctx, state.BootstrapOrganizationID)); err != nil {
		t.Fatal(err)
	}
	select {
	case err = <-standby.done:
		if err != nil {
			t.Fatal(err)
		}
	case <-ctx.Done():
		t.Fatal("standby did not complete")
	}
	if !strings.Contains(standby.runner.prompt, "SOURCE_STEP_SAVED") {
		t.Fatal("standby lost primary context")
	}
	if strings.Contains(strings.Join(standby.runner.args, " "), "primary-native-session") {
		t.Fatal("cross-provider native session replay")
	}
	status, final := call(t, server.URL, owner, "GET", "/v1/alien-tasks/"+task["id"].(string), nil, nil)
	if status != 200 {
		t.Fatal(status, final)
	}
	saved := final["task"].(map[string]any)
	if saved["status"] != "awaiting_review" || saved["agent_id"] != standby.agent {
		t.Fatal("incorrect completion authority", saved)
	}
}
