package state

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/OlegGitH/Rori/internal/runtimeprotocol"
	"math"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

type AlienTaskInput struct {
	AgentID       string   `json:"agent_id"`
	ProjectID     string   `json:"project_id"`
	WorkID        string   `json:"work_id"`
	Title         string   `json:"title"`
	Instructions  string   `json:"instructions"`
	Criteria      []string `json:"criteria"`
	Collaborators []string `json:"collaborators"`
	Key           string   `json:"operation_key"`
}
type AlienTask struct {
	ID  string `json:"id"`
	Ref string `json:"ref"`
	AlienTaskInput
	Status      string          `json:"status"`
	Context     json.RawMessage `json:"context"`
	LeaseUntil  *time.Time      `json:"lease_until"`
	LeaseActive bool            `json:"lease_active"`
	CreatedAt   time.Time       `json:"created_at"`
	UpdatedAt   time.Time       `json:"updated_at"`
}
type AlienEntry struct {
	ID        string          `json:"id"`
	Kind      string          `json:"kind"`
	Payload   json.RawMessage `json:"payload"`
	Actor     string          `json:"actor"`
	CreatedAt time.Time       `json:"created_at"`
}
type AlienClaim struct {
	Task           AlienTask          `json:"task"`
	Lease          string             `json:"lease"`
	Entries        []AlienEntry       `json:"entries"`
	ProjectContext AlienProjectBundle `json:"project_context"`
}
type AlienProgress struct {
	Manifest      *runtimeprotocol.Manifest `json:"runtime_manifest,omitempty"`
	Key           string                    `json:"operation_key"`
	Lease         string                    `json:"lease"`
	Summary       string                    `json:"summary"`
	NextSteps     string                    `json:"next_steps"`
	Artifacts     []string                  `json:"artifacts"`
	Tests         []string                  `json:"tests"`
	Tokens        int64                     `json:"tokens"`
	CostUSD       float64                   `json:"cost_usd"`
	UsageReported bool                      `json:"usage_reported,omitempty"`
}
type AlienReview struct {
	Key      string `json:"operation_key"`
	ReportID string `json:"report_id"`
	Decision string `json:"decision"`
	Note     string `json:"note"`
}

func ValidateAlienTask(in AlienTaskInput) error {
	if in.AgentID == "" || len(in.AgentID) > 128 || in.ProjectID == "" || len(in.ProjectID) > 128 || len(in.WorkID) > 128 || strings.TrimSpace(in.Title) == "" || len(in.Title) > 200 || strings.TrimSpace(in.Instructions) == "" || len(in.Instructions) > 16000 || in.Key == "" || len(in.Key) > 128 {
		return fmt.Errorf("%w: provide a scoped task, acceptance criteria, team members and operation key", ErrInvalid)
	}

	if !validAlienCriteria(in.Criteria) || !validAlienTeam(in.Collaborators) {
		return ErrInvalid
	}
	return nil
}
func validAlienCriteria(criteria []string) bool {
	if len(criteria) < 1 || len(criteria) > 20 {
		return false
	}
	for _, value := range criteria {
		if strings.TrimSpace(value) == "" || len(value) > 2000 {
			return false
		}
	}
	return true
}
func validAlienTeam(roles []string) bool {
	if len(roles) < 1 || len(roles) > 4 {
		return false
	}
	seen := map[string]bool{}
	for _, role := range roles {
		switch role {
		case "jarvis", "research", "engineering", "critic":
		default:
			return false
		}
		if seen[role] {
			return false
		}
		seen[role] = true
	}
	return true
}

