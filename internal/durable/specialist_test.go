package durable

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/OlegGitH/Rori/internal/agents"
	"github.com/OlegGitH/Rori/internal/domain"
	"github.com/OlegGitH/Rori/internal/model"
	"github.com/OlegGitH/Rori/internal/state"
)

func completed(output ...json.RawMessage) state.Generation {
	return state.Generation{Status: "completed", Response: &model.Response{Status: "completed", Output: output}}
}

func TestSpecialistStepNamesAreStableAndOrdered(t *testing.T) {
	job := "tool/00/01/work"
	if got := turnStep(job, 3, 0); got != "tool/00/01/work/t03" {
		t.Fatal(got)
	}
	if got := turnStep(job, 3, 2); got != "tool/00/01/work/t03v2" {
		t.Fatal(got)
	}
	if got := checkpointStep(job, 4, 1); got != "tool/00/01/work/k04v1" {
		t.Fatal(got)
	}
	if got := callStep(turnStep(job, 3, 1), 5); got != "tool/00/01/work/t03v1/call05" {
		t.Fatal(got)
	}
	if got := deviceActionKey("run", "s"); got != "jarvis/run/s" {
		t.Fatal(got)
	}
}

// A turn retried after a limit failure is replaced by its newest completed
// variant; a checkpoint at turn c covers every turn before c.
func TestTranscriptSelectsEffectiveTurnsAndLatestCheckpoint(t *testing.T) {
	job := "j"
	transcript := state.JobTranscript{Generations: map[string]state.Generation{
		turnStep(job, 0, 0):       completed(model.AssistantText("first")),
		turnStep(job, 1, 0):       {Status: "failed", Error: limitReasonPrefix + "too large"},
		turnStep(job, 1, 1):       completed(model.AssistantText("retry")),
		checkpointStep(job, 1, 0): completed(model.AssistantText("summary one")),
		checkpointStep(job, 2, 0): {Status: "pending"},
	}}
	if step, _, ok := effectiveTurn(transcript, job, 1); !ok || step != turnStep(job, 1, 1) {
		t.Fatalf("effective turn=%q ok=%v", step, ok)
	}
	if _, _, ok := effectiveTurn(transcript, job, 2); ok {
		t.Fatal("missing turn reported as saved")
	}
	covered, summary, ok := latestCheckpoint(transcript, job, 3)
	if !ok || covered != 1 || summary != "summary one" {
		t.Fatalf("checkpoint=%d %q %v", covered, summary, ok)
	}
	if _, _, ok := latestCheckpoint(transcript, job, 0); ok {
		t.Fatal("checkpoint reported before any turn")
	}
}

// Replay pairs every saved call with its saved result, drops reasoning,
// bounds large outputs, and nudges after a turn without calls.
func TestTurnItemsReplayCallsAndResults(t *testing.T) {
	step := "j/t00"
	g := completed(json.RawMessage(`{"type":"reasoning","encrypted_content":"x"}`), model.FunctionCall("c1", "device_list_files", `{"device_id":"d","path":"."}`, nil), model.FunctionCall("c2", "get_job", `{"id":"JOB-1"}`, nil))
	transcript := state.JobTranscript{ToolOutputs: map[string]string{callStep(step, 0): strings.Repeat("x", maxTranscriptToolOutputBytes+10)}}
	items, err := turnItems(transcript, step, g)
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := model.Items(items)
	if err != nil || len(parsed) != 4 {
		t.Fatalf("items=%s err=%v", items, err)
	}
	if parsed[2].Type != "function_call_output" || parsed[2].CallID != "c1" || !strings.HasSuffix(parsed[2].Output, "the full record is saved]") {
		t.Fatalf("first result=%+v", parsed[2])
	}
	if parsed[3].CallID != "c2" || !strings.Contains(parsed[3].Output, "no result was recorded") {
		t.Fatalf("missing result=%+v", parsed[3])
	}
	items, err = turnItems(state.JobTranscript{}, step, completed(model.AssistantText("thinking aloud")))
	if err != nil || len(items) != 2 || !strings.Contains(string(items[1]), "submit_report") {
		t.Fatalf("nudge items=%s err=%v", items, err)
	}
}

