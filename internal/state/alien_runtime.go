package state

import (
	"context"
	"crypto/sha256"

	rp "github.com/OlegGitH/Rori/internal/runtimeprotocol"
	"github.com/jackc/pgx/v5"
)

const runtimeWorkerSelect = `SELECT COALESCE((SELECT project_id FROM alien_agent_projects WHERE agent_id=w.agent_id ORDER BY project_id LIMIT 1),''),(SELECT COALESCE(sum((manifest->>'tokens_observed')::bigint),0) FROM alien_runtime_attempts WHERE worker_id=w.id),(SELECT count(*) FROM alien_runtime_attempts WHERE worker_id=w.id AND manifest->>'tokens_observed' IS NOT NULL)::int,w.quota_blocked,w.id,w.agent_id,a.name,w.runtime,w.version,w.model,w.host_ref,w.account_ref,w.workspace_ref,w.requested_mode,w.allowed_mode,w.hours,w.max_tasks,w.max_chunks,w.chunk_minutes,w.desired_state,w.observed_state,w.waiting_reason,w.policy_version,w.retry_version,w.last_seen,w.started_at,w.deadline_at,w.current_task_id,w.current_attempt_id,w.quota_until,(SELECT count(DISTINCT task_id) FROM alien_runtime_attempts WHERE worker_id=w.id)::int FROM alien_runtime_workers w JOIN alien_agents a ON a.id=w.agent_id`

