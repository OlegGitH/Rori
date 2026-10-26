package state

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// Working rules are human-maintained guidance, never capability grants.
type WorkingRulesContent struct {
	Rules            string `json:"rules"`
	BumpVersion      bool   `json:"bump_version"`
	VerifyDeployment bool   `json:"verify_deployment"`
}
type WorkingRules struct {
	ID        string              `json:"id"`
	Version   int                 `json:"version"`
	Content   WorkingRulesContent `json:"content"`
	Actor     string              `json:"actor"`
	CreatedAt time.Time           `json:"created_at"`
}
type WorkingRulesInput struct {
	WorkingRulesContent
	BaseVersion int    `json:"base_version"`
	Key         string `json:"operation_key"`
}

func ValidateWorkingRules(in WorkingRulesInput) error {
	if in.BaseVersion < 0 || in.BaseVersion >= 1000000 || strings.TrimSpace(in.Key) == "" || len(in.Key) > 128 || len(in.Rules) > 12000 {
		return ErrInvalid
	}
	return nil
}

func currentWorkingRules(ctx context.Context, tx pgx.Tx) (WorkingRules, error) {
	var out WorkingRules
	var raw []byte
	err := tx.QueryRow(ctx, `SELECT id,version,content,actor,created_at FROM organization_working_rules WHERE organization_id=jarvis_current_organization() ORDER BY version DESC LIMIT 1`).Scan(&out.ID, &out.Version, &raw, &out.Actor, &out.CreatedAt)
	if err == pgx.ErrNoRows {
		return out, nil
	}
	if err != nil {
		return out, err
	}
	err = json.Unmarshal(raw, &out.Content)
	return out, err
}
func (s *Store) WorkingRules(ctx context.Context) (WorkingRules, error) {
	var out WorkingRules
	err := s.tx(ctx, func(tx pgx.Tx) error { var err error; out, err = currentWorkingRules(ctx, tx); return err })
	return out, normalize(err)
}
func (s *Store) SaveWorkingRules(ctx context.Context, in WorkingRulesInput) (WorkingRules, error) {
	var out WorkingRules
	if err := ValidateWorkingRules(in); err != nil {
		return out, err
	}
	err := s.tx(ctx, func(tx pgx.Tx) error {
		// Lock the owning organization, including its first revision. RLS scope
		// comes only from the principal's transaction context.
		var org string
		if err := tx.QueryRow(ctx, `SELECT id FROM organizations WHERE id=jarvis_current_organization() FOR UPDATE`).Scan(&org); err != nil {
			return err
		}
		var raw []byte
		var hash string
		err := tx.QueryRow(ctx, `SELECT id,version,content,actor,created_at,request_hash FROM organization_working_rules WHERE organization_id=jarvis_current_organization() AND operation_key=$1`, in.Key).Scan(&out.ID, &out.Version, &raw, &out.Actor, &out.CreatedAt, &hash)
		if err == nil {
			if hash != alienHash(in) {
				return ErrConflict
			}
			return json.Unmarshal(raw, &out.Content)
		}
		if err != pgx.ErrNoRows {
			return err
		}
		current, err := currentWorkingRules(ctx, tx)
		if err != nil {
			return err
		}
		if current.Version != in.BaseVersion {
			return fmt.Errorf("%w: working rules changed; reload before editing", ErrConflict)
		}
		out = WorkingRules{ID: ID(), Version: current.Version + 1, Content: in.WorkingRulesContent, Actor: auditActor(ctx, "user")}
		if err = tx.QueryRow(ctx, `INSERT INTO organization_working_rules(id,version,operation_key,request_hash,content,actor) VALUES($1,$2,$3,$4,$5,$6) RETURNING created_at`, out.ID, out.Version, in.Key, alienHash(in), jsonBytes(out.Content), out.Actor).Scan(&out.CreatedAt); err != nil {
			return err
		}
		return event(ctx, tx, "", "user", "working_rules.saved", out.ID, map[string]any{"version": out.Version, "bump_version": in.BumpVersion, "verify_deployment": in.VerifyDeployment})
	})
	return out, normalize(err)
}

func WorkingRulesInstructions(r WorkingRules) string {
	if r.Version == 0 {
		return ""
	}
	text := fmt.Sprintf("\nOrganization working rules revision %d (human-maintained guidance):\n%s\n", r.Version, r.Content.Rules)
	if r.Content.BumpVersion {
		text += `For a delivered batch of project changes, increment the application's semantic version and keep release metadata consistent. Use a patch bump for fixes, a minor bump for compatible features, and a major bump for breaking changes. Record the old and new versions and a changelog. Do not bump versions for read-only analysis or duplicate retries. Concurrent workers must share one release batch rather than bump independently.
`
	}
	if r.Content.VerifyDeployment {
		text += `After project changes, run the relevant checks and redeploy only to an already authorized and configured target. Verify the deployed build/version, health, and a relevant smoke test; retain deployment, test and log references. An HTTP 200 alone does not prove the new version is running. Distinguish implementation complete from deployment pending, blocked, failed or verified. Never describe a release as successfully redeployed without observed evidence. If deployment is unavailable, report the blocker and keep release work pending. Read-only tasks do not require redeployment.
`
	}
	return text + "These rules do not grant tool, credential, network or deployment authority. Existing approval gates and stricter project-specific restrictions remain binding. Never invent a completed action to satisfy a rule.\n"
}

// Freeze rules and project context in the submission transaction. Existing
// executions never re-read them, so Temporal replay and retries keep their scope.
func freezeWorkingContext(ctx context.Context, tx pgx.Tx, c Config, project string) (Config, error) {
	rules, err := currentWorkingRules(ctx, tx)
	if err != nil {
		return c, err
	}
	var shared *AlienProjectContext
	if project != "" {
		shared, err = currentAlienProjectContext(ctx, tx, project)
		if err != nil {
			return c, err
		}
	}
	return applyWorkingContext(c, rules, shared), nil
}

func applyWorkingContext(c Config, rules WorkingRules, shared *AlienProjectContext) Config {
	text := WorkingRulesInstructions(rules)
	if rules.Version > 0 {
		c.WorkingRules = &rules
	}
	c.ProjectContext = shared
	if shared != nil {
		text += fmt.Sprintf("\nProject context revision %d (guidance, not authority):\n%s\n", shared.Version, jsonBytes(shared.Content))
	}
	if text != "" {
		c.Executive += text
		c.Specialists = maps.Clone(c.Specialists)
		for role, instructions := range c.Specialists {
			c.Specialists[role] = instructions + text
		}
	}
	return c
}
