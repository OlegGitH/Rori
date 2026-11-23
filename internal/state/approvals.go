package state

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"paro/internal/device"
)

var ErrApprovalRequired = errors.New("human approval required")

func validateDeviceJobInput(in *DeviceJobInput) (string, error) {
	capability, ok := device.Capability(in.Action)
	if !ok || in.DeviceID == "" || in.Key == "" || len(in.Key) > 256 || len(in.Input) > 1<<20 || !json.Valid(in.Input) {
		return "", ErrInvalid
	}
	if in.TimeoutSeconds == 0 {
		in.TimeoutSeconds = 300
	}
	if in.TimeoutSeconds < 1 || in.TimeoutSeconds > 3600 {
		return "", ErrInvalid
	}
	return capability, nil
}

func (s *Store) RequestDeviceJobApproval(ctx context.Context, in DeviceJobInput) (Approval, error) {
	var id string
	err := s.tx(ctx, func(tx pgx.Tx) error {
		var err error
		id, err = s.requestApprovalTx(ctx, tx, in, actorUserID(ctx), "Run an allowlisted executable with the registered device account", "", false)
		return err
	})
	if err != nil {
		return Approval{}, err
	}
	return s.Approval(ctx, id)
}

// requestApprovalTx records an exact command proposal. The proposal hash binds
// the approval to the command; approving it creates the device job with the
// same idempotency key, so the requester can observe the outcome.
// anyAction admits device actions other than command.run, for actions a
// tool policy places behind approval.
func (s *Store) requestApprovalTx(ctx context.Context, tx pgx.Tx, in DeviceJobInput, requestedBy, justification, runID string, anyAction bool) (string, error) {
	capability, err := validateDeviceJobInput(&in)
	if err != nil || (in.Action != "command.run" && !anyAction) {
		return "", ErrInvalid
	}
	policy, risk, radius := "POL-DEVICE-COMMAND-01", 72, "One registered computer"
	if in.Action != "command.run" {
		policy, risk, radius = "POL-TOOL-APPROVAL-01", 45, "Read access on one registered computer"
	}
	proposal := jsonBytes(in)
	digest := sha256.Sum256(proposal)
	hash := hex.EncodeToString(digest[:])
	id := ID()
	if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1,3))", in.Key); err != nil {
		return "", err
	}
	var existingHash string
	err = tx.QueryRow(ctx, "SELECT id,proposal_hash FROM approvals WHERE operation_key=$1", in.Key).Scan(&id, &existingHash)
	if err == nil {
		if existingHash != hash {
			return "", &Conflict{Message: "idempotency key was used for different approval content"}
		}
		return id, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return "", err
	}
	var deviceID, status string
	var capabilities []byte
	if err = tx.QueryRow(ctx, "SELECT id,status,capabilities FROM devices WHERE id=$1 OR ref=$1 FOR UPDATE", in.DeviceID).Scan(&deviceID, &status, &capabilities); err != nil {
		return "", err
	}
	if status != "active" {
		return "", fmt.Errorf("%w: device is %s", ErrConflict, status)
	}
	var allowed []string
	if err = json.Unmarshal(capabilities, &allowed); err != nil {
		return "", err
	}
	granted := false
	for _, item := range allowed {
		granted = granted || item == capability
	}
	if !granted {
		return "", fmt.Errorf("%w: device lacks %s", ErrConflict, capability)
	}
	_, err = tx.Exec(ctx, `INSERT INTO approvals(id,requested_by,action,resource_type,resource_id,proposal,proposal_hash,operation_key,policy,risk_score,blast_radius,justification)
	 VALUES($1,$2,$3,'device',$4,$5,$6,$7,$9,$10,$11,$8)`,
		id, requestedBy, in.Action, deviceID, proposal, hash, in.Key, justification, policy, risk, radius)
	if err != nil {
		return "", err
	}
	return id, event(ctx, tx, runID, "user", "approval.requested", id, map[string]any{"proposal_hash": hash, "action": in.Action, "device_id": deviceID})
}

func (s *Store) Approval(ctx context.Context, id string) (Approval, error) {
	var result Approval
	var proposal []byte
	err := s.tx(ctx, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT id,ref,requested_by,action,resource_type,resource_id,proposal,proposal_hash,policy,risk_score,blast_radius,justification,status,decided_by,decided_at,device_job_id,created_at,updated_at
		 FROM approvals WHERE id=$1 OR ref=$1`, id).Scan(&result.ID, &result.Ref, &result.RequestedBy, &result.Action, &result.ResourceType, &result.ResourceID, &proposal, &result.ProposalHash, &result.Policy, &result.RiskScore, &result.BlastRadius, &result.Justification, &result.Status, &result.DecidedBy, &result.DecidedAt, &result.DeviceJobID, &result.CreatedAt, &result.UpdatedAt)
	})
	result.Proposal = proposal
	return result, normalize(err)
}

func (s *Store) DecideApproval(ctx context.Context, id, action string) (Approval, error) {
	var result Approval
	if action != "approve" && action != "deny" {
		return result, ErrInvalid
	}
	err := s.tx(ctx, func(tx pgx.Tx) error {
		var proposal []byte
		var status, operationKey, resourceType string
		if err := tx.QueryRow(ctx, "SELECT id,status,proposal,operation_key,resource_type FROM approvals WHERE id=$1 OR ref=$1 FOR UPDATE", id).Scan(&id, &status, &proposal, &operationKey, &resourceType); err != nil {
			return err
		}
		target := "denied"
		if action == "approve" {
			target = "approved"
		}
		if status == target {
			return nil
		}
		if status != "pending" {
			return fmt.Errorf("%w: approval is already %s", ErrConflict, status)
		}
		if action == "approve" && resourceType == "cyberguard_response" {
			if err := validateCyberApprovalTx(ctx, tx, id); err != nil {
				return err
			}
		}
		var jobID any
		// An approved external action is sent by the worker that waits for
		// this decision; only a device proposal becomes a device job here.
		if action == "approve" && resourceType == "device" {
			var input DeviceJobInput
			if err := json.Unmarshal(proposal, &input); err != nil {
				return err
			}
			input.Key = operationKey
			created, err := s.createDeviceJobTx(ctx, tx, input)
			if err != nil {
				return err
			}
			jobID = created.ID
		}
		if _, err := tx.Exec(ctx, "UPDATE approvals SET status=$2,decided_by=$3,decided_at=now(),device_job_id=$4,updated_at=now() WHERE id=$1", id, target, actorUserID(ctx), jobID); err != nil {
			return err
		}
		if resourceType == "cyberguard_response" && action == "deny" {
			if _, e := tx.Exec(ctx, "UPDATE cg_responses SET status='denied' WHERE approval_id=$1 AND status='pending'", id); e != nil {
				return e
			}
		}
		return event(ctx, tx, "", "user", "approval."+target, id, map[string]any{"device_job_id": jobID})
	})
	if err != nil {
		return result, err
	}
	return s.Approval(ctx, id)
}
