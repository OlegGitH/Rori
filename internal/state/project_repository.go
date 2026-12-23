package state

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"

	"github.com/jackc/pgx/v5"
)

// ProjectInput is the typed create/update contract for projects. Pointer
// fields distinguish an omitted patch value from an explicit empty value.
type ProjectInput struct {
	Title             *string `json:"title"`
	Description       *string `json:"description"`
	Status            *string `json:"status"`
	ProjectType       *string `json:"project_type,omitempty"`
	DevelopmentStatus *string `json:"development_status,omitempty"`
	DeploymentStatus  *string `json:"deployment_status,omitempty"`
	Version           *string `json:"version,omitempty"`
	RepositoryURL     *string `json:"repository_url,omitempty"`
	ApplicationURL    *string `json:"application_url,omitempty"`
	LogsURL           *string `json:"logs_url,omitempty"`
}

// ObjectiveInput is deliberately narrower than ProjectInput. An objective can
// be associated with a project only when created; update cannot move it across
// an organization-scoped parent relationship.
type ObjectiveInput struct {
	Title       *string `json:"title"`
	Description *string `json:"description"`
	Status      *string `json:"status"`
	ProjectID   string  `json:"project_id,omitempty"`
}

func validRecordFields(title, description, status *string, creating bool) error {
	if creating && title == nil {
		return ErrInvalid
	}
	if title != nil && (strings.TrimSpace(*title) == "" || len(*title) > 512) {
		return ErrInvalid
	}
	if description != nil && len(*description) > 32<<10 {
		return ErrInvalid
	}
	if status != nil && *status != "active" && *status != "completed" && *status != "archived" {
		return ErrInvalid
	}
	return nil
}

func validProjectURL(value string) bool {
	if value == "" {
		return true
	}
	if len(value) > 2048 {
		return false
	}
	parsed, err := url.ParseRequestURI(value)
	return err == nil && (parsed.Scheme == "http" || parsed.Scheme == "https") && parsed.Host != "" && parsed.User == nil
}

func validateProjectInput(in ProjectInput, creating bool) error {
	if err := validRecordFields(in.Title, in.Description, in.Status, creating); err != nil {
		return err
	}
	if in.ProjectType != nil && !map[string]bool{"general": true, "software_delivery": true, "research": true, "security_operations": true, "operations": true}[*in.ProjectType] {
		return ErrInvalid
	}
	if in.DevelopmentStatus != nil && !map[string]bool{"planning": true, "development": true, "testing": true, "review": true, "ready": true, "maintenance": true, "paused": true}[*in.DevelopmentStatus] {
		return ErrInvalid
	}
	if in.DeploymentStatus != nil && !map[string]bool{"not_deployed": true, "deploying": true, "online": true, "degraded": true, "failed": true, "offline": true}[*in.DeploymentStatus] {
		return ErrInvalid
	}
	if in.Version != nil && len(*in.Version) > 128 {
		return ErrInvalid
	}
	for _, value := range []*string{in.RepositoryURL, in.ApplicationURL, in.LogsURL} {
		if value != nil && !validProjectURL(*value) {
			return ErrInvalid
		}
	}
	return nil
}

