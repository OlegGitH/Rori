package state

import (
	"context"
	"errors"
	"time"

	rp "github.com/OlegGitH/Rori/internal/runtimeprotocol"
	"github.com/jackc/pgx/v5"
)

type RuntimeFallbackInput struct {
	TargetWorkerID string `json:"target_worker_id"`
	Enabled        bool   `json:"enabled"`
	OnWorkerLoss   bool   `json:"on_worker_loss"`
	Hours          int    `json:"hours"`
	MaxTransfers   int    `json:"max_transfers"`
	BaseVersion    int    `json:"base_version"`
	Key            string `json:"operation_key"`
}

func (in RuntimeFallbackInput) Validate() bool {
	return rp.Reference.MatchString(in.TargetWorkerID) && rp.Reference.MatchString(in.Key) && in.Hours >= 1 && in.Hours <= 7 && in.MaxTransfers >= 1 && in.MaxTransfers <= 50 && in.BaseVersion >= 0
}

type RuntimeFallback struct {
	SourceWorkerID string     `json:"source_worker_id"`
	TargetWorkerID string     `json:"target_worker_id"`
	Enabled        bool       `json:"enabled"`
	OnWorkerLoss   bool       `json:"on_worker_loss"`
	Hours          int        `json:"hours"`
	ExpiresAt      time.Time  `json:"expires_at"`
	MaxTransfers   int        `json:"max_transfers"`
	Transfers      int        `json:"transfers"`
	Version        int        `json:"version"`
	Outcome        string     `json:"outcome"`
	CheckedAt      *time.Time `json:"checked_at"`
}

const runtimeFallbackSelect = `SELECT source_worker_id,target_worker_id,enabled,on_worker_loss,hours,expires_at,max_transfers,transfers,version,outcome,checked_at FROM alien_runtime_fallbacks`