func TestShrinkItemsBoundsTextFields(t *testing.T) {
	long := strings.Repeat("y", 9000)
	items := shrinkItems([]json.RawMessage{model.ToolOutput("c", long), model.AssistantText(long), model.Message("user", "short")}, 1000)
	for _, item := range items[:2] {
		if len(item) > 1200 {
			t.Fatalf("item not shrunk: %d bytes", len(item))
		}
	}
	if string(items[2]) != string(model.Message("user", "short")) {
		t.Fatalf("small item changed: %s", items[2])
	}
}

func TestDeviceInputValidatesEachTool(t *testing.T) {
	valid := map[string]string{
		agents.ToolDeviceInfo:      `{"device_id":"DEV-1"}`,
		agents.ToolDeviceListFiles: `{"device_id":"DEV-1","path":"."}`,
		agents.ToolDeviceReadFile:  `{"device_id":"DEV-1","path":"go.mod","max_bytes":0}`,
		agents.ToolDeviceRun:       `{"device_id":"DEV-1","argv":["go","test","./..."],"cwd":".","justification":"verify the patch"}`,
	}
	for name, arguments := range valid {
		input, justification, err := deviceInput(model.Call{Name: name, Arguments: arguments})
		if err != nil || input.DeviceID != "DEV-1" || input.Action != agents.DeviceActions[name] || !json.Valid(input.Input) {
			t.Fatalf("%s: input=%+v err=%v", name, input, err)
		}
		if (name == agents.ToolDeviceRun) != (justification != "") {
			t.Fatalf("%s justification=%q", name, justification)
		}
	}
	read, _, _ := deviceInput(model.Call{Name: agents.ToolDeviceReadFile, Arguments: valid[agents.ToolDeviceReadFile]})
	if !strings.Contains(string(read.Input), `"max_bytes":32768`) {
		t.Fatalf("default read size: %s", read.Input)
	}
	for name, arguments := range map[string]string{
		agents.ToolDeviceInfo:      `{"device_id":""}`,
		agents.ToolDeviceListFiles: `{"device_id":"DEV-1","path":".","extra":true}`,
		agents.ToolDeviceReadFile:  `{"device_id":"DEV-1","path":"a","max_bytes":70000}`,
		agents.ToolDeviceRun:       `{"device_id":"DEV-1","argv":[],"cwd":".","justification":"x"}`,
	} {
		if _, _, err := deviceInput(model.Call{Name: name, Arguments: arguments}); err == nil {
			t.Fatalf("%s accepted %s", name, arguments)
		}
	}
	if _, _, err := deviceInput(model.Call{Name: agents.ToolDeviceRun, Arguments: `{"device_id":"DEV-1","argv":["ls"],"cwd":".","justification":" "}`}); err == nil {
		t.Fatal("command without justification accepted")
	}
}

// Only a completed device job is an observation; denial and expiry finish the
// call with an explicit outcome; anything else keeps waiting.
func TestAgentActionOutputStates(t *testing.T) {
	now := time.Date(2026, 10, 1, 12, 0, 0, 0, time.UTC)
	recent, old := now.Add(-time.Hour), now.Add(-25*time.Hour)
	for name, test := range map[string]struct {
		action  state.AgentAction
		done    bool
		status  string
		observe bool
	}{
		"device completed": {state.AgentAction{DeviceJob: &state.DeviceJob{ID: "dj", Status: "completed", Output: json.RawMessage(`{"ok":true}`)}}, true, "completed", true},
		"device failed":    {state.AgentAction{DeviceJob: &state.DeviceJob{ID: "dj", Status: "failed", Error: "exit 1"}}, true, "failed", false},
		"device running":   {state.AgentAction{DeviceJob: &state.DeviceJob{ID: "dj", Status: "running"}}, false, "", false},
		"approval pending": {state.AgentAction{ApprovalID: "a", ApprovalStatus: "pending", ApprovalCreatedAt: &recent}, false, "", false},
		"approval expired": {state.AgentAction{ApprovalID: "a", ApprovalStatus: "pending", ApprovalCreatedAt: &old}, true, "expired", false},
		"approval denied":  {state.AgentAction{ApprovalID: "a", ApprovalStatus: "denied", ApprovalCreatedAt: &recent}, true, "denied", false},
		"approved, queued": {state.AgentAction{ApprovalID: "a", ApprovalStatus: "approved", DeviceJob: &state.DeviceJob{ID: "dj", Status: "queued"}}, false, "", false},
		"approved, done":   {state.AgentAction{ApprovalID: "a", ApprovalRef: "APR-1", ApprovalStatus: "approved", DeviceJob: &state.DeviceJob{ID: "dj", Status: "completed"}}, true, "completed", true},
	} {
		t.Run(name, func(t *testing.T) {
			output, done := agentActionOutput("tool", test.action, now)
			if done != test.done {
				t.Fatalf("done=%v output=%v", done, output)
			}
			if done && (output["status"] != test.status || (output["observation"] == true) != test.observe) {
				t.Fatalf("output=%v", output)
			}
		})
	}
}

