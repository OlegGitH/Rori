package state

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// BatchInput is an explicit finite selection, not authority to discover or execute arbitrary work.
type BatchInput struct {
	Title          string   `json:"title"`
	Mode           string   `json:"mode"`
	Hours          int      `json:"hours"`
	Concurrency    int      `json:"concurrency"`
	PauseOnFailure bool     `json:"pause_on_failure"`
	WorkIDs        []string `json:"work_ids"`
	Key            string   `json:"-"`
}

func (in BatchInput) Validate() error {
	if strings.TrimSpace(in.Title) == "" || len(in.Title) > 160 || in.Key == "" || len(in.Key) > 200 || len(in.WorkIDs) < 1 || len(in.WorkIDs) > 50 || in.Concurrency < 1 || in.Concurrency > 3 {
		return fmt.Errorf("%w: title, key, 1–50 tasks and concurrency 1–3 are required", ErrInvalid)
	}
	if (in.Mode != "chunk" && in.Mode != "window") || (in.Mode == "chunk" && in.Hours != 0) || (in.Mode == "window" && (in.Hours < 1 || in.Hours > 7)) {
		return fmt.Errorf("%w: choose a chunk or a 1–7 hour window", ErrInvalid)
	}
	seen := map[string]bool{}
	for _, id := range in.WorkIDs {
		if id == "" || seen[id] {
			return fmt.Errorf("%w: task identifiers must be unique", ErrInvalid)
		}
		seen[id] = true
	}
	return nil
}

type ExecutionBatch struct {
	RecordedTokens   int64   `json:"recorded_tokens"`
	RecordedCostUSD  float64 `json:"recorded_cost_usd"`
	UnpricedAttempts int64   `json:"unpriced_attempts"`

	ID             string      `json:"id"`
	Title          string      `json:"title"`
	Mode           string      `json:"mode"`
	Hours          int         `json:"hours"`
	Concurrency    int         `json:"concurrency"`
	PauseOnFailure bool        `json:"pause_on_failure"`
	Status         string      `json:"status"`
	CreatedBy      string      `json:"created_by"`
	StartedAt      *time.Time  `json:"started_at"`
	DeadlineAt     *time.Time  `json:"deadline_at"`
	LastError      string      `json:"last_error"`
	CreatedAt      time.Time   `json:"created_at"`
	Items          []BatchItem `json:"items"`
}
type BatchItem struct {
	WorkID string  `json:"work_id"`
	Ref    string  `json:"ref"`
	Title  string  `json:"title"`
	RunID  *string `json:"run_id"`
	Status string  `json:"status"`
}

