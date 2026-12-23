package api

import (
	"context"
	"net/http"
	"os"
	"testing"
	"time"

	"github.com/OlegGitH/Rori/internal/model"
	"github.com/OlegGitH/Rori/internal/state"
)

// New runs use the resumable workflow, and resuming a parked run ends its
// provider wait so the parked step retries from its checkpoint.
func TestIntegrationResumableRunSubmissionAndResume(t *testing.T) {
	server, token := integrationServer(t)
	ctx := context.Background()
	store, err := state.Open(ctx, os.Getenv("TEST_DATABASE_URL"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(store.Close)
	status, session := call(t, server.URL, token, http.MethodPost, "/v1/sessions", map[string]string{"title": "resume"}, nil)
	if status != http.StatusCreated {
		t.Fatalf("session=%d %#v", status, session)
	}
	status, run := call(t, server.URL, token, http.MethodPost, "/v1/runs", map[string]string{"session_id": session["id"].(string), "message": "parked work"}, map[string]string{"Idempotency-Key": state.ID()})
	if status != http.StatusAccepted {
		t.Fatalf("submit=%d %#v", status, run)
	}
	runID := run["id"].(string)
	t.Cleanup(func() { _ = store.Finish(ctx, runID, "failed", "", "integration fixture closed") })
	saved, err := store.Run(ctx, runID)
	if err != nil {
		t.Fatal(err)
	}
	var workflowName string
	if err = store.Pool.QueryRow(ctx, "SELECT workflow_name FROM runs WHERE id=$1", runID).Scan(&workflowName); err != nil || workflowName != "JarvisRunV3" || saved.Config.SpecialistTurns == 0 {
		t.Fatalf("workflow=%q turns=%d err=%v", workflowName, saved.Config.SpecialistTurns, err)
	}

	if err = store.StartRun(ctx, runID); err != nil {
		t.Fatal(err)
	}
	if err = store.PrepareGeneration(ctx, runID, "manager/00", "jarvis", "", model.Request{}); err != nil {
		t.Fatal(err)
	}
	if err = store.ParkGeneration(ctx, runID, "manager/00", "", "provider_exhausted: credits", time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	status, resumed := call(t, server.URL, token, http.MethodPost, "/v1/runs/"+runID+"/resume", nil, nil)
	if status != http.StatusAccepted || resumed["status"] != "resume requested" {
		t.Fatalf("resume=%d %#v", status, resumed)
	}
	g, err := store.Generation(ctx, runID, "manager/00")
	if err != nil || g.NextAttemptAt == nil || g.NextAttemptAt.After(time.Now()) {
		t.Fatalf("parked step still waiting: %+v err=%v", g.NextAttemptAt, err)
	}
	if status, _ = call(t, server.URL, token, http.MethodPost, "/v1/runs/"+state.ID()+"/resume", nil, nil); status != http.StatusNotFound {
		t.Fatalf("unknown run resume=%d", status)
	}
}