func scanRuntimeWorker(row pgx.Row) (rp.Worker, error) {
	var w rp.Worker
	err := row.Scan(&w.ProjectID, &w.ObservedTokensTotal, &w.ObservedTokenChunks, &w.QuotaBlocked, &w.ID, &w.AgentID, &w.Name, &w.Runtime, &w.Version, &w.Model, &w.HostRef, &w.AccountRef, &w.WorkspaceRef, &w.RequestedMode, &w.AllowedMode, &w.Hours, &w.MaxTasks, &w.MaxChunks, &w.ChunkMinutes, &w.DesiredState, &w.ObservedState, &w.WaitingReason, &w.PolicyVersion, &w.RetryVersion, &w.LastSeen, &w.StartedAt, &w.DeadlineAt, &w.CurrentTaskID, &w.CurrentAttemptID, &w.QuotaUntil, &w.TasksStarted)
	return w, err
}
func (s *Store) RuntimeWorkers(ctx context.Context) ([]rp.Worker, error) {
	out := []rp.Worker{}
	err := s.tx(ctx, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, runtimeWorkerSelect+" ORDER BY w.last_seen DESC LIMIT 100")
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			w, e := scanRuntimeWorker(rows)
			if e != nil {
				return e
			}
			out = append(out, w)
		}
		return rows.Err()
	})
	return out, err
}
func runtimeWorkerTx(ctx context.Context, tx pgx.Tx, id string) (rp.Worker, error) {
	return scanRuntimeWorker(tx.QueryRow(ctx, runtimeWorkerSelect+" WHERE w.id=$1", id))
}
func runtimeDigest(instance string) []byte {
	digest := sha256.Sum256([]byte(instance))
	return digest[:]
}
func lockRuntimeInstance(ctx context.Context, tx pgx.Tx, identity AlienIdentity, id, instance string) error {
	if _, err := lockAlienGuest(ctx, tx, identity); err != nil {
		return err
	}
	var valid bool
	if err := tx.QueryRow(ctx, `SELECT agent_id=$2 AND credential_id=$3 AND instance_hash=$4 AND instance_until>clock_timestamp() FROM alien_runtime_workers WHERE id=$1 FOR UPDATE`, id, identity.AgentID, identity.CredentialID, runtimeDigest(instance)).Scan(&valid); err != nil {
		return err
	}
	if !valid {
		return ErrConflict
	}
	return nil
}
func (s *Store) RegisterRuntime(ctx context.Context, identity AlienIdentity, in rp.Registration) (rp.Worker, error) {
	var out rp.Worker
	if err := in.Validate(); err != nil {
		return out, ErrInvalid
	}
	err := s.tx(ctx, func(tx pgx.Tx) error {
		if _, err := lockAlienGuest(ctx, tx, identity); err != nil {
			return err
		}
		var projects int
		if err := tx.QueryRow(ctx, "SELECT count(*) FROM alien_agent_projects WHERE agent_id=$1", identity.AgentID).Scan(&projects); err != nil {
			return err
		}
		if projects != 1 {
			return &Conflict{Message: "register one scoped guest per project and workspace"}
		}
		var provider string
		if err := tx.QueryRow(ctx, "SELECT provider FROM alien_agents WHERE id=$1", identity.AgentID).Scan(&provider); err != nil {
			return err
		}
		if provider != rp.Provider(in.Runtime) {
			return ErrInvalid
		}
		// ID-level serialization also protects initial registration races between processes.
		if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1,17))", in.ID); err != nil {
			return err
		}
		var oldInstance []byte
		var valid, matching bool
		err := tx.QueryRow(ctx, `SELECT instance_hash,instance_until>clock_timestamp(),agent_id=$2 AND runtime=$3 AND account_ref=$4 AND workspace_ref=$5 AND requested_mode=$6 AND hours=$7 AND max_tasks=$8 AND max_chunks=$9 AND chunk_minutes=$10 AND (model=$11 OR (model='' AND host_ref='')) AND (host_ref='' OR host_ref=$12) FROM alien_runtime_workers WHERE id=$1 FOR UPDATE`, in.ID, identity.AgentID, in.Runtime, in.AccountRef, in.WorkspaceRef, in.RequestedMode, in.Hours, in.MaxTasks, in.MaxChunks, in.ChunkMinutes, in.Model, in.HostRef).Scan(&oldInstance, &valid, &matching)
		if err == nil {
			if !matching {
				return ErrConflict
			}
			same := string(oldInstance) == string(runtimeDigest(in.Instance))
			if valid && !same {
				return &Conflict{Message: "worker process lease is still active"}
			}
			if !same {
				if _, err = tx.Exec(ctx, `UPDATE alien_runtime_attempts SET status='interrupted',finished_at=now() WHERE id=(SELECT current_attempt_id FROM alien_runtime_workers WHERE id=$1) AND status='running'`, in.ID); err != nil {
					return err
				}
				if _, err = tx.Exec(ctx, "UPDATE alien_runtime_workers SET current_task_id=NULL,current_attempt_id=NULL WHERE id=$1", in.ID); err != nil {
					return err
				}
			}
			if _, err = tx.Exec(ctx, `UPDATE alien_runtime_workers SET credential_id=$2,version=$3,instance_hash=$4,instance_until=clock_timestamp()+interval '90 seconds',last_seen=now(),observed_state=$5,host_ref=$6,model=$7 WHERE id=$1`, in.ID, identity.CredentialID, in.Version, runtimeDigest(in.Instance), in.AuthState, in.HostRef, in.Model); err != nil {
				return err
			}
		} else if err == pgx.ErrNoRows {
			if _, err = tx.Exec(ctx, `INSERT INTO alien_runtime_workers(id,agent_id,credential_id,runtime,version,account_ref,workspace_ref,requested_mode,hours,max_tasks,max_chunks,chunk_minutes,instance_hash,instance_until,observed_state,model,host_ref) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,clock_timestamp()+interval '90 seconds',$14,$15,$16)`, in.ID, identity.AgentID, identity.CredentialID, in.Runtime, in.Version, in.AccountRef, in.WorkspaceRef, in.RequestedMode, in.Hours, in.MaxTasks, in.MaxChunks, in.ChunkMinutes, runtimeDigest(in.Instance), in.AuthState, in.Model, in.HostRef); err != nil {
				return err
			}
			if err = event(ctx, tx, "", "user", "alien.runtime_registered", in.ID, map[string]string{"agent_id": identity.AgentID, "runtime": in.Runtime, "auth_state": in.AuthState}); err != nil {
				return err
			}
		} else {
			return err
		}
		out, err = runtimeWorkerTx(ctx, tx, in.ID)
		return err
	})
	return out, err
}
func (s *Store) ControlRuntime(ctx context.Context, id, action string) error {
	return s.tx(ctx, func(tx pgx.Tx) error {
		var state string
		if err := tx.QueryRow(ctx, "SELECT desired_state FROM alien_runtime_workers WHERE id=$1 FOR UPDATE", id).Scan(&state); err != nil {
			return err
		}
		var query string
		switch action {
		case "pause":
			query = "UPDATE alien_runtime_workers SET desired_state='paused' WHERE id=$1"
		case "stop":
			query = "UPDATE alien_runtime_workers SET desired_state='stopped' WHERE id=$1"
		case "resume":
			query = "UPDATE alien_runtime_workers SET desired_state='running' WHERE id=$1 AND (deadline_at IS NULL OR deadline_at>clock_timestamp())"
		case "allow-edits":
			query = "UPDATE alien_runtime_workers SET allowed_mode='workspace-write',policy_version=policy_version+1 WHERE id=$1"
		case "read-only":
			query = "UPDATE alien_runtime_workers SET allowed_mode='read-only',policy_version=policy_version+1 WHERE id=$1"
		case "retry":
			if _, err := tx.Exec(ctx, `UPDATE alien_runtime_workers SET quota_blocked=false,quota_until=NULL,observed_state='ready',waiting_reason='',retry_version=retry_version+1 WHERE (runtime,account_ref)=(SELECT runtime,account_ref FROM alien_runtime_workers WHERE id=$1) AND quota_blocked`, id); err != nil {
				return err
			}
			query = "UPDATE alien_runtime_workers SET waiting_reason='',retry_version=retry_version+1 WHERE id=$1"
		default:
			return ErrInvalid
		}
		result, err := tx.Exec(ctx, query, id)
		if err != nil {
			return err
		}
		if result.RowsAffected() == 0 {
			return &Conflict{Message: "worker admission window has ended; create a new local configuration"}
		}
		return event(ctx, tx, "", "user", "alien.runtime_"+action, id, map[string]string{"action": action})
	})
}
func (s *Store) PulseRuntime(ctx context.Context, identity AlienIdentity, id string, in rp.Pulse) (rp.Worker, error) {
	var out rp.Worker
	if !in.Validate() {
		return out, ErrInvalid
	}
	err := s.tx(ctx, func(tx pgx.Tx) error {
		if err := lockRuntimeInstance(ctx, tx, identity, id, in.Instance); err != nil {
			return err
		}
		current, err := runtimeWorkerTx(ctx, tx, id)
		if err != nil {
			return err
		}
		if current.CurrentTaskID != nil && !in.Release {
			if in.AttemptID == "" || current.CurrentAttemptID == nil || in.AttemptID != *current.CurrentAttemptID {
				return ErrConflict
			}
			if err = validateAlienLease(ctx, tx, identity, *current.CurrentTaskID, in.TaskLease); err != nil {
				return err
			}
			if _, err = tx.Exec(ctx, "UPDATE alien_tasks SET lease_until=clock_timestamp()+interval '5 minutes' WHERE id=$1", *current.CurrentTaskID); err != nil {
				return err
			}
		}
		if in.Release && current.CurrentAttemptID != nil {
			if in.AttemptID != *current.CurrentAttemptID {
				return ErrConflict
			}
			if _, err = tx.Exec(ctx, `UPDATE alien_runtime_attempts SET status='interrupted',finished_at=now() WHERE id=$1 AND status='running'`, in.AttemptID); err != nil {
				return err
			}
			if current.CurrentTaskID != nil {
				// Never reopen an accepted, reviewed, canceled or successor-owned task.
				if _, err = tx.Exec(ctx, `UPDATE alien_tasks SET status='queued',lease_token=NULL,lease_until=NULL,credential_id=NULL WHERE id=$1 AND agent_id=$2 AND status='running' AND lease_token=$3 AND credential_id=$4`, *current.CurrentTaskID, identity.AgentID, in.TaskLease, identity.CredentialID); err != nil {
					return err
				}
			}
		}
		if _, err = tx.Exec(ctx, `UPDATE alien_runtime_workers SET observed_state=CASE WHEN retry_version=$6 THEN $2 ELSE observed_state END,waiting_reason=CASE WHEN retry_version=$6 THEN $3 ELSE waiting_reason END,last_seen=now(),instance_until=CASE WHEN $2 IN ('stopped','needs_sign_in','missing_cli','unsupported_version','window_complete') THEN clock_timestamp() ELSE clock_timestamp()+interval '90 seconds' END,quota_until=CASE WHEN retry_version=$6 AND $2='waiting_quota' THEN $4 ELSE quota_until END,quota_blocked=CASE WHEN retry_version<>$6 THEN quota_blocked WHEN $2='waiting_quota' THEN true WHEN quota_until<=clock_timestamp() THEN false ELSE quota_blocked END,current_task_id=CASE WHEN $5 THEN NULL ELSE current_task_id END,current_attempt_id=CASE WHEN $5 THEN NULL ELSE current_attempt_id END WHERE id=$1`, id, in.State, in.Reason, in.QuotaUntil, in.Release, in.RetryVersion); err != nil {
			return err
		}
		if current.ObservedState != in.State || current.WaitingReason != in.Reason {
			if err = event(ctx, tx, "", "user", "alien.runtime_state", id, map[string]string{"state": in.State, "reason": in.Reason}); err != nil {
				return err
			}
		}
		out, err = runtimeWorkerTx(ctx, tx, id)
		return err
	})
	return out, err
}

