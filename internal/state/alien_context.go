package state

import (
	"context"
	"encoding/json"
	"github.com/jackc/pgx/v5"
)

// Freeze only explicitly shared project/work records. Never export raw model
// requests, private reasoning, vault material or unrelated project history.
func alienContextSnapshot(ctx context.Context, tx pgx.Tx, in AlienTaskInput) (map[string]any, error) {
	var project json.RawMessage
	if err := tx.QueryRow(ctx, "SELECT jsonb_build_object('id',id,'ref',ref,'title',title,'description',left(description,8000),'status',status) FROM projects WHERE id=$1", in.ProjectID).Scan(&project); err != nil {
		return nil, err
	}
	packet := map[string]any{"project": project, "authority": "Assigned task only. No vault access, external-action grants, decision adoption, or automatic deployment authority. Collaborator labels describe intended team roles; they do not start a live agent session."}
	shared, err := currentAlienProjectContext(ctx, tx, in.ProjectID)
	if err != nil {
		return nil, err
	}
	packet["project_context"] = shared
	rules, err := currentWorkingRules(ctx, tx)
	if err != nil {
		return nil, err
	}
	packet["working_rules"] = rules
	packet["working_rules_instructions"] = WorkingRulesInstructions(rules)
	if in.WorkID == "" {
		return packet, nil
	}
	var work json.RawMessage
	if err := tx.QueryRow(ctx, "SELECT jsonb_build_object('id',id,'ref',ref,'title',title,'brief',brief,'run_id',run_id) FROM work_items WHERE id=$1 AND project_id=$2", in.WorkID, in.ProjectID).Scan(&work); err != nil {
		return nil, err
	}
	packet["saved_work"] = work
	var run json.RawMessage
	err = tx.QueryRow(ctx, `SELECT jsonb_build_object('id',r.id,'status',r.status,'answer',left(r.answer,8000),'error',left(r.error,1000)) FROM work_items w JOIN runs r ON r.id=w.run_id AND r.organization_id=w.organization_id WHERE w.id=$1 AND r.project_id=$2`, in.WorkID, in.ProjectID).Scan(&run)
	if err != nil && err != pgx.ErrNoRows {
		return nil, err
	}
	if err == nil {
		packet["previous_run"] = run
	}
	jobs, err := alienPreviousJobs(ctx, tx, in)
	if err != nil {
		return nil, err
	}
	packet["previous_jobs"] = jobs
	return packet, nil
}
func alienPreviousJobs(ctx context.Context, tx pgx.Tx, in AlienTaskInput) ([]json.RawMessage, error) {
	rows, err := tx.Query(ctx, `SELECT jsonb_build_object('id',j.id,'ref',j.ref,'role',j.assigned_role,'status',j.status,'objective',left(j.objective,2000),'result_id',r.id,'summary',left(r.report->>'summary',4000)) FROM work_items w JOIN jobs j ON j.run_id=w.run_id AND j.organization_id=w.organization_id LEFT JOIN results r ON r.job_id=j.id AND r.organization_id=j.organization_id WHERE w.id=$1 AND j.project_id=$2 ORDER BY j.created_at DESC LIMIT 12`, in.WorkID, in.ProjectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []json.RawMessage{}
	for rows.Next() {
		var j json.RawMessage
		if err := rows.Scan(&j); err != nil {
			return nil, err
		}
		out = append(out, j)
	}
	return out, rows.Err()
}
