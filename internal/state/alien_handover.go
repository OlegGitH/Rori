package state

import (
	"context"

	"github.com/jackc/pgx/v5"
)

type AlienHandover struct {
	AgentID         string `json:"agent_id"`
	ExpectedAgentID string `json:"expected_agent_id"`
	Note            string `json:"note"`
	Key             string `json:"operation_key"`
}

// Human-authorized handover fences the previous worker, retaining task identity
// and all immutable entries. It never accepts a report or expands project scope.
func (s *Store) HandoverAlienTask(ctx context.Context, id string, in AlienHandover) error {
	if in.AgentID == "" || len(in.AgentID) > 128 || in.ExpectedAgentID == "" || len(in.ExpectedAgentID) > 128 || in.AgentID == in.ExpectedAgentID || len(in.Note) > 4000 || in.Key == "" || len(in.Key) > 128 {
		return ErrInvalid
	}
	return s.tx(ctx, func(tx pgx.Tx) error {
		var status string
		if err := tx.QueryRow(ctx, `SELECT status FROM alien_agents WHERE id=$1 FOR UPDATE`, in.AgentID).Scan(&status); err != nil {
			return err
		}
		if status != "active" {
			return ErrConflict
		}
		task, err := scanAlienTask(tx.QueryRow(ctx, alienTaskSelect+` WHERE id=$1 FOR UPDATE`, id))
		if err != nil {
			return err
		}
		saved, err := existingAlienEntry(ctx, tx, id, "handover/"+in.Key, alienHash(in))
		if err != nil {
			return err
		}
		if saved != "" {
			return nil
		}
		if task.AgentID != in.ExpectedAgentID || (task.Status != "queued" && task.Status != "running") {
			return ErrConflict
		}
		var bound bool
		if err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM alien_runtime_task_budgets WHERE task_id=$1 AND bound_worker_id IS NOT NULL)`, id).Scan(&bound); err != nil {
			return err
		}
		if bound {
			return &Conflict{Message: "automatic continuation is bound to its designated worker; create an explicit continuation assignment to change workers"}
		}
		var allowed bool
		if err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM alien_agent_projects WHERE agent_id=$1 AND project_id=$2)`, in.AgentID, task.ProjectID).Scan(&allowed); err != nil {
			return err
		}
		if !allowed {
			return ErrNotFound
		}
		if _, err = tx.Exec(ctx, `INSERT INTO alien_entries(id,task_id,kind,operation_key,request_hash,payload,actor) VALUES($1,$2,'handover',$3,$4,$5,$6)`, ID(), id, "handover/"+in.Key, alienHash(in), jsonBytes(in), auditActor(ctx, "user")); err != nil {
			return err
		}
		if _, err = tx.Exec(ctx, `UPDATE alien_tasks SET agent_id=$2,status='queued',lease_token=NULL,lease_until=NULL,credential_id=NULL,updated_at=now() WHERE id=$1`, id, in.AgentID); err != nil {
			return err
		}
		return event(ctx, tx, "", "user", "alien.task_handed_over", id, in)
	})
}