// RuntimeClaim binds account, workspace, process and existing Alien task leases in one transaction.
type RuntimeClaim struct {
	AttemptID string     `json:"attempt_id"`
	Worker    rp.Worker  `json:"worker"`
	Claim     AlienClaim `json:"claim"`
}

func (s *Store) ClaimRuntimeTask(ctx context.Context, identity AlienIdentity, id string, in rp.ClaimInput) (RuntimeClaim, error) {
	var out RuntimeClaim
	if !rp.Reference.MatchString(in.Instance) || !rp.Reference.MatchString(in.TaskID) || !rp.Reference.MatchString(in.Key) {
		return out, ErrInvalid
	}
	err := s.tx(ctx, func(tx pgx.Tx) error {
		if err := lockRuntimeRouting(ctx, tx); err != nil {
			return err
		}
		if err := lockRuntimeInstance(ctx, tx, identity, id, in.Instance); err != nil {
			return err
		}
		worker, err := runtimeWorkerTx(ctx, tx, id)
		if err != nil {
			return err
		}
		// Lock both coordination keys before observing another worker. Aliases are organization scoped and user maintained.
		for _, key := range []string{"account/" + worker.Runtime + "/" + worker.AccountRef, "workspace/" + worker.WorkspaceRef} {
			if _, err = tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtextextended(jarvis_current_organization()||$1,19))", key); err != nil {
				return err
			}
		}
		var existing, task string
		err = tx.QueryRow(ctx, "SELECT id,task_id FROM alien_runtime_attempts WHERE worker_id=$1 AND operation_key=$2", id, in.Key).Scan(&existing, &task)
		if err == nil {
			if task != in.TaskID || worker.CurrentAttemptID == nil || *worker.CurrentAttemptID != existing {
				return ErrConflict
			}
			out.AttemptID = existing
			out.Worker = worker
			var claim AlienClaim
			claim.Task, err = scanAlienTask(tx.QueryRow(ctx, alienTaskSelect+" WHERE id=$1 AND agent_id=$2", task, identity.AgentID))
			if err != nil {
				return err
			}
			if err = tx.QueryRow(ctx, "SELECT lease_token FROM alien_tasks WHERE id=$1 AND status='running' AND lease_until>clock_timestamp() AND credential_id=$2", task, identity.CredentialID).Scan(&claim.Lease); err != nil {
				return err
			}
			claim.Entries, err = alienEntries(ctx, tx, task)
			if err != nil {
				return err
			}
			claim.ProjectContext, err = alienProjectBundle(ctx, tx, claim.Task.ProjectID)
			out.Claim = claim
			return err
		}
		if err != pgx.ErrNoRows {
			return err
		}
		var boundTask string
		if err = tx.QueryRow(ctx, `SELECT id FROM alien_tasks WHERE id=$1 AND agent_id=$2`, in.TaskID, identity.AgentID).Scan(&boundTask); err != nil {
			return err
		}
		if _, err = tx.Exec(ctx, `INSERT INTO alien_runtime_task_budgets(task_id,max_chunks,deadline_at,mode)
 SELECT $1,$2,COALESCE(deadline_at,clock_timestamp()+hours*interval '1 hour'),CASE WHEN requested_mode='workspace-write' AND allowed_mode='workspace-write' THEN 'workspace-write' ELSE 'read-only' END FROM alien_runtime_workers WHERE id=$3
 ON CONFLICT(task_id) DO NOTHING`, in.TaskID, worker.MaxChunks, id); err != nil {
			return err
		}
		if err = runtimeCapacity(ctx, tx, worker, in.TaskID); err != nil {
			return err
		}
		claim, err := claimAlienTaskTx(ctx, tx, identity, in.TaskID)
		if err != nil {
			return err
		}
		attempt := ID()
		if _, err = tx.Exec(ctx, "INSERT INTO alien_runtime_attempts(id,worker_id,task_id,operation_key) VALUES($1,$2,$3,$4)", attempt, id, in.TaskID, in.Key); err != nil {
			return err
		}
		if _, err = tx.Exec(ctx, `UPDATE alien_runtime_workers SET current_task_id=$2,current_attempt_id=$3,observed_state='working',waiting_reason='',started_at=COALESCE(started_at,clock_timestamp()),deadline_at=COALESCE(deadline_at,clock_timestamp()+hours*interval '1 hour') WHERE id=$1`, id, in.TaskID, attempt); err != nil {
			return err
		}
		out.Claim = claim
		out.AttemptID = attempt
		out.Worker, err = runtimeWorkerTx(ctx, tx, id)
		if err != nil {
			return err
		}
		return event(ctx, tx, "", "user", "alien.runtime_chunk_started", attempt, map[string]string{"worker_id": id, "task_id": in.TaskID, "runtime": worker.Runtime})
	})
	return out, err
}
func runtimeCapacity(ctx context.Context, tx pgx.Tx, w rp.Worker, task string) error {
	return runtimeCapacityForHandover(ctx, tx, w, task, "")
}