func (s *Store) CreateExecutionBatch(ctx context.Context, in BatchInput) (ExecutionBatch, error) {
	if err := in.Validate(); err != nil {
		return ExecutionBatch{}, err
	}
	digest := sha256.Sum256(jsonBytes(in))
	fingerprint := hex.EncodeToString(digest[:])
	id := ID()
	key := actorUserID(ctx) + ":" + in.Key
	err := s.tx(ctx, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1,0))", key); err != nil {
			return err
		}
		// Bound open queues and serialize reservation creation within an organization.
		if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtextextended('execution-batches:'||jarvis_current_organization(),0))"); err != nil {
			return err
		}
		var oldHash string
		err := tx.QueryRow(ctx, "SELECT id,request_hash FROM execution_batches WHERE operation_key=$1", key).Scan(&id, &oldHash)
		if err == nil {
			if oldHash != fingerprint {
				return &Conflict{Message: "idempotency key was used for different content"}
			}
			return nil
		}
		if err != pgx.ErrNoRows {
			return err
		}
		var open int
		if err = tx.QueryRow(ctx, "SELECT count(*) FROM execution_batches WHERE status IN ('running','paused')").Scan(&open); err != nil {
			return err
		}
		if open >= 10 {
			return &Conflict{Message: "at most ten open queues per organization; stop an unused queue first"}
		}
		if _, err = tx.Exec(ctx, `INSERT INTO execution_batches(id,title,mode,hours,concurrency,pause_on_failure,created_by,operation_key,request_hash) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9)`, id, in.Title, in.Mode, in.Hours, in.Concurrency, in.PauseOnFailure, actorUserID(ctx), key, fingerprint); err != nil {
			return err
		}
		for index, work := range in.WorkIDs {
			var kind string
			var run *string
			if err = tx.QueryRow(ctx, "SELECT kind,run_id FROM work_items WHERE id=$1 FOR UPDATE", work).Scan(&kind, &run); err != nil {
				return err
			}
			if (kind != "task" && kind != "subtask") || run != nil {
				return &Conflict{Message: "select only unlaunched tasks or subtasks"}
			}
			var reserved bool
			if err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM execution_batch_items i JOIN execution_batches b ON b.id=i.batch_id WHERE i.work_id=$1 AND i.run_id IS NULL AND b.status IN ('paused','running'))`, work).Scan(&reserved); err != nil {
				return err
			}
			if reserved {
				return &Conflict{Message: "task already belongs to an open queue"}
			}
			var assigned bool
			if err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM alien_tasks WHERE (work_id=$1 OR work_id=(SELECT parent_id FROM work_items WHERE id=$1)) AND status<>'canceled')`, work).Scan(&assigned); err != nil {
				return err
			}
			if assigned {
				return &Conflict{Message: "task is already assigned to an Alien Agent or awaiting review"}
			}
			if _, err = tx.Exec(ctx, `INSERT INTO execution_batch_items(batch_id,position,work_id) VALUES($1,$2,$3)`, id, index+1, work); err != nil {
				return err
			}
		}
		return event(ctx, tx, "", "user", "execution_batch.created", id, map[string]any{"mode": in.Mode, "hours": in.Hours, "tasks": len(in.WorkIDs), "concurrency": in.Concurrency})
	})
	if err != nil {
		return ExecutionBatch{}, err
	}
	return s.ExecutionBatch(ctx, id)
}
func (s *Store) ExecutionBatches(ctx context.Context) ([]ExecutionBatch, error) {
	result := []ExecutionBatch{}
	err := s.tx(ctx, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT id,title,mode,hours,concurrency,pause_on_failure,status,created_by,started_at,deadline_at,last_error,created_at FROM execution_batches ORDER BY (status IN ('running','paused')) DESC,created_at DESC,id DESC LIMIT 100`)
		if err != nil {
			return err
		}
		for rows.Next() {
			var b ExecutionBatch
			if err = rows.Scan(&b.ID, &b.Title, &b.Mode, &b.Hours, &b.Concurrency, &b.PauseOnFailure, &b.Status, &b.CreatedBy, &b.StartedAt, &b.DeadlineAt, &b.LastError, &b.CreatedAt); err != nil {
				rows.Close()
				return err
			}
			result = append(result, b)
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return err
		}
		for i := range result {
			if err = loadBatchItems(ctx, tx, &result[i]); err != nil {
				return err
			}
			if err = loadBatchUsage(ctx, tx, &result[i]); err != nil {
				return err
			}
		}
		return nil
	})
	return result, err
}
func (s *Store) ExecutionBatch(ctx context.Context, id string) (ExecutionBatch, error) {
	var b ExecutionBatch
	err := s.tx(ctx, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `SELECT id,title,mode,hours,concurrency,pause_on_failure,status,created_by,started_at,deadline_at,last_error,created_at FROM execution_batches WHERE id=$1`, id).Scan(&b.ID, &b.Title, &b.Mode, &b.Hours, &b.Concurrency, &b.PauseOnFailure, &b.Status, &b.CreatedBy, &b.StartedAt, &b.DeadlineAt, &b.LastError, &b.CreatedAt); err != nil {
			return err
		}
		if err := loadBatchItems(ctx, tx, &b); err != nil {
			return err
		}
		return loadBatchUsage(ctx, tx, &b)
	})
	return b, err
}
func loadBatchItems(ctx context.Context, tx pgx.Tx, b *ExecutionBatch) error {
	b.Items = []BatchItem{}
	rows, err := tx.Query(ctx, `SELECT i.work_id,w.ref,w.title,i.run_id,COALESCE(r.status,'pending') FROM execution_batch_items i JOIN work_items w ON w.id=i.work_id LEFT JOIN runs r ON r.id=i.run_id WHERE i.batch_id=$1 ORDER BY i.position`, b.ID)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var item BatchItem
		if err = rows.Scan(&item.WorkID, &item.Ref, &item.Title, &item.RunID, &item.Status); err != nil {
			return err
		}
		b.Items = append(b.Items, item)
	}
	return rows.Err()
}

// ControlExecutionBatch serializes operator controls with admission. Stopping never silently cancels work.
func (s *Store) ControlExecutionBatch(ctx context.Context, id, action string) error {
	return s.tx(ctx, func(tx pgx.Tx) error {
		var status string
		if err := tx.QueryRow(ctx, "SELECT status FROM execution_batches WHERE id=$1 FOR UPDATE", id).Scan(&status); err != nil {
			return err
		}
		switch action {
		case "start", "resume":
			if status != "paused" {
				return &Conflict{Message: "only paused queues can start or resume"}
			}
			var expired bool
			if err := tx.QueryRow(ctx, "SELECT deadline_at IS NOT NULL AND deadline_at<=clock_timestamp() FROM execution_batches WHERE id=$1", id).Scan(&expired); err != nil {
				return err
			}
			if expired {
				return &Conflict{Message: "the original time window has expired; create a new queue"}
			}
			if _, err := tx.Exec(ctx, `UPDATE execution_batches SET status='running',failures_seen=(SELECT count(*) FROM execution_batch_items i JOIN runs r ON r.id=i.run_id WHERE i.batch_id=$1 AND r.status IN ('failed','canceled')),started_at=COALESCE(started_at,clock_timestamp()),deadline_at=CASE WHEN mode='window' THEN COALESCE(deadline_at,clock_timestamp()+hours*interval '1 hour') ELSE NULL END,last_error='',updated_at=now() WHERE id=$1`, id); err != nil {
				return err
			}
		case "pause", "stop", "cancel-active":
			if (status == "completed" || status == "expired" || status == "stopped") && action != "cancel-active" {
				return &Conflict{Message: "queue is already closed"}
			}
			next := "paused"
			if action != "pause" {
				next = "stopped"
			}
			if _, err := tx.Exec(ctx, "UPDATE execution_batches SET status=$2,updated_at=now() WHERE id=$1", id, next); err != nil {
				return err
			}
			if action == "cancel-active" {
				rows, err := tx.Query(ctx, "SELECT run_id FROM execution_batch_items WHERE batch_id=$1 AND run_id IS NOT NULL ORDER BY position", id)
				if err != nil {
					return err
				}
				var runs []string
				for rows.Next() {
					var run string
					if err = rows.Scan(&run); err != nil {
						rows.Close()
						return err
					}
					runs = append(runs, run)
				}
				err = rows.Err()
				rows.Close()
				if err != nil {
					return err
				}
				for _, run := range runs {
					if err = cancelRunTx(ctx, tx, run); err != nil {
						return err
					}
				}
			}
		default:
			return ErrInvalid
		}
		return event(ctx, tx, "", "user", "execution_batch."+action, id, map[string]string{"action": action})
	})
}

// NextBatchWork reconciles durable run states and returns one ordered admission candidate.
// Submit rechecks this state under the same row lock used by controls.
func (s *Store) NextBatchWork(ctx context.Context, id string) (string, error) {
	var next string
	err := s.tx(ctx, func(tx pgx.Tx) error {
		var status string
		var deadline *time.Time
		var concurrency, seen int
		var pause bool
		if err := tx.QueryRow(ctx, "SELECT status,deadline_at,concurrency,pause_on_failure,failures_seen FROM execution_batches WHERE id=$1 FOR UPDATE", id).Scan(&status, &deadline, &concurrency, &pause, &seen); err != nil {
			return err
		}
		if status != "running" && status != "paused" {
			return nil
		}
		var now time.Time
		if err := tx.QueryRow(ctx, "SELECT clock_timestamp()").Scan(&now); err != nil {
			return err
		}
		newStatus, reason := "", ""
		if deadline != nil && !now.Before(*deadline) {
			newStatus = "expired"
			reason = "Admission window ended; active runs may finish."
		} else {
			if status == "paused" {
				return nil
			}
			var active, pending, failed int
			if err := tx.QueryRow(ctx, `SELECT count(*) FILTER(WHERE r.status IN ('queued','running','waiting_provider','cancel_requested')),count(*) FILTER(WHERE i.run_id IS NULL),count(*) FILTER(WHERE r.status IN ('failed','canceled')) FROM execution_batch_items i LEFT JOIN runs r ON r.id=i.run_id WHERE i.batch_id=$1`, id).Scan(&active, &pending, &failed); err != nil {
				return err
			}
			if pending == 0 && active == 0 {
				newStatus = "completed"
			} else if failed > seen && pending > 0 && pause {
				newStatus = "paused"
				reason = "A run failed or was canceled. Review it before continuing."
			} else if active < concurrency {
				err := tx.QueryRow(ctx, "SELECT work_id FROM execution_batch_items WHERE batch_id=$1 AND run_id IS NULL ORDER BY position LIMIT 1", id).Scan(&next)
				if err != nil && err != pgx.ErrNoRows {
					return err
				}
			}
		}
		if newStatus != "" {
			if _, err := tx.Exec(ctx, "UPDATE execution_batches SET status=$2,last_error=$3,updated_at=now() WHERE id=$1", id, newStatus, reason); err != nil {
				return err
			}
			return event(ctx, tx, "", "execution_scheduler", "execution_batch."+newStatus, id, map[string]string{"reason": reason})
		}
		return nil
	})
	return next, err
}
func (s *Store) BatchAdmissionError(ctx context.Context, id string) error {
	return s.tx(ctx, func(tx pgx.Tx) error {
		result, err := tx.Exec(ctx, `UPDATE execution_batches SET status='paused',last_error='Admission blocked. Check model connections, budget, capacity and task eligibility, then resume.',updated_at=now() WHERE id=$1 AND status='running'`, id)
		if err != nil {
			return err
		}
		if result.RowsAffected() == 0 {
			return nil
		}
		return event(ctx, tx, "", "execution_scheduler", "execution_batch.blocked", id, map[string]string{"outcome": "admission blocked"})
	})
}

// guardBatchAdmissionTx makes pause, expiration, concurrency and run creation atomic.
func guardBatchAdmissionTx(ctx context.Context, tx pgx.Tx, in Submit) error {
	var status, creator string
	var concurrency int
	var deadline *time.Time
	if err := tx.QueryRow(ctx, "SELECT status,created_by,concurrency,deadline_at FROM execution_batches WHERE id=$1 FOR UPDATE", in.BatchID).Scan(&status, &creator, &concurrency, &deadline); err != nil {
		return err
	}
	var valid bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM users u JOIN organization_memberships m ON m.user_id=u.id WHERE u.id=$1 AND u.status='active' AND m.organization_id=jarvis_current_organization() AND m.status='active' AND m.role IN ('admin','operator')) AND ($2::timestamptz IS NULL OR clock_timestamp()<$2)`, creator, deadline).Scan(&valid); err != nil {
		return err
	}
	if status != "running" || !valid || creator != actorUserID(ctx) {
		return &Conflict{Message: "queue is paused, expired or creator authority is inactive"}
	}
	var unacknowledged bool
	if err := tx.QueryRow(ctx, `SELECT pause_on_failure AND failures_seen<(SELECT count(*) FROM execution_batch_items i JOIN runs r ON r.id=i.run_id WHERE i.batch_id=$1 AND r.status IN ('failed','canceled')) FROM execution_batches WHERE id=$1`, in.BatchID).Scan(&unacknowledged); err != nil {
		return err
	}
	if unacknowledged {
		return &Conflict{Message: "review failed runs before continuing"}
	}
	var active int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM execution_batch_items i JOIN runs r ON r.id=i.run_id WHERE i.batch_id=$1 AND r.status IN ('queued','running','waiting_provider','cancel_requested')`, in.BatchID).Scan(&active); err != nil {
		return err
	}
	if active >= concurrency {
		return &Conflict{Message: "queue concurrency reached"}
	}
	var work string
	if err := tx.QueryRow(ctx, "SELECT work_id FROM execution_batch_items WHERE batch_id=$1 AND run_id IS NULL ORDER BY position LIMIT 1", in.BatchID).Scan(&work); err != nil {
		return err
	}
	if work != in.WorkID {
		return &Conflict{Message: "task is not the next pending queue entry"}
	}
	var assigned bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM alien_tasks WHERE (work_id=$1 OR work_id=(SELECT parent_id FROM work_items WHERE id=$1)) AND status<>'canceled')`, work).Scan(&assigned); err != nil {
		return err
	}
	if assigned {
		return &Conflict{Message: "task now has an Alien Agent assignment"}
	}
	return nil
}

