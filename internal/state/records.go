package state

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
)

var resources = map[string]bool{"work_items": true, "sessions": true, "runs": true, "jobs": true, "results": true, "evidence": true, "artifacts": true, "projects": true, "objectives": true, "decisions": true, "approvals": true, "devices": true, "device_jobs": true, "device_receipts": true, "device_enrollments": true, "events": true}

func projection(table string) string {
	switch table {
	case "alien_tasks":
		return `jsonb_build_object('id',t.id,'ref',t.ref,'agent_id',t.agent_id,'project_id',t.project_id,
		'work_id',t.work_id,'title',t.title,'status',t.status,'collaborators',t.collaborators,
		'lease_until',t.lease_until,'lease_active',t.status='running' AND t.lease_until>now(),
		'created_at',t.created_at,'updated_at',t.updated_at)`
	case "work_items":
		return "to_jsonb(t) - ARRAY['operation_key','request_hash'] || jsonb_build_object('status',COALESCE((SELECT status FROM runs WHERE id=t.run_id),'saved'))"
	case "runs":
		return `to_jsonb(t) - ARRAY['config','initial_input','request_hash','idempotency_key','event_seq'] || jsonb_build_object(
		 'model',config->>'model','role_models',COALESCE(config->'role_models','{}'::jsonb),'complexity',config->>'complexity',
		 'complexity_score',COALESCE((config->>'complexity_score')::int,0),'reasoning_effort',config->>'reasoning_effort')`
	case "jobs":
		return "to_jsonb(t) || jsonb_build_object('result_id',(SELECT id FROM results WHERE job_id=t.id))"
	case "decisions":
		return `to_jsonb(t) - 'operation_key' || jsonb_build_object(
	 'evidence_ids',COALESCE((SELECT jsonb_agg(evidence_id ORDER BY evidence_id) FROM decision_evidence WHERE decision_id=t.id),'[]'),
	 'result_ids',COALESCE((SELECT jsonb_agg(result_id ORDER BY result_id) FROM decision_results WHERE decision_id=t.id),'[]'))`
	case "devices":
		return "to_jsonb(t) - 'public_key'"
	case "device_jobs":
		return "to_jsonb(t) - ARRAY['idempotency_key','request_hash'] || jsonb_build_object('receipt_id',(SELECT id FROM device_receipts WHERE job_id=t.id))"
	case "device_enrollments":
		return "to_jsonb(t) - 'token_hash'"
	case "approvals":
		return "to_jsonb(t) - 'operation_key'"
	default:
		return "to_jsonb(t)"
	}
}
func (s *Store) Get(ctx context.Context, table, id string) (json.RawMessage, error) {
	if !resources[table] {
		return nil, ErrInvalid
	}
	var data []byte
	err := s.tx(ctx, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, "SELECT "+projection(table)+" FROM "+table+" t WHERE id=$1 OR to_jsonb(t)->>'ref'=$1", id).Scan(&data)
	})
	return json.RawMessage(data), normalize(err)
}
func (s *Store) List(ctx context.Context, table string, f Filter) ([]json.RawMessage, error) {
	if !resources[table] {
		return nil, ErrInvalid
	}
	if f.Limit <= 0 {
		f.Limit = 20
	}
	if f.Limit > 100 || f.Offset < 0 {
		return nil, ErrInvalid
	}
	args := []any{}
	where := []string{"true"}
	add := func(expr string, v string) {
		if v != "" {
			args = append(args, v)
			where = append(where, fmt.Sprintf(expr, len(args)))
		}
	}
	add("to_jsonb(t)->>'session_id'=$%d", f.SessionID)
	add("to_jsonb(t)->>'run_id'=$%d", f.RunID)
	add("to_jsonb(t)->>'device_id'=$%d", f.DeviceID)
	add("to_jsonb(t)->>'status'=$%d", f.Status)
	if f.ProjectID != "" {
		id, err := s.resolve(ctx, "projects", f.ProjectID)
		if err != nil {
			return nil, err
		}
		add("to_jsonb(t)->>'project_id'=$%d", id)
	}
	if f.Query != "" {
		if len(f.Query) > 512 {
			return nil, ErrInvalid
		}
		args = append(args, f.Query)
		n := len(args)
		where = append(where, fmt.Sprintf(`(t.id=$%[1]d OR to_jsonb(t)->>'ref'=$%[1]d OR strpos(lower(concat_ws(' ',to_jsonb(t)->>'title',to_jsonb(t)->>'objective',to_jsonb(t)->>'recommendation',to_jsonb(t)->>'rationale')),lower($%[1]d))>0)`, n))
	}
	args = append(args, f.Limit, f.Offset)
	query := "SELECT " + projection(table) + " FROM " + table + " t WHERE " + strings.Join(where, " AND ") + fmt.Sprintf(" ORDER BY created_at DESC,id DESC LIMIT $%d OFFSET $%d", len(args)-1, len(args))
	result := []json.RawMessage{}
	err := s.tx(ctx, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, query, args...)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var b []byte
			if err = rows.Scan(&b); err != nil {
				return err
			}
			result = append(result, json.RawMessage(b))
		}
		return rows.Err()
	})
	return result, err
}