func ValidateAlienProgress(in AlienProgress) error {
	if in.Manifest != nil && !in.Manifest.Validate() {
		return ErrInvalid
	}
	if in.Key == "" || len(in.Key) > 128 || in.Lease == "" || len(in.Lease) > 128 || strings.TrimSpace(in.Summary) == "" || len(in.Summary) > 32000 || len(in.NextSteps) > 16000 || len(in.Artifacts) > 30 || len(in.Tests) > 30 || in.Tokens < 0 || in.Tokens > 1000000000 || in.CostUSD < 0 || in.CostUSD > 1000000 || math.IsNaN(in.CostUSD) || math.IsInf(in.CostUSD, 0) {
		return ErrInvalid
	}
	for _, list := range [][]string{in.Artifacts, in.Tests} {
		for _, v := range list {
			if len(v) > 2000 {
				return ErrInvalid
			}
		}
	}
	if len(jsonBytes(in)) > 64000 {
		return ErrInvalid
	}
	return nil
}
func (s *Store) CreateAlienTask(ctx context.Context, in AlienTaskInput) (string, error) {
	if err := ValidateAlienTask(in); err != nil {
		return "", err
	}
	var id string
	err := s.tx(ctx, func(tx pgx.Tx) error { var err error; id, err = createAlienTaskTx(ctx, tx, in); return err })
	return id, normalize(err)
}
func createAlienTaskTx(ctx context.Context, tx pgx.Tx, in AlienTaskInput) (string, error) {
	if err := ValidateAlienTask(in); err != nil {
		return "", err
	}
	id := ID()
	hash := alienHash(in)
	err := func() error {
		if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1,0))", "alien_task/"+OrganizationID(ctx)+"/"+in.Key); err != nil {
			return err
		}
		var oldHash string
		err := tx.QueryRow(ctx, "SELECT id,request_hash FROM alien_tasks WHERE operation_key=$1", in.Key).Scan(&id, &oldHash)
		if err == nil {
			if oldHash != hash {
				return ErrConflict
			}
			return nil
		}
		if err != pgx.ErrNoRows {
			return err
		}
		id = ID()
		var status string
		if err := tx.QueryRow(ctx, "SELECT status FROM alien_agents WHERE id=$1 FOR UPDATE", in.AgentID).Scan(&status); err != nil {
			return err
		}
		if status != "active" {
			return ErrConflict
		}
		var allowed bool
		if err := tx.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM alien_agent_projects WHERE agent_id=$1 AND project_id=$2)", in.AgentID, in.ProjectID).Scan(&allowed); err != nil {
			return err
		}
		if !allowed {
			return ErrNotFound
		}
		contextPacket, err := alienContextSnapshot(ctx, tx, in)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO alien_tasks(id,agent_id,project_id,work_id,title,instructions,criteria,collaborators,context,operation_key,request_hash,created_by) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12)`, id, in.AgentID, in.ProjectID, nullable(in.WorkID), in.Title, in.Instructions, jsonBytes(in.Criteria), jsonBytes(in.Collaborators), jsonBytes(contextPacket), in.Key, hash, actorUserID(ctx)); err != nil {
			return err
		}
		return event(ctx, tx, "", "user", "alien.task_assigned", id, in)
	}()
	return id, err
}

const alienTaskSelect = `SELECT id,ref,agent_id,project_id,COALESCE(work_id,''),title,instructions,criteria,collaborators,operation_key,status,context,lease_until,COALESCE(lease_until>now(),false),created_at,updated_at FROM alien_tasks`

func scanAlienTask(row pgx.Row) (AlienTask, error) {
	var t AlienTask
	var criteria, collaborators []byte
	err := row.Scan(&t.ID, &t.Ref, &t.AgentID, &t.ProjectID, &t.WorkID, &t.Title, &t.Instructions, &criteria, &collaborators, &t.Key, &t.Status, &t.Context, &t.LeaseUntil, &t.LeaseActive, &t.CreatedAt, &t.UpdatedAt)
	if err == nil {
		err = json.Unmarshal(criteria, &t.Criteria)
	}
	if err == nil {
		err = json.Unmarshal(collaborators, &t.Collaborators)
	}
	return t, err
}
func (s *Store) AlienTasks(ctx context.Context, agentID string) ([]AlienTask, error) {
	out := []AlienTask{}
	err := s.tx(ctx, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, alienTaskSelect+" WHERE ($1='' OR agent_id=$1) ORDER BY created_at DESC LIMIT 100", agentID)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			t, err := scanAlienTask(rows)
			if err != nil {
				return err
			}
			out = append(out, t)
		}
		return rows.Err()
	})
	return out, err
}
func alienEntries(ctx context.Context, tx pgx.Tx, id string) ([]AlienEntry, error) {
	out := []AlienEntry{}
	rows, err := tx.Query(ctx, "SELECT id,kind,payload,actor,created_at FROM (SELECT * FROM alien_entries WHERE task_id=$1 ORDER BY created_at DESC,id DESC LIMIT 50) e ORDER BY created_at,id", id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var e AlienEntry
		if err := rows.Scan(&e.ID, &e.Kind, &e.Payload, &e.Actor, &e.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}
func (s *Store) AlienTaskContext(ctx context.Context, id, agentID string) (AlienClaim, error) {
	var out AlienClaim
	err := s.tx(ctx, func(tx pgx.Tx) error {
		var err error
		out.Task, err = scanAlienTask(tx.QueryRow(ctx, alienTaskSelect+" WHERE id=$1 AND ($2='' OR agent_id=$2)", id, agentID))
		if err != nil {
			return err
		}
		out.Entries, err = alienEntries(ctx, tx, id)
		if err != nil {
			return err
		}
		out.ProjectContext, err = alienProjectBundle(ctx, tx, out.Task.ProjectID)
		return err
	})
	return out, err
}

// All guest mutations lock the agent before the task. Revocation takes the same
// locks, fencing requests that authenticated just before credentials changed.
func lockAlienGuest(ctx context.Context, tx pgx.Tx, identity AlienIdentity) (int, error) {
	if identity.OrganizationID != OrganizationID(ctx) {
		return 0, ErrNotFound
	}
	var limit int
	var status string
	if err := tx.QueryRow(ctx, "SELECT max_concurrency,status FROM alien_agents WHERE id=$1 FOR UPDATE", identity.AgentID).Scan(&limit, &status); err != nil {
		return 0, err
	}
	if status != "active" {
		return 0, ErrNotFound
	}
	var valid bool
	if err := tx.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM alien_tokens WHERE id=$1 AND agent_id=$2 AND revoked_at IS NULL AND expires_at>now())", identity.CredentialID, identity.AgentID).Scan(&valid); err != nil {
		return 0, err
	}
	if !valid {
		return 0, ErrNotFound
	}
	return limit, nil
}
func (s *Store) ClaimAlienTask(ctx context.Context, identity AlienIdentity, id string) (AlienClaim, error) {
	var out AlienClaim
	err := s.tx(ctx, func(tx pgx.Tx) error {
		var err error
		var supervised bool
		if err = tx.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM alien_runtime_workers WHERE agent_id=$1)", identity.AgentID).Scan(&supervised); err != nil {
			return err
		}
		if supervised {
			return &Conflict{Message: "use the supervised runtime claim endpoint"}
		}
		out, err = claimAlienTaskTx(ctx, tx, identity, id)
		return err
	})
	return out, err
}
func validateAlienLease(ctx context.Context, tx pgx.Tx, identity AlienIdentity, id, lease string) error {
	var valid bool
	err := tx.QueryRow(ctx, "SELECT status='running' AND lease_until>now() AND lease_token=$3 AND credential_id=$4 FROM alien_tasks WHERE id=$1 AND agent_id=$2 FOR UPDATE", id, identity.AgentID, lease, identity.CredentialID).Scan(&valid)
	if err != nil {
		return err
	}
	if !valid {
		return ErrConflict
	}
	return nil
}
func (s *Store) RenewAlienLease(ctx context.Context, identity AlienIdentity, id, lease string, release bool) error {
	return s.tx(ctx, func(tx pgx.Tx) error {
		if _, err := lockAlienGuest(ctx, tx, identity); err != nil {
			return err
		}
		var supervised bool
		if err := tx.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM alien_runtime_attempts WHERE task_id=$1 AND status='running')", id).Scan(&supervised); err != nil {
			return err
		}
		if supervised {
			return ErrConflict
		}
		if err := validateAlienLease(ctx, tx, identity, id, lease); err != nil {
			return err
		}
		if release {
			if _, err := tx.Exec(ctx, "UPDATE alien_tasks SET status='queued',lease_token=NULL,lease_until=NULL,credential_id=NULL,updated_at=now() WHERE id=$1", id); err != nil {
				return err
			}
			return event(ctx, tx, "", "user", "alien.task_released", id, map[string]string{"agent_id": identity.AgentID})
		}
		if _, err := tx.Exec(ctx, "UPDATE alien_tasks SET lease_until=now()+interval '5 minutes',updated_at=now() WHERE id=$1", id); err != nil {
			return err
		}
		return event(ctx, tx, "", "user", "alien.heartbeat", id, map[string]string{"agent_id": identity.AgentID})
	})
}
func existingAlienEntry(ctx context.Context, tx pgx.Tx, id, key, hash string) (string, error) {
	var entry, saved string
	err := tx.QueryRow(ctx, "SELECT id,request_hash FROM alien_entries WHERE task_id=$1 AND operation_key=$2", id, key).Scan(&entry, &saved)
	if err == pgx.ErrNoRows {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	if saved != hash {
		return "", ErrConflict
	}
	return entry, nil
}
func (s *Store) SaveAlienProgress(ctx context.Context, identity AlienIdentity, id, kind string, in AlienProgress) (string, error) {
	if kind != "checkpoint" && kind != "report" {
		return "", ErrInvalid
	}
	if err := ValidateAlienProgress(in); err != nil {
		return "", err
	}
	payload := in
	payload.Lease = ""
	hash := alienHash(payload)
	key := kind + "/" + in.Key
	entryID := ID()
	err := s.tx(ctx, func(tx pgx.Tx) error {
		if _, err := lockAlienGuest(ctx, tx, identity); err != nil {
			return err
		}
		// First bind the record to this guest, even on an idempotent redelivery.
		var agent string
		if err := tx.QueryRow(ctx, "SELECT agent_id FROM alien_tasks WHERE id=$1 AND agent_id=$2 FOR UPDATE", id, identity.AgentID).Scan(&agent); err != nil {
			return err
		}
		saved, err := existingAlienEntry(ctx, tx, id, key, hash)
		if err != nil {
			return err
		}
		if saved != "" {
			entryID = saved
			return nil
		}
		if in.Manifest == nil {
			var supervised bool
			if err = tx.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM alien_runtime_attempts WHERE task_id=$1 AND status='running')", id).Scan(&supervised); err != nil {
				return err
			}
			if supervised {
				return ErrInvalid
			}
		}
		if in.Manifest != nil {
			if err := validateRuntimeProgress(ctx, tx, identity, id, kind, in.Manifest); err != nil {
				return err
			}
		}
		if err := validateAlienLease(ctx, tx, identity, id, in.Lease); err != nil {
			return err
		}
		var count int
		if err := tx.QueryRow(ctx, "SELECT count(*) FROM alien_entries WHERE task_id=$1", id).Scan(&count); err != nil {
			return err
		}
		if count >= 1000 {
			return ErrConflict
		}
		if _, err := tx.Exec(ctx, "INSERT INTO alien_entries(id,task_id,kind,operation_key,request_hash,payload,actor) VALUES($1,$2,$3,$4,$5,$6,$7)", entryID, id, kind, key, hash, jsonBytes(payload), "alien:"+identity.AgentID); err != nil {
			return err
		}
		if kind == "report" {
			if _, err := tx.Exec(ctx, "UPDATE alien_tasks SET status='awaiting_review',lease_token=NULL,lease_until=NULL,credential_id=NULL,updated_at=now() WHERE id=$1", id); err != nil {
				return err
			}
		} else {
			if _, err := tx.Exec(ctx, "UPDATE alien_tasks SET updated_at=now(),lease_until=now()+interval '5 minutes' WHERE id=$1", id); err != nil {
				return err
			}
		}
		return event(ctx, tx, "", "user", "alien."+kind+"_saved", id, map[string]string{"entry_id": entryID, "agent_id": identity.AgentID, "usage": "client_reported"})
	})
	return entryID, err
}
func (s *Store) ReviewAlienTask(ctx context.Context, id string, in AlienReview) error {
	if in.Key == "" || len(in.Key) > 128 || in.ReportID == "" || len(in.Note) > 4000 || (in.Decision != "accept" && in.Decision != "request_changes") {
		return ErrInvalid
	}
	return s.tx(ctx, func(tx pgx.Tx) error {
		var status string
		if err := tx.QueryRow(ctx, "SELECT status FROM alien_tasks WHERE id=$1 FOR UPDATE", id).Scan(&status); err != nil {
			return err
		}
		saved, err := existingAlienEntry(ctx, tx, id, "review/"+in.Key, alienHash(in))
		if err != nil {
			return err
		}
		if saved != "" {
			return nil
		}
		if status != "awaiting_review" {
			return ErrConflict
		}
		var report string
		if err := tx.QueryRow(ctx, "SELECT id FROM alien_entries WHERE task_id=$1 AND kind='report' ORDER BY created_at DESC,id DESC LIMIT 1", id).Scan(&report); err != nil {
			return err
		}
		if report != in.ReportID {
			return ErrConflict
		}
		entry := ID()
		if _, err := tx.Exec(ctx, "INSERT INTO alien_entries(id,task_id,kind,operation_key,request_hash,payload,actor) VALUES($1,$2,'review',$3,$4,$5,$6)", entry, id, "review/"+in.Key, alienHash(in), jsonBytes(in), auditActor(ctx, "user")); err != nil {
			return err
		}
		next := "accepted"
		if in.Decision == "request_changes" {
			next = "queued"
		}
		if _, err := tx.Exec(ctx, "UPDATE alien_tasks SET status=$2,updated_at=now() WHERE id=$1", id, next); err != nil {
			return err
		}
		return event(ctx, tx, "", "user", "alien.handoff_reviewed", id, in)
	})
}
func (s *Store) CancelAlienTask(ctx context.Context, id string) error {
	return s.tx(ctx, func(tx pgx.Tx) error {
		var status string
		if err := tx.QueryRow(ctx, "SELECT status FROM alien_tasks WHERE id=$1 FOR UPDATE", id).Scan(&status); err != nil {
			return err
		}
		if status == "canceled" {
			return nil
		}
		if status == "accepted" {
			return ErrConflict
		}
		if _, err := tx.Exec(ctx, "UPDATE alien_tasks SET status='canceled',lease_token=NULL,lease_until=NULL,credential_id=NULL,updated_at=now() WHERE id=$1", id); err != nil {
			return err
		}
		return event(ctx, tx, "", "user", "alien.task_canceled", id, map[string]string{"status": "canceled"})
	})
}

// Accepted handoffs are bounded memory, not an instruction or verified evidence.
func (s *Store) AlienHandoffs(ctx context.Context, projectID string) ([]json.RawMessage, error) {
	out := []json.RawMessage{}
	err := s.tx(ctx, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT jsonb_build_object('task_id',t.id,'ref',t.ref,'project_id',t.project_id,'title',t.title,'agent_id',t.agent_id,'report_id',e.id,'summary',left(e.payload->>'summary',1000),
 'artifacts',ARRAY(SELECT left(v,150) FROM jsonb_array_elements_text(CASE WHEN jsonb_typeof(e.payload->'artifacts')='array' THEN e.payload->'artifacts' ELSE '[]'::jsonb END) v LIMIT 3),
 'tests',ARRAY(SELECT left(v,150) FROM jsonb_array_elements_text(CASE WHEN jsonb_typeof(e.payload->'tests')='array' THEN e.payload->'tests' ELSE '[]'::jsonb END) v LIMIT 3),
 'detail','Summary and references are bounded excerpts; inspect the full report in Mission Control','trust','client-reported, human accepted; independently verify claims') FROM alien_tasks t JOIN LATERAL (SELECT id,payload FROM alien_entries WHERE task_id=t.id AND kind='report' ORDER BY created_at DESC,id DESC LIMIT 1) e ON true WHERE t.status='accepted' AND t.project_id=$1 ORDER BY t.updated_at DESC LIMIT 5`, projectID)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var raw json.RawMessage
			if err := rows.Scan(&raw); err != nil {
				return err
			}
			out = append(out, raw)
		}
		return rows.Err()
	})
	return out, err
}

