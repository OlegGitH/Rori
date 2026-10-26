package state

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

type AlienAgentInput struct {
	Name           string   `json:"name"`
	Provider       string   `json:"provider"`
	Runtime        string   `json:"runtime"`
	Model          string   `json:"model"`
	ProjectIDs     []string `json:"project_ids"`
	MaxConcurrency int      `json:"max_concurrency"`
}
type AlienAgent struct {
	AlienAgentInput
	ID        string    `json:"id"`
	Ref       string    `json:"ref"`
	Status    string    `json:"status"`
	CreatedAt time.Time `json:"created_at"`
}
type AlienIdentity struct{ OrganizationID, AgentID, CredentialID string }
type AlienToken struct {
	ID        string     `json:"id"`
	Token     string     `json:"token,omitempty"`
	ExpiresAt time.Time  `json:"expires_at"`
	RevokedAt *time.Time `json:"revoked_at"`
}

func ValidateAlienAgent(in AlienAgentInput) error {
	if strings.TrimSpace(in.Name) == "" || len(in.Name) > 120 || strings.TrimSpace(in.Provider) == "" || len(in.Provider) > 80 || strings.TrimSpace(in.Runtime) == "" || len(in.Runtime) > 120 || len(in.Model) > 160 || in.MaxConcurrency < 1 || in.MaxConcurrency > 8 || len(in.ProjectIDs) < 1 || len(in.ProjectIDs) > 100 {
		return fmt.Errorf("%w: specify a name, provider, runtime, 1–100 projects and concurrency 1–8", ErrInvalid)
	}
	seen := map[string]bool{}
	for _, id := range in.ProjectIDs {
		if id == "" || len(id) > 128 || seen[id] {
			return ErrInvalid
		}
		seen[id] = true
	}
	return nil
}
func (s *Store) CreateAlienAgent(ctx context.Context, in AlienAgentInput) (string, error) {
	if err := ValidateAlienAgent(in); err != nil {
		return "", err
	}
	id := ID()
	err := s.tx(ctx, func(tx pgx.Tx) error {
		var n int
		if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1,0))", "aliens/"+OrganizationID(ctx)); err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, "SELECT count(*) FROM projects WHERE id=ANY($1)", in.ProjectIDs).Scan(&n); err != nil {
			return err
		}
		if n != len(in.ProjectIDs) {
			return ErrNotFound
		}
		if err := tx.QueryRow(ctx, "SELECT count(*) FROM alien_agents WHERE status<>'revoked'").Scan(&n); err != nil {
			return err
		}
		if n >= 100 {
			return ErrConflict
		}
		if _, err := tx.Exec(ctx, `INSERT INTO alien_agents(id,name,provider,runtime,model,max_concurrency,created_by) VALUES($1,$2,$3,$4,$5,$6,$7)`, id, strings.TrimSpace(in.Name), strings.TrimSpace(in.Provider), strings.TrimSpace(in.Runtime), in.Model, in.MaxConcurrency, actorUserID(ctx)); err != nil {
			return err
		}
		for _, p := range in.ProjectIDs {
			if _, err := tx.Exec(ctx, "INSERT INTO alien_agent_projects(agent_id,project_id) VALUES($1,$2)", id, p); err != nil {
				return err
			}
		}
		return event(ctx, tx, "", "user", "alien.registered", id, in)
	})
	return id, normalize(err)
}
func (s *Store) AlienAgents(ctx context.Context) ([]AlienAgent, error) { return s.alienAgents(ctx, "") }
func (s *Store) AlienAgent(ctx context.Context, id string) (AlienAgent, error) {
	out, err := s.alienAgents(ctx, id)
	if err != nil {
		return AlienAgent{}, err
	}
	if len(out) != 1 {
		return AlienAgent{}, ErrNotFound
	}
	return out[0], nil
}
func (s *Store) alienAgents(ctx context.Context, id string) ([]AlienAgent, error) {
	out := []AlienAgent{}
	err := s.tx(ctx, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT id,ref,name,provider,runtime,model,max_concurrency,status,created_at,ARRAY(SELECT project_id FROM alien_agent_projects p WHERE p.agent_id=a.id ORDER BY project_id) FROM alien_agents a WHERE ($1='' OR a.id=$1) ORDER BY created_at DESC LIMIT 100`, id)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var a AlienAgent
			if err := rows.Scan(&a.ID, &a.Ref, &a.Name, &a.Provider, &a.Runtime, &a.Model, &a.MaxConcurrency, &a.Status, &a.CreatedAt, &a.ProjectIDs); err != nil {
				return err
			}
			out = append(out, a)
		}
		return rows.Err()
	})
	return out, normalize(err)
}
func (s *Store) SetAlienStatus(ctx context.Context, id, status string) error {
	if status != "active" && status != "suspended" && status != "revoked" {
		return ErrInvalid
	}
	return s.tx(ctx, func(tx pgx.Tx) error {
		var previous string
		if err := tx.QueryRow(ctx, "SELECT status FROM alien_agents WHERE id=$1 FOR UPDATE", id).Scan(&previous); err != nil {
			return err
		}
		if previous == "revoked" && status != "revoked" {
			return ErrConflict
		}
		if previous == status {
			return nil
		}
		if _, err := tx.Exec(ctx, "UPDATE alien_agents SET status=$2 WHERE id=$1", id, status); err != nil {
			return err
		}
		if status != "active" {
			if _, err := tx.Exec(ctx, `UPDATE alien_tasks SET status='queued',lease_token=NULL,lease_until=NULL,credential_id=NULL,updated_at=now() WHERE agent_id=$1 AND status='running'`, id); err != nil {
				return err
			}
		}
		return event(ctx, tx, "", "user", "alien.status", id, map[string]string{"status": status})
	})
}
func (s *Store) IssueAlienToken(ctx context.Context, id string, hours int) (AlienToken, error) {
	var out AlienToken
	if hours < 1 || hours > 168 {
		return out, ErrInvalid
	}
	secret := make([]byte, 32)
	if _, err := rand.Read(secret); err != nil {
		return out, err
	}
	out.ID = ID()
	out.Token = "jv_alien_" + base64.RawURLEncoding.EncodeToString(secret)
	hash := sha256.Sum256([]byte(out.Token))
	err := s.tx(ctx, func(tx pgx.Tx) error {
		var status string
		if err := tx.QueryRow(ctx, "SELECT status FROM alien_agents WHERE id=$1 FOR UPDATE", id).Scan(&status); err != nil {
			return err
		}
		if status != "active" {
			return ErrConflict
		}
		var count int
		if err := tx.QueryRow(ctx, "SELECT count(*) FROM alien_tokens WHERE agent_id=$1 AND revoked_at IS NULL AND expires_at>now()", id).Scan(&count); err != nil {
			return err
		}
		if count >= 10 {
			return ErrConflict
		}
		if err := tx.QueryRow(ctx, `INSERT INTO alien_tokens(id,agent_id,token_hash,expires_at) VALUES($1,$2,$3,now()+make_interval(hours=>$4)) RETURNING expires_at`, out.ID, id, hash[:], hours).Scan(&out.ExpiresAt); err != nil {
			return err
		}
		return event(ctx, tx, "", "user", "alien.token_issued", out.ID, map[string]any{"agent_id": id, "expires_at": out.ExpiresAt})
	})
	if err != nil {
		return AlienToken{}, normalize(err)
	}
	return out, nil
}
func (s *Store) AlienTokens(ctx context.Context, id string) ([]AlienToken, error) {
	out := []AlienToken{}
	err := s.tx(ctx, func(tx pgx.Tx) error {
		var exists bool
		if err := tx.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM alien_agents WHERE id=$1)", id).Scan(&exists); err != nil {
			return err
		}
		if !exists {
			return ErrNotFound
		}
		rows, err := tx.Query(ctx, "SELECT id,expires_at,revoked_at FROM alien_tokens WHERE agent_id=$1 ORDER BY created_at DESC LIMIT 100", id)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var t AlienToken
			if err := rows.Scan(&t.ID, &t.ExpiresAt, &t.RevokedAt); err != nil {
				return err
			}
			out = append(out, t)
		}
		return rows.Err()
	})
	return out, err
}
func (s *Store) RevokeAlienToken(ctx context.Context, agentID, id string) error {
	return s.tx(ctx, func(tx pgx.Tx) error {
		// Lock the agent first: the same order as claims and status changes.
		var lock string
		if err := tx.QueryRow(ctx, "SELECT id FROM alien_agents WHERE id=$1 FOR UPDATE", agentID).Scan(&lock); err != nil {
			return err
		}
		result, err := tx.Exec(ctx, "UPDATE alien_tokens SET revoked_at=now() WHERE id=$1 AND agent_id=$2 AND revoked_at IS NULL", id, agentID)
		if err != nil {
			return err
		}
		if result.RowsAffected() == 0 {
			return ErrNotFound
		}
		if _, err := tx.Exec(ctx, `UPDATE alien_tasks SET status='queued',lease_token=NULL,lease_until=NULL,credential_id=NULL,updated_at=now() WHERE credential_id=$1 AND status='running'`, id); err != nil {
			return err
		}
		return event(ctx, tx, "", "user", "alien.token_revoked", id, map[string]string{"agent_id": agentID})
	})
}
func (s *Store) AuthenticateAlien(ctx context.Context, token string) (AlienIdentity, error) {
	var out AlienIdentity
	if !strings.HasPrefix(token, "jv_alien_") || len(token) != 52 {
		return out, ErrNotFound
	}
	hash := sha256.Sum256([]byte(token))
	err := s.Pool.QueryRow(ctx, "SELECT organization_id,agent_id,credential_id FROM jarvis_authenticate_alien($1)", hash[:]).Scan(&out.OrganizationID, &out.AgentID, &out.CredentialID)
	return out, normalize(err)
}
func alienHash(in any) string { sum := sha256.Sum256(jsonBytes(in)); return fmt.Sprintf("%x", sum) }