type BatchCandidate struct {
	ID           string  `json:"id"`
	Ref          string  `json:"ref"`
	Title        string  `json:"title"`
	ProjectID    *string `json:"project_id"`
	ProjectTitle string  `json:"project_title"`
}

func (s *Store) BatchCandidates(ctx context.Context) ([]BatchCandidate, error) {
	out := []BatchCandidate{}
	err := s.tx(ctx, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT w.id,w.ref,w.title,w.project_id,COALESCE(p.title,'Unassigned') FROM work_items w LEFT JOIN projects p ON p.id=w.project_id WHERE w.kind IN ('task','subtask') AND w.run_id IS NULL AND (p.id IS NULL OR p.status<>'archived') AND NOT EXISTS(SELECT 1 FROM alien_tasks a WHERE (a.work_id=w.id OR a.work_id=w.parent_id) AND a.status<>'canceled') AND NOT EXISTS(SELECT 1 FROM execution_batch_items i JOIN execution_batches b ON b.id=i.batch_id WHERE i.work_id=w.id AND i.run_id IS NULL AND b.status IN ('paused','running')) ORDER BY w.created_at,w.id LIMIT 200`)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var c BatchCandidate
			if err = rows.Scan(&c.ID, &c.Ref, &c.Title, &c.ProjectID, &c.ProjectTitle); err != nil {
				return err
			}
			out = append(out, c)
		}
		return rows.Err()
	})
	return out, err
}

func loadBatchUsage(ctx context.Context, tx pgx.Tx, b *ExecutionBatch) error {
	return tx.QueryRow(ctx, `SELECT COALESCE(sum(COALESCE(a.input_tokens,0)+COALESCE(a.output_tokens,0)),0)::bigint,COALESCE(sum(a.cost_usd),0)::float8,count(*) FILTER(WHERE a.cost_estimated OR a.model_ref='') FROM execution_batch_items i JOIN job_attempts a ON a.run_id=i.run_id WHERE i.batch_id=$1 AND a.status='completed'`, b.ID).Scan(&b.RecordedTokens, &b.RecordedCostUSD, &b.UnpricedAttempts)
}

// PendingExecutionBatches avoids loading historical items and usage in the scheduler.
func (s *Store) PendingExecutionBatches(ctx context.Context) ([]ExecutionBatch, error) {
	out := []ExecutionBatch{}
	err := s.tx(ctx, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT id,created_by,status,deadline_at FROM execution_batches WHERE status='running' OR (status='paused' AND deadline_at<=clock_timestamp()) ORDER BY created_at,id LIMIT 10`)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var b ExecutionBatch
			if err = rows.Scan(&b.ID, &b.CreatedBy, &b.Status, &b.DeadlineAt); err != nil {
				return err
			}
			out = append(out, b)
		}
		return rows.Err()
	})
	return out, err
}