// Typed read methods keep orchestration and mutation code independent of SQL
// table names. The generic Get/List functions remain only for the compatible
// resource-style /v1 read endpoints.
func (s *Store) WorkItem(ctx context.Context, id string) (json.RawMessage, error) {
	return s.Get(ctx, "work_items", id)
}

func (s *Store) Session(ctx context.Context, id string) (json.RawMessage, error) {
	return s.Get(ctx, "sessions", id)
}

func (s *Store) Job(ctx context.Context, id string) (json.RawMessage, error) {
	return s.Get(ctx, "jobs", id)
}

func (s *Store) Decision(ctx context.Context, id string) (json.RawMessage, error) {
	return s.Get(ctx, "decisions", id)
}

func (s *Store) DeviceRecord(ctx context.Context, id string) (json.RawMessage, error) {
	return s.Get(ctx, "devices", id)
}

func (s *Store) SearchJobs(ctx context.Context, f Filter) ([]json.RawMessage, error) {
	return s.List(ctx, "jobs", f)
}

func (s *Store) SearchDecisions(ctx context.Context, f Filter) ([]json.RawMessage, error) {
	return s.List(ctx, "decisions", f)
}
func (s *Store) resolve(ctx context.Context, table, id string) (string, error) {
	if !resources[table] {
		return "", ErrInvalid
	}
	var found string
	err := s.tx(ctx, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, "SELECT id FROM "+table+" t WHERE id=$1 OR to_jsonb(t)->>'ref'=$1", id).Scan(&found)
	})
	return found, normalize(err)
}
func (s *Store) Messages(ctx context.Context, id string, limit, offset int) ([]json.RawMessage, error) {
	if _, err := s.Session(ctx, id); err != nil {
		return nil, err
	}
	if limit <= 0 {
		limit = 100
	}
	if limit > 200 || offset < 0 {
		return nil, ErrInvalid
	}
	result := []json.RawMessage{}
	err := s.tx(ctx, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, "SELECT to_jsonb(m)||jsonb_build_object('run_status',r.status) FROM messages m JOIN runs r ON m.run_id=r.id WHERE m.session_id=$1 ORDER BY m.created_at,m.id LIMIT $2 OFFSET $3", id, limit, offset)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var b []byte
			if err = rows.Scan(&b); err != nil {
				return err
			}
			result = append(result, json.RawMessage(b))
		}
		return rows.Err()
	})
	return result, err
}

