package state

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// SpecialistJob is the execution view of a job used by the resumable
// specialist loop. Record is the persisted job row given to the model.
type SpecialistJob struct {
	ID           string
	Ref          string
	RunID        string
	Step         string
	Role         string
	Status       string
	Error        string
	ResumesJobID *string
	Record       json.RawMessage
}

func (s *Store) SpecialistJob(ctx context.Context, id string) (SpecialistJob, error) {
	var job SpecialistJob
	err := s.tx(ctx, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, "SELECT id,ref,run_id,step,assigned_role,status,error,resumes_job_id,to_jsonb(j) FROM jobs j WHERE id=$1 OR ref=$1", id).
			Scan(&job.ID, &job.Ref, &job.RunID, &job.Step, &job.Role, &job.Status, &job.Error, &job.ResumesJobID, &job.Record)
	})
	return job, normalize(err)
}

// JobTranscript holds every checkpoint saved beneath a job step: turn and
// context-checkpoint generations keyed by step, and tool outputs keyed by
// their call step. The specialist input is rebuilt from it on every turn, so
// any worker can continue a job after a crash.
type JobTranscript struct {
	Generations map[string]Generation
	ToolOutputs map[string]string
}

func (s *Store) JobTranscript(ctx context.Context, runID, jobStep string) (JobTranscript, error) {
	transcript := JobTranscript{Generations: map[string]Generation{}, ToolOutputs: map[string]string{}}
	prefix := jobStep + "/"
	err := s.tx(ctx, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, "SELECT to_jsonb(g) FROM generations g WHERE run_id=$1 AND starts_with(step,$2)", runID, prefix)
		if err != nil {
			return err
		}
		for rows.Next() {
			var raw []byte
			var g Generation
			if err = rows.Scan(&raw); err == nil {
				err = json.Unmarshal(raw, &g)
			}
			if err != nil {
				rows.Close()
				return err
			}
			transcript.Generations[g.Step] = g
		}
		rows.Close()
		if err = rows.Err(); err != nil {
			return err
		}
		rows, err = tx.Query(ctx, "SELECT step,output FROM tool_outputs WHERE run_id=$1 AND starts_with(step,$2)", runID, prefix)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var step, output string
			if err = rows.Scan(&step, &output); err != nil {
				return err
			}
			transcript.ToolOutputs[step] = output
		}
		return rows.Err()
	})
	return transcript, normalize(err)
}

// SetJobWaiting records that a job is blocked on a device or approval, or
// that it resumed. It never reopens a terminal job.
func (s *Store) SetJobWaiting(ctx context.Context, runID, jobID string, waiting bool, detail string) error {
	target, kind := "running", "job.resumed"
	if waiting {
		target, kind = "waiting", "job.waiting"
	}
	return s.tx(ctx, func(tx pgx.Tx) error {
		if err := active(ctx, tx, runID); err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, "UPDATE jobs SET status=$3,updated_at=now() WHERE id=$1 AND run_id=$2 AND status IN ('queued','running','waiting') AND status<>$3", jobID, runID, target)
		if err != nil || tag.RowsAffected() == 0 {
			return err
		}
		return event(ctx, tx, runID, "worker", kind, jobID, map[string]any{"detail": detail})
	})
}

// FailJob ends a job without failing its run. Its saved turns and tool
// outputs remain the starting point for a continuation job.
func (s *Store) FailJob(ctx context.Context, runID, jobID, reason string) error {
	if len(reason) > 2048 {
		reason = reason[:2048]
	}
	return s.tx(ctx, func(tx pgx.Tx) error {
		if err := active(ctx, tx, runID); err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, "UPDATE jobs SET status='failed',error=$3,updated_at=now() WHERE id=$1 AND run_id=$2 AND status IN ('queued','running','waiting')", jobID, runID, reason)
		if err != nil || tag.RowsAffected() == 0 {
			return err
		}
		return event(ctx, tx, runID, "worker", "job.failed", jobID, map[string]any{"error": reason})
	})
}

