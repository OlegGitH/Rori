package state

import (
	"encoding/json"
	"errors"
	"fmt"
	"testing"
	"time"
)

func TestIntegrationHistoryAlienTasksBeyond100AndGuestScope(t *testing.T) {
	admin, app, ctx, other, project, _ := alienIntegration(t)
	agent, _, token := mustAlien(t, app, ctx, project)
	peer, _, _ := mustAlien(t, app, ctx, project)
	prefix := "alien-history-" + ID()
	for i := 0; i < 205; i++ {
		in := testAlienTask(agent, project)
		in.Title = fmt.Sprintf("%s-%03d", prefix, i)
		if _, err := app.CreateAlienTask(ctx, in); err != nil {
			t.Fatal(err)
		}
	}
	in := testAlienTask(peer, project)
	in.Title = prefix + "-another-agent"
	if _, err := app.CreateAlienTask(ctx, in); err != nil {
		t.Fatal(err)
	}
	if _, err := admin.Pool.Exec(t.Context(), "UPDATE alien_tasks SET created_at=$1,lease_token='never-export-this-lease',credential_id=$2 WHERE agent_id=$3", time.Now().Add(-time.Hour), token.ID, agent); err != nil {
		t.Fatal(err)
	}
	f := Filter{AgentID: agent, ProjectID: project, Query: prefix, Limit: 100}
	seen := map[string]bool{}
	cursor := ""
	for _, count := range []int{100, 100, 5} {
		page, err := app.RecordHistory(ctx, "alien_tasks", f, cursor)
		if err != nil || len(page.Items) != count {
			t.Fatalf("expected %d records, got %d: %v", count, len(page.Items), err)
		}
		for _, raw := range page.Items {
			var metadata map[string]any
			if err = json.Unmarshal(raw, &metadata); err != nil {
				t.Fatal(err)
			}
			for _, field := range []string{"lease_token", "credential_id", "operation_key", "request_hash", "context"} {
				if _, leaked := metadata[field]; leaked {
					t.Fatal("private task field leaked:", field)
				}
			}
			id := metadata["id"].(string)
			if seen[id] || metadata["agent_id"] != agent {
				t.Fatal("duplicate or peer task in guest scope")
			}
			seen[id] = true
		}
		if cursor == "" {
			foreignAgent := f
			foreignAgent.AgentID = peer
			if _, err = app.RecordHistory(ctx, "alien_tasks", foreignAgent, page.NextCursor); !errors.Is(err, ErrInvalid) {
				t.Fatal("cursor changed guest scope", err)
			}
			if _, err = app.RecordHistory(other, "alien_tasks", f, page.NextCursor); !errors.Is(err, ErrNotFound) {
				t.Fatal("cursor crossed organizations", err)
			}
		}
		cursor = page.NextCursor
		if (count == 5) == page.HasMore {
			t.Fatal("incorrect end-of-history state")
		}
	}
	if len(seen) != 205 || cursor != "" {
		t.Fatal("incomplete guest history")
	}
}
