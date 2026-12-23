package state

import (
	"context"
	"github.com/jackc/pgx/v5"
	"time"
)

type ProjectSiteAccess struct {
	ProjectID   string    `json:"project_id"`
	RequireAuth bool      `json:"require_auth"`
	Version     int       `json:"version"`
	UpdatedBy   string    `json:"updated_by"`
	UpdatedAt   time.Time `json:"updated_at"`
}
type ProjectSiteAccessInput struct {
	RequireAuth  *bool  `json:"require_auth"`
	Version      int    `json:"version"`
	OperationKey string `json:"operation_key"`
}

func ValidateProjectSiteAccess(in ProjectSiteAccessInput) error {
	if in.RequireAuth == nil || in.Version < 0 || in.OperationKey == "" || len(in.OperationKey) > 128 {
		return ErrInvalid
	}
	return nil
}
func siteAccessRow(ctx context.Context, tx pgx.Tx, id string, lock bool) (ProjectSiteAccess, string, error) {
	var a ProjectSiteAccess
	var key string
	query := `SELECT id,website_auth_required,website_access_version,website_access_updated_by,website_access_updated_at,website_access_operation_key FROM projects WHERE id=$1 OR ref=$1`
	if lock {
		query += " FOR UPDATE"
	}
	err := tx.QueryRow(ctx, query, id).Scan(&a.ProjectID, &a.RequireAuth, &a.Version, &a.UpdatedBy, &a.UpdatedAt, &key)
	return a, key, normalize(err)
}
func (s *Store) ProjectSiteAccess(ctx context.Context, id string) (ProjectSiteAccess, error) {
	var a ProjectSiteAccess
	err := s.tx(ctx, func(tx pgx.Tx) error { var err error; a, _, err = siteAccessRow(ctx, tx, id, false); return err })
	return a, err
}
func (s *Store) UpdateProjectSiteAccess(ctx context.Context, id string, in ProjectSiteAccessInput) (ProjectSiteAccess, error) {
	if err := ValidateProjectSiteAccess(in); err != nil {
		return ProjectSiteAccess{}, err
	}
	var a ProjectSiteAccess
	err := s.tx(ctx, func(tx pgx.Tx) error {
		var key string
		var err error
		a, key, err = siteAccessRow(ctx, tx, id, true)
		if err != nil {
			return err
		}
		if key == in.OperationKey {
			if a.RequireAuth == *in.RequireAuth && a.Version == in.Version+1 {
				return nil
			}
			return ErrConflict
		}
		if a.Version != in.Version {
			return ErrConflict
		}
		if err = tx.QueryRow(ctx, `UPDATE projects SET website_auth_required=$2,website_access_version=website_access_version+1,website_access_updated_by=$3,website_access_updated_at=now(),website_access_operation_key=$4,updated_at=now() WHERE id=$1 RETURNING website_auth_required,website_access_version,website_access_updated_by,website_access_updated_at`, a.ProjectID, *in.RequireAuth, auditActor(ctx, "user"), in.OperationKey).Scan(&a.RequireAuth, &a.Version, &a.UpdatedBy, &a.UpdatedAt); err != nil {
			return err
		}
		return event(ctx, tx, "", "user", "project.site_access.changed", a.ProjectID, map[string]any{"require_auth": a.RequireAuth, "version": a.Version, "operation_key": in.OperationKey})
	})
	return a, normalize(err)
}

// PublicProjectSiteRequiresAuth is the sole anonymous policy lookup. Its DB
// function returns one boolean and cannot read arbitrary tenant records.
func (s *Store) PublicProjectSiteRequiresAuth(ctx context.Context, id string) (bool, error) {
	required := true
	err := s.Pool.QueryRow(ctx, "SELECT jarvis_project_site_requires_auth($1)", id).Scan(&required)
	return required, err
}