func (s *Store) Propose(ctx context.Context, runID, key, actor string, in DecisionInput) (json.RawMessage, error) {
	if strings.TrimSpace(in.Title) == "" || len(in.Title) > 512 || strings.TrimSpace(in.Recommendation) == "" || len(in.Recommendation) > 32<<10 || strings.TrimSpace(in.Rationale) == "" || len(in.Rationale) > 32<<10 || len(in.EvidenceIDs) > 32 || len(in.ResultIDs) > 32 || len(key) > 512 {
		return nil, ErrInvalid
	}
	if in.ProjectID != "" {
		id, err := s.resolve(ctx, "projects", in.ProjectID)
		if err != nil {
			return nil, err
		}
		in.ProjectID = id
	}
	if in.SupersedesID != "" {
		id, err := s.resolve(ctx, "decisions", in.SupersedesID)
		if err != nil {
			return nil, err
		}
		in.SupersedesID = id
	}
	id := ID()
	err := s.tx(ctx, func(tx pgx.Tx) error {
		if runID != "" {
			if err := active(ctx, tx, runID); err != nil {
				return err
			}
		}
		if key != "" {
			if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1,1))", key); err != nil {
				return err
			}
			err := tx.QueryRow(ctx, "SELECT id FROM decisions WHERE operation_key=$1", key).Scan(&id)
			if err == nil {
				return nil
			}
			if !errors.Is(err, pgx.ErrNoRows) {
				return err
			}
		}
		// Agent-facing tools use readable JOB references. Resolve those references
		// to the immutable result and evidence records before writing the decision
		// lineage, while retaining support for callers that already have raw IDs.
		resultIDs, evidenceIDs, err := resolveDecisionLineage(ctx, tx, in.ResultIDs, in.EvidenceIDs)
		if err != nil {
			return err
		}
		in.ResultIDs = resultIDs
		in.EvidenceIDs = evidenceIDs
		if in.SupersedesID != "" {
			var oldProject *string
			var oldStatus string
			if err := tx.QueryRow(ctx, "SELECT project_id,status FROM decisions WHERE id=$1", in.SupersedesID).Scan(&oldProject, &oldStatus); err != nil {
				return err
			}
			if oldStatus != "accepted" {
				return fmt.Errorf("%w: can only revise an accepted decision", ErrInvalid)
			}
			if (oldProject == nil && in.ProjectID != "") || (oldProject != nil && *oldProject != in.ProjectID) {
				return fmt.Errorf("%w: revision must retain project", ErrInvalid)
			}
		}
		_, err = tx.Exec(ctx, "INSERT INTO decisions(id,project_id,run_id,operation_key,title,recommendation,rationale,supersedes_id) VALUES($1,$2,$3,$4,$5,$6,$7,$8)", id, nullable(in.ProjectID), nullable(runID), nullable(key), in.Title, in.Recommendation, in.Rationale, nullable(in.SupersedesID))
		if err != nil {
			return err
		}
		for _, e := range in.EvidenceIDs {
			if _, err = tx.Exec(ctx, "INSERT INTO decision_evidence VALUES($1,$2) ON CONFLICT DO NOTHING", id, e); err != nil {
				return err
			}
		}
		for _, r := range in.ResultIDs {
			if _, err = tx.Exec(ctx, "INSERT INTO decision_results VALUES($1,$2) ON CONFLICT DO NOTHING", id, r); err != nil {
				return err
			}
		}
		return event(ctx, tx, runID, actor, "decision.proposed", id, map[string]any{})
	})
	if err != nil {
		return nil, err
	}
	return s.Decision(ctx, id)
}