// Only the policy scheduler substitutes its fenced source during preflight.
func runtimeCapacityForHandover(ctx context.Context, tx pgx.Tx, w rp.Worker, task, source string) error {
	var budgetOK bool
	if err := tx.QueryRow(ctx, `SELECT deadline_at>clock_timestamp() AND (bound_worker_id IS NULL OR bound_worker_id=$4 OR ($5<>'' AND bound_worker_id=$5)) AND (mode='workspace-write' OR NOT ($2='workspace-write' AND $3='workspace-write')) AND (SELECT count(*) FROM alien_runtime_attempts WHERE task_id=$1)<max_chunks FROM alien_runtime_task_budgets WHERE task_id=$1`, task, w.RequestedMode, w.AllowedMode, w.ID, source).Scan(&budgetOK); err != nil {
		return err
	}
	if !budgetOK {
		return &Conflict{Message: "designated continuation worker, original task deadline, chunk budget or permission ceiling required"}
	}
	var allowed bool
	if err := tx.QueryRow(ctx, `SELECT desired_state='running' AND observed_state NOT IN ('needs_sign_in','missing_cli','unsupported_version') AND (deadline_at IS NULL OR deadline_at>clock_timestamp()) AND (current_attempt_id IS NULL OR instance_until<=clock_timestamp()) FROM alien_runtime_workers WHERE id=$1`, w.ID).Scan(&allowed); err != nil {
		return err
	}
	if !allowed {
		return &Conflict{Message: "worker paused, busy, expired or requires sign-in"}
	}
	var busy, quota bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM alien_runtime_workers WHERE id<>$1 AND instance_until>clock_timestamp() AND current_attempt_id IS NOT NULL AND (workspace_ref=$2 OR (runtime=$3 AND account_ref=$4))),EXISTS(SELECT 1 FROM alien_runtime_workers WHERE runtime=$3 AND account_ref=$4 AND quota_blocked AND (quota_until IS NULL OR quota_until>clock_timestamp()))`, w.ID, w.WorkspaceRef, w.Runtime, w.AccountRef).Scan(&busy, &quota); err != nil {
		return err
	}
	if busy || quota {
		return &Conflict{Message: "account/workspace busy or waiting for quota"}
	}
	var tasks, chunks int
	var seen bool
	if err := tx.QueryRow(ctx, `SELECT (SELECT count(DISTINCT task_id) FROM alien_runtime_attempts WHERE worker_id=$1), (SELECT count(*) FROM alien_runtime_attempts WHERE task_id=$2),EXISTS(SELECT 1 FROM alien_runtime_attempts WHERE worker_id=$1 AND task_id=$2)`, w.ID, task).Scan(&tasks, &chunks, &seen); err != nil {
		return err
	}
	if (!seen && tasks >= w.MaxTasks) || chunks >= w.MaxChunks {
		return &Conflict{Message: "finite task or chunk budget exhausted"}
	}
	return nil
}
func validateRuntimeProgress(ctx context.Context, tx pgx.Tx, identity AlienIdentity, task, kind string, m *rp.Manifest) error {
	if (kind == "report") != (m.Phase == "completed") {
		return ErrInvalid
	}
	var valid bool
	if err := tx.QueryRow(ctx, `SELECT w.agent_id=$3 AND w.credential_id=$4 AND w.instance_until>clock_timestamp() AND w.current_attempt_id=$2 AND w.current_task_id=$5 AND w.runtime=$6 AND w.workspace_ref=$7 AND w.policy_version=$8 AND a.task_id=$5 AND a.status='running' FROM alien_runtime_workers w JOIN alien_runtime_attempts a ON a.worker_id=w.id AND a.id=$2 WHERE w.id=$1 FOR UPDATE OF w,a`, m.WorkerID, m.AttemptID, identity.AgentID, identity.CredentialID, task, m.Runtime, m.WorkspaceRef, m.PolicyVersion).Scan(&valid); err != nil {
		return err
	}
	if !valid {
		return ErrConflict
	}
	status := m.Phase
	if status == "started" || status == "progress" {
		status = "running"
	}
	if _, err := tx.Exec(ctx, "UPDATE alien_runtime_attempts SET status=$2,manifest=$3,finished_at=CASE WHEN $2='running' THEN NULL ELSE now() END WHERE id=$1", m.AttemptID, status, jsonBytes(m)); err != nil {
		return err
	}
	return nil
}
