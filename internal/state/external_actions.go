package state

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// External action kinds.
const (
	ExternalMCP       = "mcp"       // a pinned tool on a registered MCP server
	ExternalReconcile = "reconcile" // an operation executed and verified by AgentReconcile
)

// ExternalActionInput is the exact effect a specialist asks for on a system
// outside Rori. Target names where it goes ("server-id/tool" or
// "provider/operation_type"); Request is what is sent.
type ExternalActionInput struct {
	Kind    string          `json:"kind"`
	Target  string          `json:"target"`
	Summary string          `json:"summary"`
	Request json.RawMessage `json:"request"`
}

// ExternalAction is the journal record of one requested effect and, when it
// waits for a human, its approval. Status "completed" means the provider
// answered; "verified" means provider evidence confirmed the effect;
// "unknown" means it may have been applied and must not be repeated blindly.
type ExternalAction struct {
	ID                string          `json:"id"`
	Ref               string          `json:"ref"`
	RunID             string          `json:"run_id"`
	JobRef            string          `json:"job_ref"`
	Kind              string          `json:"kind"`
	Target            string          `json:"target"`
	Request           json.RawMessage `json:"request"`
	Status            string          `json:"status"`
	ExternalID        string          `json:"external_id"`
	Evidence          json.RawMessage `json:"evidence"`
	Detail            string          `json:"detail"`
	CreatedAt         time.Time       `json:"created_at"`
	DispatchedAt      *time.Time      `json:"dispatched_at"`
	SettledAt         *time.Time      `json:"settled_at"`
	ApprovalRef       string          `json:"approval_ref,omitempty"`
	ApprovalStatus    string          `json:"approval_status,omitempty"`
	ApprovalCreatedAt *time.Time      `json:"-"`
}

// Settled reports whether the action has a final outcome.
func (a ExternalAction) Settled() bool {
	return a.Status != "requested" && a.Status != "dispatching"
}

const externalActionColumns = `e.id,e.ref,e.run_id,e.job_ref,e.kind,e.target,e.request,e.status,e.external_id,e.evidence,e.detail,e.created_at,e.dispatched_at,e.settled_at,
 COALESCE(a.ref,''),COALESCE(a.status,''),a.created_at`

func scanExternalAction(row pgx.Row) (ExternalAction, error) {
	var action ExternalAction
	var request, evidence []byte
	err := row.Scan(&action.ID, &action.Ref, &action.RunID, &action.JobRef, &action.Kind, &action.Target, &request, &action.Status, &action.ExternalID, &evidence, &action.Detail,
		&action.CreatedAt, &action.DispatchedAt, &action.SettledAt, &action.ApprovalRef, &action.ApprovalStatus, &action.ApprovalCreatedAt)
	action.Request, action.Evidence = request, evidence
	return action, err
}

// RequestExternalAction journals a specialist's external action exactly once
// per key and, when requireApproval is set, records an approval proposal
// bound to the exact request. Nothing is sent by this call.
func (s *Store) RequestExternalAction(ctx context.Context, runID, jobRef, key string, in ExternalActionInput, justification string, requireApproval bool) (ExternalAction, error) {
	in.Target, in.Summary = strings.TrimSpace(in.Target), strings.TrimSpace(in.Summary)
	if (in.Kind != ExternalMCP && in.Kind != ExternalReconcile) || in.Target == "" || len(in.Target) > 400 || key == "" || len(key) > 256 ||
		len(in.Request) == 0 || len(in.Request) > 64<<10 || !json.Valid(in.Request) {
		return ExternalAction{}, ErrInvalid
	}
	proposal := jsonBytes(in)
	digest := sha256.Sum256(proposal)
	hash := hex.EncodeToString(digest[:])
	ctx = WithActor(ctx, "agent:"+jobRef)
	err := s.tx(ctx, func(tx pgx.Tx) error {
		if err := active(ctx, tx, runID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1,3))", key); err != nil {
			return err
		}
		var existing string
		err := tx.QueryRow(ctx, "SELECT request_hash FROM external_actions WHERE organization_id=jarvis_current_organization() AND operation_key=$1", key).Scan(&existing)
		if err == nil {
			if existing != hash {
				return &Conflict{Message: "idempotency key was used for a different external action"}
			}
			return nil
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		id := ID()
		if _, err = tx.Exec(ctx, "INSERT INTO external_actions(id,run_id,job_ref,operation_key,kind,target,request,request_hash) VALUES($1,$2,$3,$4,$5,$6,$7,$8)",
			id, runID, jobRef, key, in.Kind, in.Target, []byte(in.Request), hash); err != nil {
			return err
		}
		if err = event(ctx, tx, runID, "worker", "external_action.requested", id, map[string]any{"job_ref": jobRef, "kind": in.Kind, "target": in.Target, "request_hash": hash}); err != nil {
			return err
		}
		if !requireApproval {
			return nil
		}
		var owner string
		if err = tx.QueryRow(ctx, "SELECT s.owner_id FROM runs r JOIN sessions s ON s.id=r.session_id WHERE r.id=$1", runID).Scan(&owner); err != nil {
			return err
		}
		text := fmt.Sprintf("Requested by specialist %s: %s", jobRef, strings.TrimSpace(justification))
		if len(text) > 2048 {
			text = text[:2048]
		}
		policy, risk, radius := "POL-EXTERNAL-ACTION-01", 70, "One call to "+in.Target
		if in.Kind == ExternalReconcile {
			policy, risk, radius = "POL-VERIFIED-ACTION-01", 78, "One verified operation on "+in.Target
		}
		approvalID := ID()
		if _, err = tx.Exec(ctx, `INSERT INTO approvals(id,requested_by,action,resource_type,resource_id,proposal,proposal_hash,operation_key,policy,risk_score,blast_radius,justification)
		 VALUES($1,$2,$3,'external_action',$4,$5,$6,$7,$8,$9,$10,$11)`,
			approvalID, owner, in.Kind+".call", id, proposal, hash, key, policy, risk, radius, text); err != nil {
			return err
		}
		return event(ctx, tx, runID, "user", "approval.requested", approvalID, map[string]any{"proposal_hash": hash, "action": in.Kind + ".call", "external_action_id": id})
	})
	if err != nil {
		return ExternalAction{}, err
	}
	return s.ExternalAction(ctx, key)
}