func TestParseReportAndOnlyTool(t *testing.T) {
	if _, err := parseReport(`{"summary":"ok","findings":[],"evidence":[],"uncertainties":[],"follow_ups":[]}`); err != nil {
		t.Fatal(err)
	}
	if _, err := parseReport(`{"summary":"ok"}`); err == nil {
		t.Fatal("incomplete report accepted")
	}
	tools := agents.SpecialistTools(domain.Research, true)
	if only := onlyTool(tools, agents.SubmitReport); len(only) != 1 || only[0].Name != agents.SubmitReport {
		t.Fatalf("only=%v", only)
	}
}

func TestWithResumableSpecialistsGrantsToolsAndFiltersFallbacks(t *testing.T) {
	base := ConfigWithPolicy("openai::gpt", map[string]string{"research": "perplexity::sonar", "engineering": "anthropic::claude", "critic": "google-gemini::flash"}, "standard", 0, "")
	config := WithResumableSpecialists(base, map[string][]string{
		"jarvis":      {"anthropic::backup", "mistral::small", "not a route::"},
		"engineering": {"anthropic::claude", "openai::gpt", "openai::gpt", "groq::llama"},
		"research":    {"mistral::small"},
	})
	if config.SpecialistTurns != defaultSpecialistTurns || workflowFor(config) != WorkflowNameV3 {
		t.Fatalf("turns=%d", config.SpecialistTurns)
	}
	if len(config.SpecialistTools["research"]) != 0 || len(config.RoleTools["research"]) == 0 {
		t.Fatal("perplexity research route must keep provider search and no function tools")
	}
	names := func(role string) string {
		var list []string
		for _, tool := range config.SpecialistTools[role] {
			list = append(list, tool.Name)
		}
		return strings.Join(list, ",")
	}
	if !strings.Contains(names("engineering"), agents.ToolDeviceRun) || strings.Contains(names("critic"), agents.ToolDeviceRun) || !strings.HasSuffix(names("critic"), agents.SubmitReport) {
		t.Fatalf("engineering=%s critic=%s", names("engineering"), names("critic"))
	}
	if !strings.Contains(config.Specialists["engineering"], "submit_report") || strings.Contains(config.Specialists["engineering"], "You have NO executable tools") {
		t.Fatal("tool instructions were not applied")
	}
	if strings.Join(config.FallbackModels["jarvis"], ",") != "anthropic::backup" || strings.Join(config.FallbackModels["engineering"], ",") != "openai::gpt" || strings.Join(config.FallbackModels["research"], ",") != "mistral::small" {
		t.Fatalf("fallbacks=%v", config.FallbackModels)
	}
	if !strings.Contains(config.Executive, "resume_job") || config.Tools[len(config.Tools)-1].Name != "resume_job" {
		t.Fatal("resume_job was not granted to the executive")
	}
	if base.SpecialistTurns != 0 || len(base.Tools) == len(config.Tools) || !strings.Contains(base.Specialists["engineering"], "You have NO executable tools") {
		t.Fatal("legacy configuration was mutated")
	}
	for _, tool := range config.Tools {
		if tool.Name == "delegate_engineering" && (!strings.Contains(tool.Description, "human approval") || strings.Contains(tool.Description, "No code execution")) {
			t.Fatal("resumable engineering description contradicts granted tools")
		}
	}
	for _, tool := range base.Tools {
		if tool.Name == "delegate_engineering" && !strings.Contains(tool.Description, "No code execution") {
			t.Fatal("legacy tool description changed")
		}
	}
	for _, tool := range ToolCatalog(config) {
		if tool.Name == agents.ToolDeviceRun && (!tool.RequiresApproval || tool.Approvable) {
			t.Fatal("command approval must be mandatory, not a configurable optional gate")
		}
	}
}

func workflowFor(config state.Config) string {
	if config.SpecialistTurns > 0 {
		return WorkflowNameV3
	}
	return WorkflowNameV2
}
