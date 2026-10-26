package state

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

const investmentSource = "investment-idea-lab/v1"

// InvestmentContent is research supplied by a user, never an order or an authority grant.
type InvestmentContent struct {
	Kind         string   `json:"kind"`
	Universe     string   `json:"universe"`
	Horizon      string   `json:"horizon"`
	Hypothesis   string   `json:"hypothesis"`
	Logic        string   `json:"logic"`
	Evidence     string   `json:"evidence"`
	Risks        string   `json:"risks"`
	Invalidation string   `json:"invalidation"`
	NextCheck    string   `json:"next_check"`
	Sources      []string `json:"sources"`
	Origin       string   `json:"origin"`
}
type InvestmentIdeaInput struct {
	Title   string            `json:"title"`
	Content InvestmentContent `json:"content"`
	Key     string            `json:"-"`
}
type InvestmentIdea struct {
	ID        string             `json:"id"`
	Ref       string             `json:"ref"`
	ProjectID string             `json:"project_id"`
	Title     string             `json:"title"`
	Status    string             `json:"status"`
	CreatedAt time.Time          `json:"created_at"`
	Content   InvestmentContent  `json:"content"`
	Tracking  InvestmentTracking `json:"tracking"`
}

func (in InvestmentIdeaInput) Validate() error {
	if strings.TrimSpace(in.Title) == "" || len(in.Title) > 160 || in.Key == "" || len(in.Key) > 256 {
		return ErrInvalid
	}
	return validateInvestmentContent(in.Content)
}
func validateInvestmentContent(c InvestmentContent) error {
	if !map[string]bool{"pattern": true, "logic": true, "idea": true}[c.Kind] || !map[string]bool{"manual": true, "example": true}[c.Origin] || len(c.Sources) > 8 {
		return ErrInvalid
	}
	for _, text := range []string{c.Universe, c.Horizon, c.Hypothesis, c.Logic, c.Evidence, c.Risks, c.Invalidation, c.NextCheck} {
		if strings.TrimSpace(text) == "" || len(text) > 1500 {
			return ErrInvalid
		}
	}
	seen := map[string]bool{}
	for _, source := range c.Sources {
		if !validArticleURL(source) || len(source) > 2048 || seen[source] {
			return ErrInvalid
		}
		seen[source] = true
	}
	if len(jsonBytes(c)) > 12000 {
		return ErrInvalid
	}
	return nil
}

// Reuse durable, organization-scoped work inputs instead of creating a second
// persistence system. CreateWork commits its audit event and idempotency key
// with the input. Research cards are immutable submissions in this first release.
func (s *Store) CreateInvestmentIdea(ctx context.Context, project string, in InvestmentIdeaInput) (InvestmentIdea, error) {
	var out InvestmentIdea
	if project == "" || len(project) > 128 || in.Validate() != nil {
		return out, ErrInvalid
	}
	raw, err := s.CreateWork(ctx, WorkInput{Kind: "input", Title: in.Title, ProjectID: project, Key: in.Key, Brief: WorkBrief{
		Source: investmentSource, Content: string(jsonBytes(in.Content)), Priority: "normal", Sensitivity: "confidential",
	}})
	if err != nil {
		return out, err
	}
	var record struct {
		ID string `json:"id"`
	}
	if err = json.Unmarshal(raw, &record); err != nil {
		return out, err
	}
	return s.InvestmentIdea(ctx, record.ID)
}

const investmentSelect = `SELECT id,ref,project_id,title,created_at,brief->>'content' FROM work_items WHERE kind='input' AND brief->>'source'='investment-idea-lab/v1'`

func scanInvestmentIdea(row pgx.Row) (InvestmentIdea, error) {
	var out InvestmentIdea
	var raw string
	if err := row.Scan(&out.ID, &out.Ref, &out.ProjectID, &out.Title, &out.CreatedAt, &raw); err != nil {
		return out, err
	}
	if err := json.Unmarshal([]byte(raw), &out.Content); err != nil {
		return out, ErrInvalid
	}
	if err := validateInvestmentContent(out.Content); err != nil {
		return out, err
	}
	out.Status = "research"
	out.Tracking = unassessedInvestmentTracking(out.Content.Horizon)
	if out.Content.Sources == nil {
		out.Content.Sources = []string{}
	}
	return out, nil
}
func (s *Store) InvestmentIdea(ctx context.Context, id string) (InvestmentIdea, error) {
	var out InvestmentIdea
	if id == "" || len(id) > 128 {
		return out, ErrNotFound
	}
	err := s.tx(ctx, func(tx pgx.Tx) error {
		var err error
		out, err = scanInvestmentIdea(tx.QueryRow(ctx, investmentSelect+` AND id=$1`, id))
		return err
	})
	return out, err
}
func (s *Store) InvestmentIdeas(ctx context.Context, project string) ([]InvestmentIdea, error) {
	out := []InvestmentIdea{}
	if project == "" || len(project) > 128 {
		return out, ErrInvalid
	}
	err := s.tx(ctx, func(tx pgx.Tx) error {
		var found string
		if err := tx.QueryRow(ctx, `SELECT id FROM projects WHERE id=$1`, project).Scan(&found); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, investmentSelect+` AND project_id=$1 ORDER BY created_at DESC,id DESC LIMIT 100`, project)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			idea, err := scanInvestmentIdea(rows)
			if err == ErrInvalid {
				continue
			}
			if err != nil {
				return err
			}
			out = append(out, idea)
		}
		return rows.Err()
	})
	return out, err
}
