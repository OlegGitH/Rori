package durable

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"sync"
	"testing"

	"github.com/OlegGitH/Rori/internal/model"
	"github.com/OlegGitH/Rori/internal/state"
)

type integrationModel struct {
	mu           sync.Mutex
	managerCalls int
}

func (m *integrationModel) Respond(_ context.Context, request model.Request) (model.Response, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if request.Format != nil {
		return model.Response{ID: state.ID(), Status: "completed", Output: []json.RawMessage{json.RawMessage(`{"type":"message","content":[{"type":"output_text","text":"{\"summary\":\"Reviewed durable work\",\"findings\":[\"Checkpoint preserved\"],\"evidence\":[\"Persisted test record\"],\"uncertainties\":[],\"follow_ups\":[]}"}]}`)}}, nil
	}
	if m.managerCalls == 0 {
		m.managerCalls++
		assignment, _ := json.Marshal(state.Assignment{Objective: "Verify durable generation", Context: "Integration context", SuccessCriteria: []string{"Return a strict report"}})
		search, _ := json.Marshal(map[string]string{"project_id": "", "status": "completed", "query": "durable"})
		decision, _ := json.Marshal(state.DecisionInput{Title: "Durable execution", Recommendation: "Keep checkpoint fencing", Rationale: "It prevents duplicate provider effects", ResultIDs: []string{}, EvidenceIDs: []string{}})
		output := fmt.Sprintf(`[
{"type":"function_call","call_id":"delegate-1","name":"delegate_engineering","arguments":%q},
{"type":"function_call","call_id":"search-1","name":"search_jobs","arguments":%q},
{"type":"function_call","call_id":"decision-1","name":"propose_decision","arguments":%q}
]`, assignment, search, decision)
		var items []json.RawMessage
		_ = json.Unmarshal([]byte(output), &items)
		return model.Response{ID: state.ID(), Status: "completed", Output: items}, nil
	}
	m.managerCalls++
	return model.Response{ID: state.ID(), Status: "completed", Output: []json.RawMessage{json.RawMessage(`{"type":"message","content":[{"type":"output_text","text":"Durable integration completed."}]}`)}}, nil
}

func TestIntegrationActivitiesCheckpointDelegationMemoryAndFinalization(t *testing.T) {
	databaseURL := os.Getenv("TEST_DATABASE_URL")
	if databaseURL == "" {
		t.Skip("TEST_DATABASE_URL is not configured")
	}
	ctx := context.Background()
	if err := state.Migrate(ctx, databaseURL); err != nil {
		t.Fatal(err)
	}
	store, err := state.Open(ctx, databaseURL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	sessionRaw, err := store.CreateSession(ctx, "durable activities")
	if err != nil {
		t.Fatal(err)
	}
	var session struct {
		ID string `json:"id"`
	}
	if err = json.Unmarshal(sessionRaw, &session); err != nil {
		t.Fatal(err)
	}
	config := DefaultConfig("openai::integration")
	run, err := store.Submit(ctx, state.Submit{SessionID: session.ID, Message: "Exercise durable activities", Key: state.ID()}, config)
	if err != nil {
		t.Fatal(err)
	}
	var organizationID string
	if err = store.Pool.QueryRow(ctx, "SELECT organization_id FROM runs WHERE id=$1", run.ID).Scan(&organizationID); err != nil {
		t.Fatal(err)
	}
	input := RunInput{OrganizationID: organizationID, RunID: run.ID}
	client := &integrationModel{}
	activities := &Activities{Store: store, Model: func(_ context.Context, reference string) (model.Client, error) {
		if reference != "openai::integration" {
			return nil, fmt.Errorf("unexpected model %s", reference)
		}
		return client, nil
	}}
	limits, err := activities.PrepareRunV2(ctx, input)
	if err != nil || limits.ManagerRounds != config.ManagerRounds {
		t.Fatalf("limits=%+v err=%v", limits, err)
	}
	manager, err := activities.Manager(ctx, ManagerSpec{OrganizationID: organizationID, RunID: run.ID, Round: 0})
	if err != nil || manager.Final || len(manager.Calls) != 3 {
		t.Fatalf("manager=%+v err=%v", manager, err)
	}
	work, err := activities.Work(ctx, WorkSpec{OrganizationID: organizationID, RunID: run.ID, Round: 0, Index: 0, Role: "engineering"})
	if err != nil || work.JobID == "" || work.ToolError != "" {
		t.Fatalf("work=%+v err=%v", work, err)
	}
	review, err := activities.Work(ctx, WorkSpec{OrganizationID: organizationID, RunID: run.ID, Round: 0, Index: 0, Role: "critic", ParentJobID: work.JobID})
	if err != nil || review.JobID == "" {
		t.Fatalf("review=%+v err=%v", review, err)
	}
	if err = activities.Tool(ctx, ToolSpec{OrganizationID: organizationID, RunID: run.ID, Round: 0, Index: 0, CallID: "delegate-1", JobID: work.JobID, ReviewID: review.JobID}); err != nil {
		t.Fatal(err)
	}
	if err = activities.Tool(ctx, ToolSpec{OrganizationID: organizationID, RunID: run.ID, Round: 0, Index: 1, CallID: "search-1"}); err != nil {
		t.Fatal(err)
	}
	if err = activities.Tool(ctx, ToolSpec{OrganizationID: organizationID, RunID: run.ID, Round: 0, Index: 2, CallID: "decision-1"}); err != nil {
		t.Fatal(err)
	}
	final, err := activities.Manager(ctx, ManagerSpec{OrganizationID: organizationID, RunID: run.ID, Round: 1})
	if err != nil || !final.Final {
		t.Fatalf("final manager=%+v err=%v", final, err)
	}
	if err = activities.Finalize(ctx, FinishSpec{OrganizationID: organizationID, RunID: run.ID, Status: "completed", FinalRound: 1}); err != nil {
		t.Fatal(err)
	}
	saved, err := store.Run(state.WithOrganization(ctx, organizationID), run.ID)
	if err != nil || saved.Status != "completed" || saved.Answer != "Durable integration completed." {
		t.Fatalf("saved run=%+v err=%v", saved, err)
	}
	var results, artifacts, decisions int
	if err = store.Pool.QueryRow(ctx, "SELECT (SELECT count(*) FROM results r JOIN jobs j ON j.id=r.job_id WHERE j.run_id=$1),(SELECT count(*) FROM artifacts WHERE run_id=$1),(SELECT count(*) FROM decisions WHERE run_id=$1)", run.ID).Scan(&results, &artifacts, &decisions); err != nil {
		t.Fatal(err)
	}
	if results != 2 || artifacts < 2 || decisions != 1 {
		t.Fatalf("results=%d artifacts=%d decisions=%d", results, artifacts, decisions)
	}
}
