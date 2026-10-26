package state

import (
	"context"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"
)

type ExternalPrincipal struct {
	User       User
	Membership Membership
}

const BootstrapOrganizationID = "org_bootstrap"

type organizationKey struct{}

// WithOrganization binds the only organization that repository operations in
// ctx may access. HTTP authentication and Temporal workflow inputs establish
// this value before touching private state.
func WithOrganization(ctx context.Context, organizationID string) context.Context {
	return context.WithValue(ctx, organizationKey{}, strings.TrimSpace(organizationID))
}

func OrganizationID(ctx context.Context) string {
	if id, ok := ctx.Value(organizationKey{}).(string); ok && id != "" {
		return id
	}
	// Local v0.2 callers and legacy workflows belong to the migrated bootstrap
	// organization. Production disables bootstrap authentication and all new
	// HTTP/workflow paths bind an explicit organization.
	return BootstrapOrganizationID
}

type Organization struct {
	ID         string `json:"id"`
	ExternalID string `json:"external_id,omitempty"`
	Slug       string `json:"slug"`
	Name       string `json:"name"`
	Status     string `json:"status"`
}

type Membership struct {
	OrganizationID string       `json:"organization_id"`
	UserID         string       `json:"user_id"`
	ExternalID     string       `json:"external_id,omitempty"`
	Role           string       `json:"role"`
	Status         string       `json:"status"`
	Organization   Organization `json:"organization"`
}

func bindOrganization(ctx context.Context, tx pgx.Tx) error {
	id := OrganizationID(ctx)
	if id == "" {
		return errors.New("organization context is required")
	}
	_, err := tx.Exec(ctx, "SELECT set_config('jarvis.organization_id',$1,true)", id)
	return err
}

func (s *Store) OrganizationIDs(ctx context.Context) ([]string, error) {
	rows, err := s.Pool.Query(ctx, "SELECT id FROM organizations WHERE status='active' ORDER BY id")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ids []string
	for rows.Next() {
		var id string
		if err = rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

func (s *Store) Memberships(ctx context.Context, userID string) ([]Membership, error) {
	rows, err := s.Pool.Query(ctx, `SELECT m.organization_id,m.user_id,COALESCE(m.external_id,''),m.role,m.status,
	 o.id,COALESCE(o.external_id,''),o.slug,o.name,o.status
	 FROM organization_memberships m JOIN organizations o ON o.id=m.organization_id
	 WHERE m.user_id=$1 AND m.status='active' AND o.status='active' ORDER BY o.name,o.id`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := []Membership{}
	for rows.Next() {
		var m Membership
		if err = rows.Scan(&m.OrganizationID, &m.UserID, &m.ExternalID, &m.Role, &m.Status,
			&m.Organization.ID, &m.Organization.ExternalID, &m.Organization.Slug, &m.Organization.Name, &m.Organization.Status); err != nil {
			return nil, err
		}
		result = append(result, m)
	}
	return result, rows.Err()
}

func (s *Store) ExternalPrincipal(ctx context.Context, externalUserID, externalOrganizationID string) (ExternalPrincipal, error) {
	var result ExternalPrincipal
	if externalUserID == "" || externalOrganizationID == "" {
		return result, ErrNotFound
	}
	err := s.Pool.QueryRow(ctx, `SELECT u.id,u.name,u.email,m.role,u.status,u.created_at,
	 m.organization_id,m.user_id,COALESCE(m.external_id,''),m.role,m.status,
	 o.id,COALESCE(o.external_id,''),o.slug,o.name,o.status
	 FROM users u JOIN organization_memberships m ON m.user_id=u.id
	 JOIN organizations o ON o.id=m.organization_id
	 WHERE u.external_id=$1 AND o.external_id=$2 AND u.status='active' AND m.status='active' AND o.status='active'`,
		externalUserID, externalOrganizationID).Scan(
		&result.User.ID, &result.User.Name, &result.User.Email, &result.User.Role, &result.User.Status, &result.User.CreatedAt,
		&result.Membership.OrganizationID, &result.Membership.UserID, &result.Membership.ExternalID, &result.Membership.Role, &result.Membership.Status,
		&result.Membership.Organization.ID, &result.Membership.Organization.ExternalID, &result.Membership.Organization.Slug, &result.Membership.Organization.Name, &result.Membership.Organization.Status)
	result.User.OrganizationID = result.Membership.OrganizationID
	return result, normalize(err)
}