// EnsureContinuationJob creates (once per step) a job that resumes a failed
// job with the same role, objective, and success criteria. A failed job can
// be continued only once, so concurrent resume requests cannot fork it.
func (s *Store) EnsureContinuationJob(ctx context.Context, runID, step, previous, guidance string) (string, string, error) {
	guidance = strings.TrimSpace(guidance)
	if previous == "" || len(guidance) > 8192 {
		return "", "", ErrInvalid
	}
	id, role := ID(), ""
	err := s.tx(ctx, func(tx pgx.Tx) error {
		if err := active(ctx, tx, runID); err != nil {
			return err
		}
		err := tx.QueryRow(ctx, "SELECT id,assigned_role FROM jobs WHERE run_id=$1 AND step=$2", runID, step).Scan(&id, &role)
		if err == nil {
			return nil
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		var previousID, status, objective, contextText string
		var criteria []byte
		var project, objectiveID *string
		if err = tx.QueryRow(ctx, "SELECT id,status,assigned_role,objective,context,success_criteria,project_id,objective_id FROM jobs WHERE id=$1 OR ref=$1 FOR UPDATE", previous).
			Scan(&previousID, &status, &role, &objective, &contextText, &criteria, &project, &objectiveID); err != nil {
			return err
		}
		if status != "failed" && status != "canceled" {
			return fmt.Errorf("%w: only a failed or canceled job can be resumed", ErrInvalid)
		}
		var existing string
		if err = tx.QueryRow(ctx, "SELECT ref FROM jobs WHERE resumes_job_id=$1", previousID).Scan(&existing); err == nil {
			return fmt.Errorf("%w: job was already resumed by %s", ErrInvalid, existing)
		} else if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		var config Config
		var raw []byte
		if err = tx.QueryRow(ctx, "SELECT config FROM runs WHERE id=$1", runID).Scan(&raw); err != nil {
			return err
		}
		if err = json.Unmarshal(raw, &config); err != nil {
			return err
		}
		var count int
		if err = tx.QueryRow(ctx, "SELECT count(*) FROM jobs WHERE run_id=$1", runID).Scan(&count); err != nil {
			return err
		}
		if count >= config.MaxJobs {
			return fmt.Errorf("%w: job budget exhausted", ErrInvalid)
		}
		if guidance != "" {
			contextText += "\n\nResume guidance from Rori: " + guidance
		}
		if len(contextText) > 64<<10 {
			return fmt.Errorf("%w: continuation context exceeds 64 KiB", ErrInvalid)
		}
		if _, err = tx.Exec(ctx, `INSERT INTO jobs(id,run_id,step,parent_job_id,project_id,objective_id,objective,context,assigned_role,status,success_criteria,allowed_tools,resumes_job_id)
		 VALUES($1,$2,$3,NULL,$4,$5,$6,$7,$8,'queued',$9,$10,$11)`, id, runID, step, project, objectiveID, objective, contextText, role, criteria, jsonBytes(roleAllowedTools(config, role)), previousID); err != nil {
			return err
		}
		return event(ctx, tx, runID, "worker", "job.created", id, map[string]any{"role": role, "resumes_job_id": previousID})
	})
	return id, role, err
}

// SwitchGenerationRoute moves a pending generation to another frozen model
// route with a fresh attempt budget. The compare-and-set on the current route
// makes concurrent deliveries switch at most once.
func (s *Store) SwitchGenerationRoute(ctx context.Context, runID, step, token string, from, to int, reason string) error {
	return s.tx(ctx, func(tx pgx.Tx) error {
		if err := active(ctx, tx, runID); err != nil {
			return err
		}
		if err := closeAttempt(ctx, tx, token, reason); err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, `UPDATE generations SET fallback_index=$3,attempts=0,attempt_token=NULL,attempt_deadline=NULL,error=$5,updated_at=now()
		 WHERE run_id=$1 AND step=$2 AND status='pending' AND fallback_index=$4 AND (attempt_token IS NULL OR attempt_token=$6 OR attempt_deadline<now())`, runID, step, to, from, reason, token)
		if err != nil || tag.RowsAffected() == 0 {
			return err
		}
		return event(ctx, tx, runID, "worker", "model.failover", step, map[string]any{"from_route": from, "to_route": to, "reason": reason})
	})
}