func (s *Store) CreateProject(ctx context.Context, in ProjectInput) (json.RawMessage, error) {
	if err := validateProjectInput(in, true); err != nil {
		return nil, err
	}
	id := ID()
	err := s.tx(ctx, func(tx pgx.Tx) error {
		if err := enforceOrganizationLimit(ctx, tx, "projects"); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO projects(id,title,description,status,owner_id,project_type,development_status,deployment_status,version,repository_url,application_url,logs_url)
			VALUES($1,$2,COALESCE($3,''),COALESCE($4,'active'),$5,COALESCE($6,'general'),COALESCE($7,'planning'),COALESCE($8,'not_deployed'),COALESCE($9,''),COALESCE($10,''),COALESCE($11,''),COALESCE($12,''))`,
			id, in.Title, in.Description, in.Status, actorUserID(ctx), in.ProjectType, in.DevelopmentStatus, in.DeploymentStatus, in.Version, in.RepositoryURL, in.ApplicationURL, in.LogsURL); err != nil {
			return err
		}
		return event(ctx, tx, "", "user", "project.created", id, map[string]any{})
	})
	if err != nil {
		return nil, err
	}
	return s.Project(ctx, id)
}

func (s *Store) UpdateProject(ctx context.Context, id string, in ProjectInput) (json.RawMessage, error) {
	if id == "" || validateProjectInput(in, false) != nil {
		return nil, ErrInvalid
	}
	err := s.tx(ctx, func(tx pgx.Tx) error {
		var found string
		if err := tx.QueryRow(ctx, `UPDATE projects SET title=COALESCE($2,title),description=COALESCE($3,description),status=COALESCE($4,status),project_type=COALESCE($5,project_type),development_status=COALESCE($6,development_status),deployment_status=COALESCE($7,deployment_status),version=COALESCE($8,version),repository_url=COALESCE($9,repository_url),application_url=COALESCE($10,application_url),logs_url=COALESCE($11,logs_url),updated_at=now()
			WHERE id=$1 OR ref=$1 RETURNING id`, id, in.Title, in.Description, in.Status, in.ProjectType, in.DevelopmentStatus, in.DeploymentStatus, in.Version, in.RepositoryURL, in.ApplicationURL, in.LogsURL).Scan(&found); err != nil {
			return err
		}
		id = found
		return event(ctx, tx, "", "user", "project.updated", id, map[string]any{})
	})
	if err != nil {
		return nil, normalize(err)
	}
	return s.Project(ctx, id)
}

func validateObjectiveInput(in ObjectiveInput, creating bool) error {
	if err := validRecordFields(in.Title, in.Description, in.Status, creating); err != nil {
		return err
	}
	if !creating && in.ProjectID != "" {
		return fmt.Errorf("%w: project association cannot be changed", ErrInvalid)
	}
	return nil
}

func (s *Store) CreateObjective(ctx context.Context, in ObjectiveInput) (json.RawMessage, error) {
	if err := validateObjectiveInput(in, true); err != nil {
		return nil, err
	}
	if in.ProjectID != "" {
		projectID, err := s.resolve(ctx, "projects", in.ProjectID)
		if err != nil {
			return nil, err
		}
		in.ProjectID = projectID
	}
	id := ID()
	err := s.tx(ctx, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "INSERT INTO objectives(id,title,description,status,project_id) VALUES($1,$2,COALESCE($3,''),COALESCE($4,'active'),$5)", id, in.Title, in.Description, in.Status, nullable(in.ProjectID)); err != nil {
			return err
		}
		return event(ctx, tx, "", "user", "objective.created", id, map[string]any{})
	})
	if err != nil {
		return nil, err
	}
	return s.Objective(ctx, id)
}

func (s *Store) UpdateObjective(ctx context.Context, id string, in ObjectiveInput) (json.RawMessage, error) {
	if id == "" {
		return nil, ErrInvalid
	}
	if err := validateObjectiveInput(in, false); err != nil {
		return nil, err
	}
	err := s.tx(ctx, func(tx pgx.Tx) error {
		var found string
		if err := tx.QueryRow(ctx, "UPDATE objectives SET title=COALESCE($2,title),description=COALESCE($3,description),status=COALESCE($4,status),updated_at=now() WHERE id=$1 OR ref=$1 RETURNING id", id, in.Title, in.Description, in.Status).Scan(&found); err != nil {
			return err
		}
		id = found
		return event(ctx, tx, "", "user", "objective.updated", id, map[string]any{})
	})
	if err != nil {
		return nil, normalize(err)
	}
	return s.Objective(ctx, id)
}

func (s *Store) Project(ctx context.Context, id string) (json.RawMessage, error) {
	return s.Get(ctx, "projects", id)
}

func (s *Store) Objective(ctx context.Context, id string) (json.RawMessage, error) {
	return s.Get(ctx, "objectives", id)
}