func resolveDecisionLineage(ctx context.Context, tx pgx.Tx, resultRefs, evidenceRefs []string) ([]string, []string, error) {
	results := make([]string, 0, len(resultRefs))
	resultSet := map[string]struct{}{}
	for _, ref := range resultRefs {
		var id string
		err := tx.QueryRow(ctx, `SELECT r.id
			FROM results r JOIN jobs j ON j.id=r.job_id
			WHERE r.id=$1 OR j.id=$1 OR j.ref=$1`, ref).Scan(&id)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return nil, nil, fmt.Errorf("%w: unknown result or job reference %q", ErrInvalid, ref)
			}
			return nil, nil, err
		}
		if _, exists := resultSet[id]; !exists {
			resultSet[id] = struct{}{}
			results = append(results, id)
		}
	}

	evidence := make([]string, 0, len(evidenceRefs))
	evidenceSet := map[string]struct{}{}
	addEvidence := func(id string) {
		if _, exists := evidenceSet[id]; !exists {
			evidenceSet[id] = struct{}{}
			evidence = append(evidence, id)
		}
	}
	for _, ref := range evidenceRefs {
		var id string
		err := tx.QueryRow(ctx, "SELECT id FROM evidence WHERE id=$1", ref).Scan(&id)
		if err == nil {
			addEvidence(id)
			continue
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return nil, nil, err
		}
		rows, err := tx.Query(ctx, `SELECT e.id
			FROM evidence e JOIN results r ON r.id=e.result_id JOIN jobs j ON j.id=r.job_id
			WHERE j.id=$1 OR j.ref=$1 ORDER BY e.id`, ref)
		if err != nil {
			return nil, nil, err
		}
		found := false
		for rows.Next() {
			found = true
			if err = rows.Scan(&id); err != nil {
				rows.Close()
				return nil, nil, err
			}
			addEvidence(id)
		}
		if err = rows.Err(); err != nil {
			rows.Close()
			return nil, nil, err
		}
		rows.Close()
		if !found {
			return nil, nil, fmt.Errorf("%w: unknown evidence or job reference %q", ErrInvalid, ref)
		}
	}
	return results, evidence, nil
}

// Decide is called only by authenticated user HTTP routes, never by activities.
func (s *Store) Decide(ctx context.Context, id, action string) (json.RawMessage, error) {
	canonical, err := s.resolve(ctx, "decisions", id)
	if err != nil {
		return nil, err
	}
	id = canonical
	err = s.tx(ctx, func(tx pgx.Tx) error {
		// Decision audit events are global user events, avoiding lock inversion with run activities.
		var status string
		var previous *string
		if err := tx.QueryRow(ctx, "SELECT status,supersedes_id FROM decisions WHERE id=$1 FOR UPDATE", id).Scan(&status, &previous); err != nil {
			return err
		}
		target := "accepted"
		if action == "reject" {
			target = "rejected"
		} else if action != "accept" && action != "supersede" {
			return ErrInvalid
		}
		if status == target {
			return nil
		}
		if status != "proposed" {
			return fmt.Errorf("%w: decision is not proposed", ErrConflict)
		}
		if action == "accept" && previous != nil {
			return fmt.Errorf("%w: use supersede to adopt a revision", ErrInvalid)
		}
		if action == "supersede" {
			if previous == nil {
				return fmt.Errorf("%w: proposal has no preceding decision", ErrInvalid)
			}
			tag, err := tx.Exec(ctx, "UPDATE decisions SET status='superseded',updated_at=now() WHERE id=$1 AND status='accepted'", *previous)
			if err != nil {
				return err
			}
			if tag.RowsAffected() != 1 {
				return fmt.Errorf("%w: preceding decision is no longer accepted", ErrConflict)
			}
			if err = event(ctx, tx, "", "user", "decision.superseded", *previous, map[string]any{"replacement_id": id}); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(ctx, "UPDATE decisions SET status=$2,accepted_at=CASE WHEN $2='accepted' THEN now() ELSE NULL END,updated_at=now() WHERE id=$1", id, target); err != nil {
			return err
		}
		return event(ctx, tx, "", "user", "decision."+target, id, map[string]any{})
	})
	if err != nil {
		return nil, err
	}
	return s.Decision(ctx, id)
}