func scanRuntimeFallback(row pgx.Row) (RuntimeFallback, error) {
	var p RuntimeFallback
	err := row.Scan(&p.SourceWorkerID, &p.TargetWorkerID, &p.Enabled, &p.OnWorkerLoss, &p.Hours, &p.ExpiresAt, &p.MaxTransfers, &p.Transfers, &p.Version, &p.Outcome, &p.CheckedAt)
	return p, err
}
func lockRuntimeRouting(ctx context.Context, tx pgx.Tx) error {
	_, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended(jarvis_current_organization()||'/runtime-routing',41))`)
	return err
}
func (s *Store) RuntimeFallbacks(ctx context.Context) ([]RuntimeFallback, error) {
	out := []RuntimeFallback{}
	err := s.tx(ctx, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, runtimeFallbackSelect+` ORDER BY source_worker_id LIMIT 100`)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			p, err := scanRuntimeFallback(rows)
			if err != nil {
				return err
			}
			out = append(out, p)
		}
		return rows.Err()
	})
	return out, err
}
func fallbackCompatible(source, target rp.Worker) bool {
	return source.ID != target.ID && source.AgentID != target.AgentID && source.Runtime != target.Runtime && source.ProjectID != "" && source.ProjectID == target.ProjectID && source.HostRef != "" && source.HostRef == target.HostRef && source.WorkspaceRef == target.WorkspaceRef && target.Model != ""
}
func effectiveRuntimeMode(w rp.Worker) string {
	if w.RequestedMode == "workspace-write" && w.AllowedMode == "workspace-write" {
		return "workspace-write"
	}
	return "read-only"
}
func (s *Store) SaveRuntimeFallback(ctx context.Context, id string, in RuntimeFallbackInput) (RuntimeFallback, error) {
	var out RuntimeFallback
	if !rp.Reference.MatchString(id) || !in.Validate() {
		return out, ErrInvalid
	}
	err := s.tx(ctx, func(tx pgx.Tx) error {
		if err := lockRuntimeRouting(ctx, tx); err != nil {
			return err
		}
		source, err := runtimeWorkerTx(ctx, tx, id)
		if err != nil {
			return err
		}
		target, err := runtimeWorkerTx(ctx, tx, in.TargetWorkerID)
		if err != nil {
			return err
		}
		old, err := scanRuntimeFallback(tx.QueryRow(ctx, runtimeFallbackSelect+` WHERE source_worker_id=$1 FOR UPDATE`, id))
		if err != nil && err != pgx.ErrNoRows {
			return err
		}
		if err == nil {
			var key, hash string
			if err = tx.QueryRow(ctx, `SELECT operation_key,request_hash FROM alien_runtime_fallbacks WHERE source_worker_id=$1`, id).Scan(&key, &hash); err != nil {
				return err
			}
			if key == in.Key {
				if hash != alienHash(in) {
					return ErrConflict
				}
				out = old
				return nil
			}
		}
		if old.Version != in.BaseVersion {
			return &Conflict{Message: "fallback policy changed; reload before saving"}
		}
		if in.Enabled && (!fallbackCompatible(source, target) || effectiveRuntimeMode(source) == "read-only" && effectiveRuntimeMode(target) != "read-only") {
			return &Conflict{Message: "fallback requires another runtime, a pinned target model, and the same project, host, workspace and permission ceiling"}
		}
		if old.Transfers > 0 && (old.TargetWorkerID != in.TargetWorkerID || in.MaxTransfers < old.Transfers) {
			return ErrConflict
		}
		// One-level routes only. No implicit chains, cycles or escalation paths.
		var chain bool
		if err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM alien_runtime_fallbacks WHERE enabled AND (source_worker_id=$2 OR target_worker_id=$1) AND source_worker_id<>$1)`, id, in.TargetWorkerID).Scan(&chain); err != nil {
			return err
		}
		if in.Enabled && chain {
			return &Conflict{Message: "fallback chains and cycles are not allowed"}
		}
		if _, err = tx.Exec(ctx, `INSERT INTO alien_runtime_fallbacks(source_worker_id,target_worker_id,enabled,on_worker_loss,hours,expires_at,max_transfers,operation_key,request_hash,actor)
   VALUES($1,$2,$3,$4,$5,clock_timestamp()+$5::integer*interval '1 hour',$6,$7,$8,$9)
   ON CONFLICT(source_worker_id) DO UPDATE SET target_worker_id=$2,enabled=$3,on_worker_loss=$4,hours=$5,expires_at=LEAST(alien_runtime_fallbacks.expires_at,clock_timestamp()+$5::integer*interval '1 hour'),max_transfers=$6,version=alien_runtime_fallbacks.version+1,operation_key=$7,request_hash=$8,actor=$9,updated_at=now(),outcome=CASE WHEN $3 THEN 'waiting_source' ELSE 'disabled' END`, id, in.TargetWorkerID, in.Enabled, in.OnWorkerLoss, in.Hours, in.MaxTransfers, in.Key, alienHash(in), auditActor(ctx, "user")); err != nil {
			return err
		}
		out, err = scanRuntimeFallback(tx.QueryRow(ctx, runtimeFallbackSelect+` WHERE source_worker_id=$1`, id))
		if err != nil {
			return err
		}
		return event(ctx, tx, "", "user", "alien.fallback_configured", id, out)
	})
	return out, err
}

