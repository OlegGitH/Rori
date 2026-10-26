package state

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
	"paro/internal/model"
)

//go:embed migrations/*.sql
var migrations embed.FS

type Store struct{ Pool *pgxpool.Pool }

func Open(ctx context.Context, url string) (*Store, error) {
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		return nil, err
	}
	if err = pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, err
	}
	return &Store{Pool: pool}, nil
}
func (s *Store) Close() { s.Pool.Close() }

func Migrate(ctx context.Context, url string) error {
	db, err := sql.Open("pgx", url)
	if err != nil {
		return err
	}
	defer db.Close()
	// Goose protects the migration version table, but it does not serialize the
	// migration body across independent application processes. Keep a dedicated
	// PostgreSQL session for the duration of the upgrade so API and worker
	// startups cannot partially apply the same migration at the same time.
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	const migrationLockID int64 = 0x4a41525649534d47 // "JARVISMG"
	if _, err = db.ExecContext(ctx, "SELECT pg_advisory_lock($1)", migrationLockID); err != nil {
		return fmt.Errorf("acquire migration lock: %w", err)
	}
	defer func() {
		unlockCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		_, _ = db.ExecContext(unlockCtx, "SELECT pg_advisory_unlock($1)", migrationLockID)
	}()
	migrationFS, err := fs.Sub(migrations, "migrations")
	if err != nil {
		return err
	}
	provider, err := goose.NewProvider(goose.DialectPostgres, db, migrationFS)
	if err != nil {
		return err
	}
	_, err = provider.Up(ctx)
	return err
}

func (s *Store) tx(ctx context.Context, fn func(pgx.Tx) error) error {
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() {
		cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		_ = tx.Rollback(cleanup)
	}()
	if err = bindOrganization(ctx, tx); err != nil {
		return normalize(err)
	}
	if err = fn(tx); err != nil {
		return normalize(err)
	}
	return normalize(tx.Commit(ctx))
}
func normalize(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	var pg *pgconn.PgError
	if errors.As(err, &pg) {
		switch pg.Code {
		case "23505":
			return &Conflict{Message: "record already exists"}
		case "23503", "23514", "22001", "22P02":
			return fmt.Errorf("%w: invalid record or reference", ErrInvalid)
		}
	}
	return err
}
func nullable(v string) any {
	if v == "" {
		return nil
	}
	return v
}
func jsonBytes(v any) []byte {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return b
}

func event(ctx context.Context, tx pgx.Tx, runID, actor, kind, recordID string, data any) error {
	actor = auditActor(ctx, actor)
	var seq *int64
	if runID != "" {
		var n int64
		if err := tx.QueryRow(ctx, "UPDATE runs SET event_seq=event_seq+1,updated_at=now() WHERE id=$1 RETURNING event_seq", runID).Scan(&n); err != nil {
			return err
		}
		seq = &n
	}
	outcome := "succeeded"
	switch {
	case strings.HasSuffix(kind, ".failed"):
		outcome = "failed"
	case strings.HasSuffix(kind, ".canceled"):
		outcome = "canceled"
	case strings.HasSuffix(kind, ".requested"):
		outcome = "requested"
	}
	_, err := tx.Exec(ctx, "INSERT INTO events(run_id,seq,actor,type,record_id,outcome,data) VALUES($1,$2,$3,$4,$5,$6,$7)", nullable(runID), seq, actor, kind, recordID, outcome, jsonBytes(data))
	return err
}

func (s *Store) RecordRateLimitRejection(ctx context.Context, operation, principal string) error {
	return s.tx(ctx, func(tx pgx.Tx) error {
		return event(ctx, tx, "", "system", "rate_limit.rejected", operation, map[string]any{"principal": principal})
	})
}
func lockRun(ctx context.Context, tx pgx.Tx, id string) (string, error) {
	var status string
	err := tx.QueryRow(ctx, "SELECT status FROM runs WHERE id=$1 FOR UPDATE", id).Scan(&status)
	return status, err
}
func active(ctx context.Context, tx pgx.Tx, id string) error {
	status, err := lockRun(ctx, tx, id)
	if err != nil {
		return err
	}
	if status == "cancel_requested" || status == "canceled" {
		return ErrCanceled
	}
	if status == "failed" || status == "completed" {
		return fmt.Errorf("%w: run is terminal", ErrConflict)
	}
	return nil
}

