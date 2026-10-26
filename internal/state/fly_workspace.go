package state

import (
	"context"
	"encoding/json"
	"math"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// FlyIdea is project content, never executable instructions or tool authority.
type FlyIdea struct {
	ID               string   `json:"id"`
	Title            string   `json:"title"`
	Status           string   `json:"status"`
	Category         string   `json:"category"`
	Phase            string   `json:"phase"`
	X                float64  `json:"x"`
	Y                float64  `json:"y"`
	ShortDescription string   `json:"shortDescription"`
	FullDescription  string   `json:"fullDescription"`
	Achievements     string   `json:"achievements"`
	Impact           string   `json:"impact"`
	ScientificValue  string   `json:"scientificValue"`
	PublicAttention  string   `json:"publicAttention"`
	Difficulty       string   `json:"difficulty"`
	Dependencies     []string `json:"dependencies"`
	NextStep         string   `json:"nextStep"`
	Notes            string   `json:"notes"`
	Priority         float64  `json:"priority"`
	ImpactScore      float64  `json:"impactScore"`
	FeasibilityScore float64  `json:"feasibilityScore"`
	Progress         float64  `json:"progress"`
	Tags             []string `json:"tags"`
}
type FlyWorkspaceInput struct {
	BaseVersion int       `json:"base_version"`
	Key         string    `json:"operation_key"`
	Ideas       []FlyIdea `json:"ideas"`
}
type FlyWorkspace struct {
	ProjectID  string     `json:"project_id"`
	RevisionID string     `json:"revision_id,omitempty"`
	Ref        string     `json:"ref,omitempty"`
	Version    int        `json:"version"`
	Ideas      []FlyIdea  `json:"ideas"`
	UpdatedAt  *time.Time `json:"updated_at"`
	UpdatedBy  string     `json:"updated_by"`
}

var flyIdeaID = regexp.MustCompile(`^[A-Za-z0-9_-]{1,80}$`)
var flyStatuses = map[string]bool{"": true, "Researching": true, "Prototype": true, "In progress": true, "Implemented": true, "Experimental": true, "Concept": true, "Research idea": true, "Not started": true}
var flyPhases = map[string]bool{"": true, "Learn": true, "Remember": true, "Play": true, "Communicate": true, "Evolve": true, "Speciate": true, "Impact": true}

func ValidateFlyWorkspace(in FlyWorkspaceInput) error {
	if in.BaseVersion < 0 || in.Key == "" || len(in.Key) > 128 || in.Ideas == nil || len(in.Ideas) > 1000 {
		return ErrInvalid
	}
	raw, err := json.Marshal(in)
	if err != nil || len(raw) > 256<<10 {
		return ErrInvalid
	}
	seen := map[string]bool{}
	for _, idea := range in.Ideas {
		if !flyIdeaID.MatchString(idea.ID) || seen[idea.ID] || strings.TrimSpace(idea.Title) == "" || len(idea.Title) > 240 || strings.TrimSpace(idea.ShortDescription) == "" || len(idea.ShortDescription) > 2000 || !flyStatuses[idea.Status] || !flyPhases[idea.Phase] {
			return ErrInvalid
		}
		seen[idea.ID] = true
		for _, text := range []string{idea.Title, idea.ShortDescription, idea.Category, idea.FullDescription, idea.Achievements, idea.Impact, idea.ScientificValue, idea.PublicAttention, idea.Difficulty, idea.NextStep, idea.Notes} {
			if len(text) > 8000 || strings.ContainsRune(text, 0) {
				return ErrInvalid
			}
		}
		for _, score := range []float64{idea.X, idea.Y, idea.Priority, idea.ImpactScore, idea.FeasibilityScore, idea.Progress} {
			if math.IsNaN(score) || math.IsInf(score, 0) || score < 0 || score > 100 {
				return ErrInvalid
			}
		}
		for _, list := range [][]string{idea.Tags, idea.Dependencies} {
			if len(list) > 50 {
				return ErrInvalid
			}
			for _, value := range list {
				if len(value) > 200 || strings.ContainsRune(value, 0) {
					return ErrInvalid
				}
			}
		}
	}
	return nil
}

const flyWorkspaceSQL = `SELECT project_id,id,ref,version,ideas,created_at,actor FROM fly_workspace_versions`

func scanFlyWorkspace(row pgx.Row) (FlyWorkspace, error) {
	var out FlyWorkspace
	var raw []byte
	err := row.Scan(&out.ProjectID, &out.RevisionID, &out.Ref, &out.Version, &raw, &out.UpdatedAt, &out.UpdatedBy)
	if err == nil {
		err = json.Unmarshal(raw, &out.Ideas)
	}
	return out, err
}
func (s *Store) FlyWorkspace(ctx context.Context, project string) (FlyWorkspace, error) {
	out := FlyWorkspace{ProjectID: project, Ideas: []FlyIdea{}}
	err := s.tx(ctx, func(tx pgx.Tx) error {
		var id string
		if err := tx.QueryRow(ctx, "SELECT id FROM projects WHERE id=$1", project).Scan(&id); err != nil {
			return err
		}
		saved, err := scanFlyWorkspace(tx.QueryRow(ctx, flyWorkspaceSQL+" WHERE project_id=$1 ORDER BY version DESC LIMIT 1", project))
		if err == pgx.ErrNoRows {
			return nil
		}
		if err == nil {
			out = saved
		}
		return err
	})
	return out, err
}
func (s *Store) SaveFlyWorkspace(ctx context.Context, project string, in FlyWorkspaceInput) (FlyWorkspace, error) {
	var out FlyWorkspace
	if err := ValidateFlyWorkspace(in); err != nil {
		return out, err
	}
	in.Ideas = append([]FlyIdea{}, in.Ideas...)
	for index := range in.Ideas {
		if in.Ideas[index].Tags == nil {
			in.Ideas[index].Tags = []string{}
		}
		if in.Ideas[index].Dependencies == nil {
			in.Ideas[index].Dependencies = []string{}
		}
	}
	hash := alienHash(in)
	err := s.tx(ctx, func(tx pgx.Tx) error {
		var id string
		if err := tx.QueryRow(ctx, "SELECT id FROM projects WHERE id=$1 AND status<>'archived' FOR UPDATE", project).Scan(&id); err != nil {
			return err
		}
		var priorHash string
		err := tx.QueryRow(ctx, "SELECT request_hash FROM fly_workspace_versions WHERE project_id=$1 AND operation_key=$2", project, in.Key).Scan(&priorHash)
		if err == nil {
			if priorHash != hash {
				return ErrConflict
			}
			out, err = scanFlyWorkspace(tx.QueryRow(ctx, flyWorkspaceSQL+" WHERE project_id=$1 AND operation_key=$2", project, in.Key))
			return err
		}
		if err != pgx.ErrNoRows {
			return err
		}
		var version int
		if err = tx.QueryRow(ctx, "SELECT COALESCE(max(version),0) FROM fly_workspace_versions WHERE project_id=$1", project).Scan(&version); err != nil {
			return err
		}
		if version != in.BaseVersion {
			return &Conflict{Message: "The project workspace changed. Export your draft and reload the latest saved version before merging."}
		}
		id = ID()
		_, err = tx.Exec(ctx, `INSERT INTO fly_workspace_versions(id,project_id,version,ideas,operation_key,request_hash,actor) VALUES($1,$2,$3,$4,$5,$6,$7)`, id, project, version+1, jsonBytes(in.Ideas), in.Key, hash, auditActor(ctx, "user"))
		if err != nil {
			return err
		}
		out, err = scanFlyWorkspace(tx.QueryRow(ctx, flyWorkspaceSQL+" WHERE id=$1", id))
		if err != nil {
			return err
		}
		return event(ctx, tx, "", "user", "fly.workspace.saved", id, map[string]any{"project_id": project, "version": out.Version, "idea_count": len(out.Ideas)})
	})
	return out, err
}