// ParkGeneration suspends a generation whose every route has exhausted its
// quota. The generation returns to its primary route with a fresh attempt
// budget once until passes or an operator resumes the run.
func (s *Store) ParkGeneration(ctx context.Context, runID, step, token, reason string, until time.Time) error {
	return s.tx(ctx, func(tx pgx.Tx) error {
		if err := active(ctx, tx, runID); err != nil {
			return err
		}
		if err := closeAttempt(ctx, tx, token, reason); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE generations SET fallback_index=0,attempts=0,attempt_token=NULL,attempt_deadline=NULL,error=$3,next_attempt_at=$4,updated_at=now()
		 WHERE run_id=$1 AND step=$2 AND status='pending' AND (attempt_token IS NULL OR attempt_token=$5 OR attempt_deadline<now())`, runID, step, reason, until, token); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, "UPDATE runs SET status='waiting_provider',waiting_reason=$2,next_attempt_at=$3,updated_at=now() WHERE id=$1 AND status IN ('queued','running','waiting_provider')", runID, reason, until); err != nil {
			return err
		}
		return event(ctx, tx, runID, "worker", "provider.exhausted", step, map[string]any{"reason": reason, "next_attempt_at": until})
	})
}

func closeAttempt(ctx context.Context, tx pgx.Tx, token, reason string) error {
	if token == "" {
		return nil
	}
	_, err := tx.Exec(ctx, "UPDATE job_attempts SET status='failed',error=$2,finished_at=now(),reserved_usd=0,reserved_tokens=0 WHERE id=$1 AND status='running'", token, reason)
	return err
}

// ResumeRun ends the wait of every parked generation in a run. A parked step
// then retries its primary route immediately.
func (s *Store) ResumeRun(ctx context.Context, runID string) error {
	return s.tx(ctx, func(tx pgx.Tx) error {
		if err := active(ctx, tx, runID); err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, "UPDATE generations SET next_attempt_at=now(),updated_at=now() WHERE run_id=$1 AND status='pending' AND next_attempt_at>now()", runID)
		if err != nil {
			return err
		}
		if _, err = tx.Exec(ctx, "UPDATE runs SET next_attempt_at=now(),updated_at=now() WHERE id=$1 AND status='waiting_provider'", runID); err != nil {
			return err
		}
		return event(ctx, tx, runID, "user", "run.resume_requested", runID, map[string]any{"parked_steps": tag.RowsAffected()})
	})
}

// AgentDevice is the device summary exposed to a specialist.
type AgentDevice struct {
	ID           string     `json:"id"`
	Ref          string     `json:"ref"`
	Name         string     `json:"name"`
	Platform     string     `json:"platform"`
	Capabilities []string   `json:"capabilities"`
	LastSeenAt   *time.Time `json:"last_seen_at"`
}

func (s *Store) AgentDevices(ctx context.Context) ([]AgentDevice, error) {
	devices := []AgentDevice{}
	err := s.tx(ctx, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, "SELECT id,ref,name,platform,capabilities,last_seen_at FROM devices WHERE status='active' ORDER BY name,id LIMIT 50")
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var device AgentDevice
			var capabilities []byte
			if err = rows.Scan(&device.ID, &device.Ref, &device.Name, &device.Platform, &capabilities, &device.LastSeenAt); err != nil {
				return err
			}
			if err = json.Unmarshal(capabilities, &device.Capabilities); err != nil {
				return err
			}
			devices = append(devices, device)
		}
		return rows.Err()
	})
	return devices, normalize(err)
}

// AgentAction is the observable state of a device action a specialist
// requested under one idempotency key.
type AgentAction struct {
	ApprovalID        string
	ApprovalRef       string
	ApprovalStatus    string
	ApprovalCreatedAt *time.Time
	DeviceJob         *DeviceJob
}

// RequestAgentDeviceAction submits a specialist's device action exactly once
// per key. Reads become device jobs immediately; command execution becomes
// an approval proposal attributed to the run's owner, and approving it
// creates the device job under the same key.
// requireApproval routes an action that would otherwise run immediately
// through an approval, as a tool policy may demand.
func (s *Store) RequestAgentDeviceAction(ctx context.Context, runID, jobRef, key string, in DeviceJobInput, justification string, requireApproval bool) (AgentAction, error) {
	in.Key = key
	ctx = WithActor(ctx, "agent:"+jobRef)
	err := s.tx(ctx, func(tx pgx.Tx) error {
		if err := active(ctx, tx, runID); err != nil {
			return err
		}
		var owner string
		var project *string
		if err := tx.QueryRow(ctx, "SELECT s.owner_id,r.project_id FROM runs r JOIN sessions s ON s.id=r.session_id WHERE r.id=$1", runID).Scan(&owner, &project); err != nil {
			return err
		}
		if in.ProjectID == "" && project != nil {
			in.ProjectID = *project
		}
		if in.Action == "command.run" || requireApproval {
			if strings.TrimSpace(justification) == "" {
				justification = "the organization's tool policy requires approval for " + in.Action
			}
			text := fmt.Sprintf("Requested by specialist %s: %s", jobRef, strings.TrimSpace(justification))
			if len(text) > 2048 {
				text = text[:2048]
			}
			_, err := s.requestApprovalTx(ctx, tx, in, owner, text, runID, true)
			return err
		}
		created, err := s.createDeviceJobTx(ctx, tx, in)
		if err != nil {
			return err
		}
		return event(ctx, tx, runID, "worker", "tool.device_job_requested", created.ID, map[string]any{"job_ref": jobRef, "action": in.Action})
	})
	if err != nil {
		return AgentAction{}, err
	}
	return s.AgentDeviceAction(ctx, key)
}

func (s *Store) AgentDeviceAction(ctx context.Context, key string) (AgentAction, error) {
	var action AgentAction
	var deviceJobID string
	err := s.tx(ctx, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, "SELECT id,ref,status,created_at FROM approvals WHERE operation_key=$1", key).
			Scan(&action.ApprovalID, &action.ApprovalRef, &action.ApprovalStatus, &action.ApprovalCreatedAt)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		err = tx.QueryRow(ctx, "SELECT id FROM device_jobs WHERE idempotency_key=$1", key).Scan(&deviceJobID)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		return err
	})
	if err != nil {
		return action, normalize(err)
	}
	if action.ApprovalID == "" && deviceJobID == "" {
		return action, ErrNotFound
	}
	if deviceJobID != "" {
		job, err := s.DeviceJob(ctx, deviceJobID)
		if err != nil {
			return action, err
		}
		action.DeviceJob = &job
	}
	return action, nil
}

// ExpireAgentApproval withdraws a specialist's approval proposal that was not
// decided in time, so a late approval cannot run a command whose result no
// job will read. It reports false when a decision was recorded first.
func (s *Store) ExpireAgentApproval(ctx context.Context, runID, key string) (bool, error) {
	withdrawn := false
	err := s.tx(ctx, func(tx pgx.Tx) error {
		if err := active(ctx, tx, runID); err != nil {
			return err
		}
		var id string
		err := tx.QueryRow(ctx, "UPDATE approvals SET status='denied',decided_at=now(),updated_at=now() WHERE operation_key=$1 AND status='pending' RETURNING id", key).Scan(&id)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		withdrawn = true
		return event(ctx, tx, runID, "worker", "approval.expired", id, map[string]any{"operation_key": key})
	})
	return withdrawn, err
}

// withdrawRunApprovals denies the pending approval proposals of a run's
// specialists when the run ends; nobody remains to read their results.
func withdrawRunApprovals(ctx context.Context, tx pgx.Tx, runID, status string) error {
	rows, err := tx.Query(ctx, "UPDATE approvals SET status='denied',decided_at=now(),updated_at=now() WHERE starts_with(operation_key,$1) AND status='pending' RETURNING id", "jarvis/"+runID+"/")
	if err != nil {
		return err
	}
	var ids []string
	for rows.Next() {
		var id string
		if err = rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		ids = append(ids, id)
	}
	rows.Close()
	if err = rows.Err(); err != nil {
		return err
	}
	for _, id := range ids {
		if err = event(ctx, tx, runID, "worker", "approval.withdrawn", id, map[string]any{"run_status": status}); err != nil {
			return err
		}
	}
	return nil
}