// ExternalAction returns the action journalled under key with its approval.
func (s *Store) ExternalAction(ctx context.Context, key string) (ExternalAction, error) {
	var action ExternalAction
	err := s.tx(ctx, func(tx pgx.Tx) (err error) {
		action, err = scanExternalAction(tx.QueryRow(ctx, `SELECT `+externalActionColumns+` FROM external_actions e LEFT JOIN approvals a ON a.operation_key=e.operation_key
		 WHERE e.organization_id=jarvis_current_organization() AND e.operation_key=$1`, key))
		return err
	})
	return action, normalize(err)
}

// ExternalActions lists the newest journalled actions, optionally by status.
func (s *Store) ExternalActions(ctx context.Context, status string, limit int) ([]ExternalAction, error) {
	if limit < 1 || limit > 200 {
		limit = 100
	}
	actions := []ExternalAction{}
	err := s.tx(ctx, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT `+externalActionColumns+` FROM external_actions e LEFT JOIN approvals a ON a.operation_key=e.operation_key
		 WHERE e.organization_id=jarvis_current_organization() AND ($1='' OR e.status=$1) ORDER BY e.created_at DESC,e.id DESC LIMIT $2`, status, limit)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			action, err := scanExternalAction(rows)
			if err != nil {
				return err
			}
			actions = append(actions, action)
		}
		return rows.Err()
	})
	return actions, normalize(err)
}

// BeginExternalDispatch moves a requested action to dispatching, which must
// be committed before anything is sent. It reports false when the action was
// already dispatching: an earlier delivery may have sent it, so the caller
// must not send it again unless the provider makes a repeat harmless. An
// action whose approval is not approved cannot be dispatched.
func (s *Store) BeginExternalDispatch(ctx context.Context, runID, key string) (bool, error) {
	first := false
	err := s.tx(ctx, func(tx pgx.Tx) error {
		if err := active(ctx, tx, runID); err != nil {
			return err
		}
		var id, status, approval string
		err := tx.QueryRow(ctx, `SELECT e.id,e.status,COALESCE(a.status,'approved') FROM external_actions e LEFT JOIN approvals a ON a.operation_key=e.operation_key
		 WHERE e.organization_id=jarvis_current_organization() AND e.operation_key=$1 FOR UPDATE OF e`, key).Scan(&id, &status, &approval)
		if err != nil {
			return err
		}
		switch {
		case status == "dispatching":
			return nil
		case status != "requested":
			return fmt.Errorf("%w: external action is already %s", ErrConflict, status)
		case approval != "approved":
			return fmt.Errorf("%w: external action approval is %s", ErrConflict, approval)
		}
		first = true
		if _, err = tx.Exec(ctx, "UPDATE external_actions SET status='dispatching',dispatched_at=now() WHERE id=$1", id); err != nil {
			return err
		}
		return event(ctx, tx, runID, "worker", "external_action.dispatching", id, map[string]any{})
	})
	return first, normalize(err)
}

// NoteExternalID records the provider-side identifier of a dispatching action
// so a later delivery can observe the same operation.
func (s *Store) NoteExternalID(ctx context.Context, key, externalID string) error {
	return normalize(s.tx(ctx, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, "UPDATE external_actions SET external_id=$2 WHERE organization_id=jarvis_current_organization() AND operation_key=$1 AND status='dispatching' AND external_id=''", key, externalID)
		return err
	}))
}

// SettleExternalAction records the final outcome once. A repeated call with
// the same outcome is a no-op; a settled action never changes outcome.
func (s *Store) SettleExternalAction(ctx context.Context, runID, key, status, externalID, detail string, evidence any) error {
	switch status {
	case "completed", "verified", "not_applied", "unknown", "failed", "denied":
	default:
		return ErrInvalid
	}
	if len(detail) > 2000 {
		detail = detail[:2000]
	}
	if evidence == nil {
		evidence = map[string]any{}
	}
	return normalize(s.tx(ctx, func(tx pgx.Tx) error {
		var id, current string
		if err := tx.QueryRow(ctx, "SELECT id,status FROM external_actions WHERE organization_id=jarvis_current_organization() AND operation_key=$1 FOR UPDATE", key).Scan(&id, &current); err != nil {
			return err
		}
		if current == status {
			return nil
		}
		if current != "requested" && current != "dispatching" {
			return fmt.Errorf("%w: external action is already %s", ErrConflict, current)
		}
		if _, err := tx.Exec(ctx, "UPDATE external_actions SET status=$2,external_id=CASE WHEN $3='' THEN external_id ELSE $3 END,detail=$4,evidence=$5,settled_at=now() WHERE id=$1",
			id, status, externalID, detail, jsonBytes(evidence)); err != nil {
			return err
		}
		outcome := "external_action." + status
		return event(ctx, tx, runID, "worker", outcome, id, map[string]any{"external_id": externalID, "detail": detail})
	}))
}