func (s *Store) CreateSession(ctx context.Context, title string) (json.RawMessage, error) {
	if len(title) > 512 {
		return nil, ErrInvalid
	}
	id := ID()
	err := s.tx(ctx, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "INSERT INTO sessions(id,title,owner_id) VALUES($1,$2,$3)", id, title, actorUserID(ctx)); err != nil {
			return err
		}
		return event(ctx, tx, "", "user", "session.created", id, map[string]any{})
	})
	if err != nil {
		return nil, err
	}
	return s.Session(ctx, id)
}

func (s *Store) Submit(ctx context.Context, in Submit, config Config) (Run, error) {
	var result Run
	if (in.WorkID == "" && (strings.TrimSpace(in.Message) == "" || len(in.Message) > 32<<10 || in.SessionID == "")) || in.Key == "" || len(in.Key) > 256 {
		return result, ErrInvalid
	}
	if in.WorkID != "" && (in.Message != "" || in.SessionID != "" || in.ProjectID != "" || in.ObjectiveID != "") {
		return result, ErrInvalid
	}
	hash := sha256.Sum256(jsonBytes(in))
	fingerprint := hex.EncodeToString(hash[:])
	err := s.tx(ctx, func(tx pgx.Tx) error {
		// Serialize retries of a key independently of the target session.
		if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1,0))", in.Key); err != nil {
			return err
		}
		var existingID, existingHash string
		err := tx.QueryRow(ctx, "SELECT id,request_hash FROM runs WHERE idempotency_key=$1", in.Key).Scan(&existingID, &existingHash)
		if err == nil {
			if existingHash != fingerprint {
				return &Conflict{Message: "idempotency key was used for different content"}
			}
			result.ID = existingID
			return nil
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		if in.BatchID != "" {
			if err = guardBatchAdmissionTx(ctx, tx, in); err != nil {
				return err
			}
		}
		if in.WorkID != "" {
			var kind, title string
			var project, previous *string
			if err = tx.QueryRow(ctx, "SELECT id,kind,title,project_id,prompt,run_id FROM work_items WHERE id=$1 OR ref=$1 FOR UPDATE", in.WorkID).Scan(&in.WorkID, &kind, &title, &project, &in.Message, &previous); err != nil {
				return err
			}
			if in.BatchID == "" {
				var reserved bool
				if err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM execution_batch_items i JOIN execution_batches b ON b.id=i.batch_id WHERE i.work_id=$1 AND i.run_id IS NULL AND b.status IN ('paused','running'))`, in.WorkID).Scan(&reserved); err != nil {
					return err
				}
				if reserved {
					return &Conflict{Message: "task belongs to an execution queue; use its controls"}
				}
			}
			if kind != "task" && kind != "subtask" {
				return fmt.Errorf("%w: only tasks and subtasks can be launched", ErrInvalid)
			}
			if previous != nil {
				return &Conflict{ActiveRunID: *previous, Message: "work already launched"}
			}
			if project != nil {
				in.ProjectID = *project
			}
			in.SessionID = ID()
			if _, err = tx.Exec(ctx, "INSERT INTO sessions(id,title,owner_id) VALUES($1,$2,$3)", in.SessionID, title, actorUserID(ctx)); err != nil {
				return err
			}
			if err = event(ctx, tx, "", "user", "session.created", in.SessionID, map[string]string{"work_id": in.WorkID}); err != nil {
				return err
			}
		}
		var sid string
		if err = tx.QueryRow(ctx, "SELECT id FROM sessions WHERE id=$1 FOR UPDATE", in.SessionID).Scan(&sid); err != nil {
			return err
		}
		var busy string
		err = tx.QueryRow(ctx, "SELECT id FROM runs WHERE session_id=$1 AND status IN ('queued','running','waiting_provider','cancel_requested')", sid).Scan(&busy)
		if err == nil {
			return &Conflict{ActiveRunID: busy, Message: "session already has an active run"}
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		if _, err = tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtextextended('jarvis-active-run-capacity',0))"); err != nil {
			return err
		}
		var capacity bool
		if err = tx.QueryRow(ctx, "SELECT jarvis_has_run_capacity($1,$2)", OrganizationID(ctx), actorUserID(ctx)).Scan(&capacity); err != nil {
			return err
		}
		if !capacity {
			return &Conflict{Message: "active run capacity reached"}
		}
		if in.ProjectID != "" {
			if err = tx.QueryRow(ctx, "SELECT id FROM projects WHERE id=$1 OR ref=$1", in.ProjectID).Scan(&in.ProjectID); err != nil {
				return err
			}
		}
		if in.ObjectiveID != "" {
			var project *string
			if err = tx.QueryRow(ctx, "SELECT id,project_id FROM objectives WHERE id=$1 OR ref=$1", in.ObjectiveID).Scan(&in.ObjectiveID, &project); err != nil {
				return err
			}
			if project != nil {
				if in.ProjectID != "" && in.ProjectID != *project {
					return fmt.Errorf("%w: objective belongs to another project", ErrInvalid)
				}
				in.ProjectID = *project
			}
		}
		config, err = freezeWorkingContext(ctx, tx, config, in.ProjectID)
		if err != nil {
			return err
		}
		rows, err := tx.Query(ctx, "SELECT message,answer FROM (SELECT message,answer,created_at FROM runs WHERE session_id=$1 AND status='completed' ORDER BY created_at DESC,id DESC LIMIT 12) h ORDER BY created_at", sid)
		if err != nil {
			return err
		}
		input := []json.RawMessage{}
		for rows.Next() {
			var u, a string
			if err = rows.Scan(&u, &a); err != nil {
				rows.Close()
				return err
			}
			input = append(input, model.Message("user", u), model.Message("assistant", a))
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return err
		}
		input = append(input, model.Message("user", in.Message))
		id := ID()
		result.ID = id
		// A configuration carrying a specialist turn budget was frozen for the
		// resumable V3 workflow; others keep the single-turn V2 contract.
		workflowName := "JarvisRunV2"
		if config.SpecialistTurns > 0 {
			workflowName = "JarvisRunV3"
		}
		// Run limits are copied from the organization budget; an operator may
		// later raise them for this run without changing the organization's.
		_, err = tx.Exec(ctx, `INSERT INTO runs(id,session_id,project_id,objective_id,status,message,config,initial_input,idempotency_key,request_hash,workflow_id,workflow_name,budget_usd,budget_tokens)
		 VALUES($1,$2,$3,$4,'queued',$5,$6,$7,$8,$9,$10,$11,(SELECT run_usd FROM organization_budgets WHERE organization_id=jarvis_current_organization()),(SELECT run_tokens FROM organization_budgets WHERE organization_id=jarvis_current_organization()))`, id, sid, nullable(in.ProjectID), nullable(in.ObjectiveID), in.Message, jsonBytes(config), jsonBytes(input), in.Key, fingerprint, "jarvis/run/"+id, workflowName)
		if err != nil {
			return err
		}
		if _, err = tx.Exec(ctx, "INSERT INTO messages(id,session_id,run_id,role,content) VALUES($1,$2,$3,'user',$4)", ID(), sid, id, in.Message); err != nil {
			return err
		}
		if _, err = tx.Exec(ctx, "INSERT INTO outbox(run_id,command) VALUES($1,'start')", id); err != nil {
			return err
		}
		if in.WorkID != "" {
			if _, err = tx.Exec(ctx, "UPDATE work_items SET run_id=$2 WHERE id=$1", in.WorkID, id); err != nil {
				return err
			}
			if in.BatchID != "" {
				if _, err = tx.Exec(ctx, "UPDATE execution_batch_items SET run_id=$3 WHERE batch_id=$1 AND work_id=$2", in.BatchID, in.WorkID, id); err != nil {
					return err
				}
				if err = event(ctx, tx, id, "execution_scheduler", "execution_batch.admitted", in.BatchID, map[string]string{"work_id": in.WorkID, "run_id": id}); err != nil {
					return err
				}
			}
			if err = event(ctx, tx, id, "user", "work.launched", in.WorkID, map[string]string{"run_id": id}); err != nil {
				return err
			}
		}
		if err = event(ctx, tx, id, "user", "run.created", id, map[string]any{"workflow_id": "jarvis/run/" + id}); err != nil {
			return err
		}
		if config.Routing != nil && len(config.Routing.APINexRoutes) > 0 {
			return event(ctx, tx, id, "model_router", "model.routing.selected", fmt.Sprintf("apinex/rule/%d", config.Routing.APINexRuleVersion), config.Routing)
		}
		return nil
	})
	if err != nil {
		return result, err
	}
	return s.Run(ctx, result.ID)
}

func (s *Store) Run(ctx context.Context, id string) (Run, error) {
	var r Run
	var b []byte
	err := s.tx(ctx, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, "SELECT to_jsonb(r) FROM runs r WHERE id=$1", id).Scan(&b)
	})
	if err != nil {
		return r, normalize(err)
	}
	err = json.Unmarshal(b, &r)
	return r, err
}

func (s *Store) StartRun(ctx context.Context, id string) error {
	return s.tx(ctx, func(tx pgx.Tx) error {
		status, err := lockRun(ctx, tx, id)
		if err != nil {
			return err
		}
		if status == "cancel_requested" || status == "canceled" {
			return ErrCanceled
		}
		if status != "queued" {
			return nil
		}
		if _, err = tx.Exec(ctx, "UPDATE runs SET status='running' WHERE id=$1", id); err != nil {
			return err
		}
		return event(ctx, tx, id, "worker", "run.started", id, map[string]any{})
	})
}

func (s *Store) Cancel(ctx context.Context, id string) error {
	return s.tx(ctx, func(tx pgx.Tx) error { return cancelRunTx(ctx, tx, id) })
}

func cancelRunTx(ctx context.Context, tx pgx.Tx, id string) error {
	status, err := lockRun(ctx, tx, id)
	if err != nil {
		return err
	}
	if status == "completed" || status == "failed" || status == "canceled" || status == "cancel_requested" {
		return nil
	}
	if _, err = tx.Exec(ctx, "UPDATE runs SET status='cancel_requested' WHERE id=$1", id); err != nil {
		return err
	}
	if _, err = tx.Exec(ctx, "INSERT INTO outbox(run_id,command) VALUES($1,'cancel') ON CONFLICT DO NOTHING", id); err != nil {
		return err
	}
	return event(ctx, tx, id, "user", "run.cancel_requested", id, map[string]any{})
}

func (s *Store) Finish(ctx context.Context, id, status, answer, reason string) error {
	return s.tx(ctx, func(tx pgx.Tx) error {
		old, err := lockRun(ctx, tx, id)
		if err != nil {
			return err
		}
		if old == "completed" || old == "failed" || old == "canceled" {
			return nil
		}
		if old == "cancel_requested" {
			status = "canceled"
			answer = ""
		}
		if status != "completed" && status != "failed" && status != "canceled" {
			return ErrInvalid
		}
		if status == "completed" && strings.TrimSpace(answer) == "" {
			return ErrInvalid
		}
		if status == "completed" {
			reviewed, err := strategyCompletionReviewed(ctx, tx, id)
			if err != nil {
				return err
			}
			if !reviewed {
				status, answer, reason = "failed", "", "Strategy research requires completed research and an accepted independent critic review."
			}
		}
		if err = withdrawRunApprovals(ctx, tx, id, status); err != nil {
			return err
		}
		if status != "completed" {
			rows, err := tx.Query(ctx, "UPDATE jobs SET status=$2,error=$3,updated_at=now() WHERE run_id=$1 AND status IN ('queued','running','waiting') RETURNING id", id, status, reason)
			if err != nil {
				return err
			}
			ids := []string{}
			for rows.Next() {
				var j string
				if err = rows.Scan(&j); err != nil {
					rows.Close()
					return err
				}
				ids = append(ids, j)
			}
			err = rows.Err()
			rows.Close()
			if err != nil {
				return err
			}
			for _, j := range ids {
				if err = event(ctx, tx, id, "worker", "job."+status, j, map[string]any{"error": reason}); err != nil {
					return err
				}
			}
			if _, err = tx.Exec(ctx, "UPDATE job_attempts SET status='interrupted',error=$2,finished_at=now() WHERE run_id=$1 AND status='running'", id, reason); err != nil {
				return err
			}
		}
		if _, err = tx.Exec(ctx, "UPDATE runs SET status=$2,answer=$3,error=$4,updated_at=now() WHERE id=$1", id, status, answer, reason); err != nil {
			return err
		}
		if status == "completed" {
			if _, err = tx.Exec(ctx, "INSERT INTO messages(id,session_id,run_id,role,content) SELECT $2,session_id,id,'assistant',$3 FROM runs WHERE id=$1 ON CONFLICT DO NOTHING", id, ID(), answer); err != nil {
				return err
			}
			artifact := ID()
			if _, err = tx.Exec(ctx, "INSERT INTO artifacts(id,run_id,kind,content) VALUES($1,$2,'answer',$3)", artifact, id, answer); err != nil {
				return err
			}
			if err = event(ctx, tx, id, "worker", "artifact.created", artifact, map[string]any{"kind": "answer"}); err != nil {
				return err
			}
		}
		return event(ctx, tx, id, "worker", "run."+status, id, map[string]any{"error": reason})
	})
}

func (s *Store) Events(ctx context.Context, id string, after int64) ([]Event, error) {
	if _, err := s.Run(ctx, id); err != nil {
		return nil, err
	}
	result := []Event{}
	err := s.tx(ctx, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, "SELECT to_jsonb(e) FROM events e WHERE run_id=$1 AND seq>$2 ORDER BY seq LIMIT 200", id, after)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var b []byte
			var e Event
			if err = rows.Scan(&b); err != nil {
				return err
			}
			if err = json.Unmarshal(b, &e); err != nil {
				return err
			}
			result = append(result, e)
		}
		return rows.Err()
	})
	return result, err
}

type Command struct {
	ID                                               int64
	RunID, Command, WorkflowID, WorkflowName, Status string
}

func (s *Store) Pending(ctx context.Context) ([]Command, error) {
	result := []Command{}
	err := s.tx(ctx, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, "SELECT o.id,o.run_id,o.command,r.workflow_id,r.workflow_name,r.status FROM outbox o JOIN runs r ON r.id=o.run_id WHERE delivered_at IS NULL ORDER BY o.id LIMIT 100")
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var c Command
			if err = rows.Scan(&c.ID, &c.RunID, &c.Command, &c.WorkflowID, &c.WorkflowName, &c.Status); err != nil {
				return err
			}
			result = append(result, c)
		}
		return rows.Err()
	})
	return result, err
}
func (s *Store) Delivered(ctx context.Context, id int64) error {
	return s.tx(ctx, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, "UPDATE outbox SET delivered_at=now() WHERE id=$1", id)
		return err
	})
}
func (s *Store) ActiveRuns(ctx context.Context) ([]Run, error) {
	result := []Run{}
	err := s.tx(ctx, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, "SELECT to_jsonb(r) FROM runs r WHERE status IN ('queued','running','waiting_provider','cancel_requested') ORDER BY created_at LIMIT 100")
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var r Run
			var b []byte
			if err = rows.Scan(&b); err != nil {
				return err
			}
			if err = json.Unmarshal(b, &r); err != nil {
				return err
			}
			result = append(result, r)
		}
		return rows.Err()
	})
	return result, err
}