// TickRuntimeFallbacks is called by per-organization maintenance. Each transfer
// and its entry, budgets, source fence and event commit atomically.
func (s *Store) TickRuntimeFallbacks(ctx context.Context) error {
	var failures []error
	// UI limits must never truncate the scheduler's work. Use keyset pages;
	// a policy enabled behind the cursor is picked up on the next pass.
	after := ""
	for {
		ids := []string{}
		err := s.tx(ctx, func(tx pgx.Tx) error {
			rows, err := tx.Query(ctx, `SELECT source_worker_id FROM alien_runtime_fallbacks WHERE enabled AND source_worker_id>$1 ORDER BY source_worker_id LIMIT 100`, after)
			if err != nil {
				return err
			}
			defer rows.Close()
			for rows.Next() {
				var id string
				if err = rows.Scan(&id); err != nil {
					return err
				}
				ids = append(ids, id)
			}
			return rows.Err()
		})
		if err != nil {
			return errors.Join(append(failures, err)...)
		}
		if len(ids) == 0 {
			break
		}
		for _, id := range ids {
			if err = s.tickRuntimeFallback(ctx, id); err != nil {
				failures = append(failures, err)
			}
		}
		after = ids[len(ids)-1]
	}
	return errors.Join(failures...)
}
func (s *Store) tickRuntimeFallback(ctx context.Context, id string) error {
	return s.tx(ctx, func(tx pgx.Tx) error {
		if err := lockRuntimeRouting(ctx, tx); err != nil {
			return err
		}
		p, err := scanRuntimeFallback(tx.QueryRow(ctx, runtimeFallbackSelect+` WHERE source_worker_id=$1 FOR UPDATE`, id))
		if err != nil {
			return err
		}
		if !p.Enabled {
			return nil
		}
		source, err := runtimeWorkerTx(ctx, tx, id)
		if err != nil {
			return err
		}
		target, err := runtimeWorkerTx(ctx, tx, p.TargetWorkerID)
		if err != nil {
			return err
		}
		// Same order as guest progress/revocation: agents, workers, then task.
		rows, err := tx.Query(ctx, `SELECT id FROM alien_agents WHERE id IN ($1,$2) ORDER BY id FOR UPDATE`, source.AgentID, target.AgentID)
		if err != nil {
			return err
		}
		rows.Close()
		if rows.Err() != nil {
			return rows.Err()
		}
		rows, err = tx.Query(ctx, `SELECT id FROM alien_runtime_workers WHERE id IN ($1,$2) ORDER BY id FOR UPDATE`, id, p.TargetWorkerID)
		if err != nil {
			return err
		}
		rows.Close()
		if rows.Err() != nil {
			return rows.Err()
		}
		source, err = runtimeWorkerTx(ctx, tx, id)
		if err != nil {
			return err
		}
		target, err = runtimeWorkerTx(ctx, tx, p.TargetWorkerID)
		if err != nil {
			return err
		}
		outcome, err := fallbackReadiness(ctx, tx, p, source, target)
		if err != nil {
			return err
		}
		if outcome == "" {
			outcome, err = transferRuntimeFallback(ctx, tx, p, source, target)
			if err != nil {
				return err
			}
		}
		if _, err = tx.Exec(ctx, `UPDATE alien_runtime_fallbacks SET outcome=$2,checked_at=now() WHERE source_worker_id=$1`, id, outcome); err != nil {
			return err
		}
		if p.Outcome != outcome {
			return event(ctx, tx, "", "system", "alien.fallback_state", id, map[string]string{"outcome": outcome})
		}
		return nil
	})
}
func fallbackReadiness(ctx context.Context, tx pgx.Tx, p RuntimeFallback, source, target rp.Worker) (string, error) {
	var now time.Time
	if err := tx.QueryRow(ctx, `SELECT clock_timestamp()`).Scan(&now); err != nil {
		return "", err
	}
	if !now.Before(p.ExpiresAt) {
		return "expired", nil
	}
	if p.Transfers >= p.MaxTransfers {
		return "transfer_limit", nil
	}
	if !fallbackCompatible(source, target) || effectiveRuntimeMode(source) == "read-only" && effectiveRuntimeMode(target) != "read-only" {
		return "incompatible_worker", nil
	}
	if source.DesiredState != "running" {
		return "source_paused_or_stopped", nil
	}
	var authorized bool
	if err := tx.QueryRow(ctx, `SELECT count(*)=2 FROM alien_runtime_workers w JOIN alien_agents a ON a.id=w.agent_id JOIN alien_tokens t ON t.id=w.credential_id WHERE w.id IN ($1,$2) AND a.status='active' AND t.revoked_at IS NULL AND t.expires_at>clock_timestamp() AND (SELECT count(*) FROM alien_agent_projects WHERE agent_id=a.id)=1`, source.ID, target.ID).Scan(&authorized); err != nil {
		return "", err
	}
	if !authorized {
		return "credential_or_grant_unavailable", nil
	}
	if target.DesiredState != "running" || target.ObservedState != "ready" || target.QuotaBlocked || now.Sub(target.LastSeen) > 45*time.Second || target.CurrentAttemptID != nil {
		return "waiting_target", nil
	}
	if target.DeadlineAt != nil && !now.Before(*target.DeadlineAt) {
		return "target_window_ended", nil
	}
	return "", nil
}
func transferRuntimeFallback(ctx context.Context, tx pgx.Tx, p RuntimeFallback, source, target rp.Worker) (string, error) {
	// Quota requires a saved quota checkpoint and a released task; lost workers
	// require BOTH process and task leases to expire. Never steal a live writer.
	var task, attempt, reason string
	err := tx.QueryRow(ctx, `SELECT t.id,a.id,CASE WHEN a.status='quota' AND $3 AND t.status='queued' AND w.current_attempt_id IS NULL THEN 'quota' ELSE 'worker_lost' END
 FROM alien_tasks t JOIN alien_runtime_task_budgets b ON b.task_id=t.id
 JOIN LATERAL(SELECT id,status,worker_id FROM alien_runtime_attempts WHERE task_id=t.id ORDER BY started_at DESC,id DESC LIMIT 1)a ON a.worker_id=$1
 JOIN alien_runtime_workers w ON w.id=$1
 WHERE t.agent_id=$2 AND t.status IN ('queued','running') AND NOT b.fallback_used AND b.deadline_at>clock_timestamp()
 AND (b.bound_worker_id IS NULL OR b.bound_worker_id=$1)
 AND (SELECT count(*) FROM alien_runtime_attempts WHERE task_id=t.id)<b.max_chunks
 AND ((a.status='quota' AND $3 AND t.status='queued' AND w.current_attempt_id IS NULL)
 OR ($4 AND a.status IN ('running','interrupted') AND w.instance_until<=clock_timestamp() AND t.lease_until<=clock_timestamp()))
 ORDER BY t.created_at,t.id LIMIT 1 FOR UPDATE OF t,b`, source.ID, source.AgentID, source.QuotaBlocked, p.OnWorkerLoss).Scan(&task, &attempt, &reason)
	if err == pgx.ErrNoRows {
		return "waiting_source", nil
	}
	if err != nil {
		return "", err
	}
	if err = runtimeCapacityForHandover(ctx, tx, target, task, source.ID); err != nil {
		if errors.Is(err, ErrConflict) {
			return "target_capacity", nil
		}
		return "", err
	}
	// An immutable bridge references the original checkpoint, not a native session
	// replay in another provider. A manifest is required even after a crash.
	var checkpoint string
	if err = tx.QueryRow(ctx, `SELECT id FROM alien_entries WHERE task_id=$1 AND payload->'runtime_manifest'->>'attempt_id'=$2 ORDER BY created_at DESC,id DESC LIMIT 1`, task, attempt).Scan(&checkpoint); err == pgx.ErrNoRows {
		return "checkpoint_missing", nil
	}
	if err != nil {
		return "", err
	}
	payload := map[string]any{"source_worker_id": source.ID, "target_worker_id": target.ID, "agent_id": target.AgentID, "expected_agent_id": source.AgentID, "reason": reason, "checkpoint_id": checkpoint, "policy_version": p.Version, "automatic": true, "note": "Continue the same task and shared workspace from persisted entries. Original deadline, chunks and permission ceiling remain binding."}
	key := "fallback/" + task
	if _, err = tx.Exec(ctx, `INSERT INTO alien_entries(id,task_id,kind,operation_key,request_hash,payload,actor) VALUES($1,$2,'handover',$3,$4,$5,'system:runtime-fallback')`, ID(), task, key, alienHash(payload), jsonBytes(payload)); err != nil {
		return "", err
	}
	if _, err = tx.Exec(ctx, `UPDATE alien_runtime_task_budgets SET fallback_used=true,bound_worker_id=$2 WHERE task_id=$1`, task, target.ID); err != nil {
		return "", err
	}
	if _, err = tx.Exec(ctx, `UPDATE alien_runtime_attempts SET status='interrupted',finished_at=now() WHERE id=$1 AND status='running'`, attempt); err != nil {
		return "", err
	}
	if _, err = tx.Exec(ctx, `UPDATE alien_runtime_workers SET current_task_id=NULL,current_attempt_id=NULL WHERE id=$1 AND current_task_id=$2`, source.ID, task); err != nil {
		return "", err
	}
	if _, err = tx.Exec(ctx, `UPDATE alien_tasks SET agent_id=$2,status='queued',lease_token=NULL,lease_until=NULL,credential_id=NULL,updated_at=now() WHERE id=$1`, task, target.AgentID); err != nil {
		return "", err
	}
	if _, err = tx.Exec(ctx, `UPDATE alien_runtime_fallbacks SET transfers=transfers+1 WHERE source_worker_id=$1`, source.ID); err != nil {
		return "", err
	}
	return "transferred", event(ctx, tx, "", "system", "alien.fallback_transferred", task, payload)
}