func claimAlienTaskTx(ctx context.Context, tx pgx.Tx, identity AlienIdentity, id string) (AlienClaim, error) {
	var out AlienClaim
	err := func() error {
		limit, err := lockAlienGuest(ctx, tx, identity)
		if err != nil {
			return err
		}
		t, err := scanAlienTask(tx.QueryRow(ctx, alienTaskSelect+" WHERE id=$1 AND agent_id=$2 FOR UPDATE", id, identity.AgentID))
		if err != nil {
			return err
		}
		var claimable bool
		if err := tx.QueryRow(ctx, "SELECT status='queued' OR (status='running' AND lease_until<=now()) FROM alien_tasks WHERE id=$1", id).Scan(&claimable); err != nil {
			return err
		}
		if !claimable {
			return ErrConflict
		}
		var count int
		if err := tx.QueryRow(ctx, "SELECT count(*) FROM alien_tasks WHERE agent_id=$1 AND status='running' AND lease_until>now()", identity.AgentID).Scan(&count); err != nil {
			return err
		}
		if count >= limit {
			return fmt.Errorf("%w: agent concurrency limit reached", ErrConflict)
		}
		out.Lease = ID()
		shared, err := currentAlienProjectContext(ctx, tx, t.ProjectID)
		if err != nil {
			return err
		}
		// Pin the exact rule/setup revision for this claim. Original task scope
		// remains frozen; a later claim can pick up a newer project revision.
		var packet map[string]any
		if err = json.Unmarshal(t.Context, &packet); err != nil {
			return err
		}
		packet["project_context"] = shared
		rules, err := currentWorkingRules(ctx, tx)
		if err != nil {
			return err
		}
		packet["working_rules"] = rules
		packet["working_rules_instructions"] = WorkingRulesInstructions(rules)
		t.Context = jsonBytes(packet)
		if _, err = tx.Exec(ctx, "UPDATE alien_tasks SET context=$2 WHERE id=$1", id, t.Context); err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, `UPDATE alien_tasks SET status='running',lease_token=$2,credential_id=$3,lease_until=now()+interval '5 minutes',updated_at=now() WHERE id=$1 RETURNING lease_until`, id, out.Lease, identity.CredentialID).Scan(&t.LeaseUntil); err != nil {
			return err
		}
		t.Status = "running"
		t.LeaseActive = true
		out.Task = t
		out.ProjectContext, err = alienProjectBundle(ctx, tx, t.ProjectID)
		if err != nil {
			return err
		}
		out.Entries, err = alienEntries(ctx, tx, id)
		if err != nil {
			return err
		}
		claimEvent := map[string]any{"agent_id": identity.AgentID}
		if rules.Version > 0 {
			claimEvent["working_rules_id"] = rules.ID
			claimEvent["working_rules_version"] = rules.Version
		}
		if shared != nil {
			claimEvent["project_context_id"] = shared.ID
			claimEvent["project_context_version"] = shared.Version
		}
		return event(ctx, tx, "", "user", "alien.task_claimed", id, claimEvent)
	}()
	return out, err
}
