package durable

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/OlegGitH/Rori/internal/model"
	"github.com/OlegGitH/Rori/internal/state"
	"testing"
)

type alienMemoryStore struct {
	activityRepository
	project string
}

func (s *alienMemoryStore) AlienHandoffs(ctx context.Context, project string) ([]json.RawMessage, error) {
	s.project = project
	if state.OrganizationID(ctx) != "org_test" {
		return nil, state.ErrNotFound
	}
	return []json.RawMessage{json.RawMessage(`{"ref":"ALT-000001","trust":"client-reported, human accepted"}`)}, nil
}
func TestAlienHandoffMemoryContract(t *testing.T) {
	repo := &alienMemoryStore{}
	a := Activities{Store: repo}
	ctx := state.WithOrganization(t.Context(), "org_test")
	out, err := a.memory(ctx, "run", "step", model.Call{Name: "search_alien_handoffs", Arguments: `{"project_id":"project"}`})
	if err != nil {
		t.Fatal(err)
	}
	if repo.project != "project" || len(out.([]json.RawMessage)) != 1 {
		t.Fatal("handoff not retrieved")
	}
	_, err = a.memory(ctx, "run", "step", model.Call{Name: "search_alien_handoffs", Arguments: `{"project_id":"project","organization_id":"forged"}`})
	if !errors.Is(err, state.ErrInvalid) {
		t.Fatal("scope injection accepted", err)
	}
	found := false
	for _, tool := range DefaultConfig("mock").Tools {
		if tool.Name == "search_alien_handoffs" {
			found = true
		}
	}
	if !found {
		t.Fatal("new executive configuration cannot retrieve handoffs")
	}
}
