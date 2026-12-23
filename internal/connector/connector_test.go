package connector

import (
	"context"
	"encoding/json"
	rp "github.com/OlegGitH/Rori/internal/runtimeprotocol"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func fixtureConfig(t *testing.T, kind string) Config {
	t.Helper()
	dir := t.TempDir()
	token := filepath.Join(dir, "token")
	if err := os.WriteFile(token, []byte("jv_alien_fixture"), 0600); err != nil {
		t.Fatal(err)
	}
	workspace := filepath.Join(dir, "workspace")
	if err := os.Mkdir(workspace, 0700); err != nil {
		t.Fatal(err)
	}
	return Config{ID: NewID(), Server: "http://127.0.0.1:8080", Runtime: kind, AccountRef: "test-account-" + NewID(), Workspace: workspace, TokenFile: token, StateDir: filepath.Join(dir, "state"), Mode: "read-only", Hours: 1, MaxTasks: 3, MaxChunks: 3, ChunkMinutes: 1, Resume: true}
}
func TestFallbackFailureClassificationDoesNotRouteAuthenticationErrors(t *testing.T) {
	for _, message := range []string{"usage_limit_reached", "rate_limit_exceeded", "rate_limit_error", "RESOURCE_EXHAUSTED"} {
		if ClassifyFailure(message) != "quota" {
			t.Fatal("missed usage limit", message)
		}
	}
	if ClassifyFailure("401 authentication failure; quota status unavailable") != "sign_in" {
		t.Fatal("authentication failure became an automatic quota fallback")
	}
	if ClassifyFailure("refusal: action not permitted") != "client_error" {
		t.Fatal("refusal triggered fallback")
	}
}
func TestChildEnvironmentNeverPassesCredentials(t *testing.T) {
	env := ChildEnvironment([]string{"HOME=/safe", "PATH=/bin", "OPENAI_API_KEY=secret", "ANTHROPIC_API_KEY=secret", "GEMINI_API_KEY=secret", "GOOGLE_API_KEY=secret", "RORI_ALIEN_TOKEN=secret", "CLAUDE_CODE_OAUTH_TOKEN=secret", "CODEX_ACCESS_TOKEN=secret", "HTTP_PROXY=https://secret", "NODE_OPTIONS=--require=/attack"})
	text := strings.Join(env, "\n")
	if strings.Contains(text, "secret") || strings.Contains(text, "NODE_OPTIONS") {
		t.Fatal("credential/override leak")
	}
	if !strings.Contains(text, "HOME=/safe") {
		t.Fatal("native sign-in home not retained")
	}
}
func TestAdapterPoliciesAndResume(t *testing.T) {
	for _, kind := range []string{"codex", "claude", "gemini"} {
		t.Run(kind, func(t *testing.T) {
			c := fixtureConfig(t, kind)
			w := rp.Worker{AllowedMode: "workspace-write", PolicyVersion: 2}
			previous := &rp.Manifest{Runtime: kind, SessionID: "session-one", WorkspaceRef: Digest(c.Workspace), Mode: "read-only", PolicyVersion: 2}
			spec, err := BuildCommand(c, w, previous, "private prompt")
			if err != nil {
				t.Fatal(err)
			}
			args := strings.Join(spec.Args, " ")
			for _, bad := range []string{"--yolo", "--dangerously-skip-permissions", "danger-full-access", "bypassPermissions"} {
				if strings.Contains(args, bad) {
					t.Fatal("permission bypass", args)
				}
			}
			if !strings.Contains(args, "session-one") {
				t.Fatal("valid resume omitted", args)
			}
			previous.PolicyVersion = 1
			spec, err = BuildCommand(c, w, previous, "prompt")
			if err != nil {
				t.Fatal(err)
			}
			if strings.Contains(strings.Join(spec.Args, " "), "session-one") {
				t.Fatal("old authority session reused")
			}
			c.Mode = "workspace-write"
			w.AllowedMode = "read-only"
			spec, err = BuildCommand(c, w, nil, "prompt")
			if err != nil {
				t.Fatal(err)
			}
			args = strings.Join(spec.Args, " ")
			if kind == "codex" && !strings.Contains(args, "--sandbox read-only") {
				t.Fatal("remote grant expanded local scope")
			}
			if kind == "claude" && strings.Contains(args, "Edit,Write") {
				t.Fatal("edit tools exposed without grant")
			}
			if kind == "gemini" {
				data, e := os.ReadFile(filepath.Join(c.StateDir, "gemini-managed-settings.json"))
				if e != nil {
					t.Fatal(e)
				}
				if !strings.Contains(string(data), "oauth-personal") || !strings.Contains(string(data), "ignoreLocalEnv") || strings.Contains(string(data), "run_shell_command") {
					t.Fatal("Gemini auth/tool policy invalid")
				}
			}
		})
	}
}
func TestStructuredEventsAndMalformedReports(t *testing.T) {
	fixtures := map[string][]string{
		"codex":  {`{"type":"thread.started","thread_id":"session-one"}`, `{"type":"item.completed","item":{"type":"agent_message","text":"answer"}}`, `{"type":"turn.completed","usage":{"input_tokens":9,"output_tokens":3}}`},
		"claude": {`{"type":"system","session_id":"session-one"}`, `{"type":"result","result":"answer","usage":{"input_tokens":9,"output_tokens":3}}`},
		"gemini": {`{"type":"init","session_id":"session-one"}`, `{"type":"message","role":"assistant","delta":true,"content":"answer"}`, `{"type":"result","status":"success","stats":{"total_tokens":12}}`},
	}
	for kind, events := range fixtures {
		var out Snapshot
		for _, event := range events {
			parseEvent(kind, []byte(event), &out)
		}
		if out.SessionID != "session-one" || out.Text != "answer" || out.Tokens == nil || *out.Tokens != 12 {
			t.Fatal(kind, out)
		}
	}
	valid := `{"status":"completed","summary":"Observed4","next_steps":"","tests":["not run"],"artifacts":[]}`
	if _, err := DecodeReport(valid); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{`not JSON`, valid + ` {}`, `{"status":"completed","summary":"","next_steps":""}`, `{"status":"checkpoint","summary":"partial"}`, `{"status":"completed","summary":"x","authority":"admin"}`} {
		if _, err := DecodeReport(bad); err == nil {
			t.Fatal("invalid report accepted", bad)
		}
	}
}
func TestClientRejectsRedirectsOwnerRoutesAndSecretErrors(t *testing.T) {
	var leaked bool
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		leaked = r.Header.Get("Authorization") != ""
		w.WriteHeader(200)
	}))
	defer target.Close()
	source := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, target.URL, 302) }))
	defer source.Close()
	c, err := NewClient(source.URL, "jv_alien_hidden")
	if err != nil {
		t.Fatal(err)
	}
	if err = c.Call(t.Context(), "GET", "/v1/alien/me", nil, nil); err == nil {
		t.Fatal("followed redirect")
	}
	if leaked {
		t.Fatal("bearer forwarded")
	}
	if err = c.Call(t.Context(), "GET", "/v1/vault/credentials", nil, nil); err == nil {
		t.Fatal("owner route allowed")
	}
	for _, origin := range []string{"http://remote.invalid", "https://name:password@remote.invalid", "https://remote.invalid?token=x"} {
		if _, err = NewClient(origin, "token"); err == nil {
			t.Fatal("unsafe origin", origin)
		}
	}
}
func TestPrivateStateAndLockRecovery(t *testing.T) {
	c := fixtureConfig(t, "codex")
	if err := c.Validate(); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadToken(c.TokenFile); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(c.StateDir, "state.json")
	if err := PrivateJSON(path, map[string]string{"next": "step-two"}); err != nil {
		t.Fatal(err)
	}
	stat, _ := os.Stat(path)
	if stat.Mode().Perm() != 0600 {
		t.Fatal("checkpoint not private")
	}
	lock := filepath.Join(c.Workspace, "lock")
	unlock, err := lockFile(lock)
	if err != nil {
		t.Fatal(err)
	}
	if duplicate, e := lockFile(lock); e == nil {
		duplicate()
		t.Fatal("workspace lock bypass")
	}
	unlock()
	if release, e := lockFile(lock); e != nil {
		t.Fatal(e)
	} else {
		release()
	}
}
func TestProcessCancellationStopsChildAndBoundsOutput(t *testing.T) {
	if os.Getenv("RORI_CONNECTOR_HELPER") == "1" {
		time.Sleep(20 * time.Second)
		return
	}
	ctx, cancel := context.WithCancel(t.Context())
	cmd := CommandSpec{Name: os.Args[0], Args: []string{"-test.run=TestProcessCancellationStopsChildAndBoundsOutput"}, Env: append(ChildEnvironment(os.Environ()), "RORI_CONNECTOR_HELPER=1"), Dir: t.TempDir()}
	running, err := (ProcessRunner{}).Start(ctx, cmd)
	if err != nil {
		t.Fatal(err)
	}
	cancel()
	select {
	case <-running.Done():
	case <-time.After(6 * time.Second):
		t.Fatal("child survived cancellation")
	}
	p := &process{}
	if err = p.read("codex", strings.NewReader(strings.Repeat("x", 1024*1024+1))); err == nil {
		t.Fatal("unbounded JSONL record accepted")
	}
}
func TestContextRetainsRulesAndDoesNotInjectLease(t *testing.T) {
	claim := rp.Claim{Task: rp.Task{ID: "task", Title: "fixture", Context: json.RawMessage(`{"rules":"No deployment"}`)}, Lease: "hidden-supervisor-lease"}
	prompt, err := BuildPrompt(claim, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(prompt, "No deployment") || strings.Contains(prompt, "hidden-supervisor-lease") {
		t.Fatal("context/credential boundary")
	}
	if ClassifyFailure("RESOURCE_EXHAUSTED") != "quota" || ClassifyFailure("401 unauthorized") != "sign_in" {
		t.Fatal("wait classification")
	}
}

func TestContextDoesNotTreatHistoricalProjectTranscriptsAsMandatoryRules(t *testing.T) {
	project := map[string]any{"current": map[string]any{"version": 4, "content": map[string]string{"rules": "No deployment"}}, "recent": []map[string]any{{"entry_id": "source-one", "task_id": "old-task", "ref": "ALT-OLD", "payload": map[string]string{"summary": strings.Repeat("history", 30000)}}}, "trust": "unverified historical reports"}
	raw, _ := json.Marshal(project)
	prompt, err := BuildPrompt(rp.Claim{Task: rp.Task{ID: "current-task"}, ProjectContext: raw}, nil)
	if err != nil || len(prompt) > contextLimit || !strings.Contains(prompt, "No deployment") || !strings.Contains(prompt, "source-one") {
		t.Fatal("historical context displaced mandatory rules", err)
	}
}
