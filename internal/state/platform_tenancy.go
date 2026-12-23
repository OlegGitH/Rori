package state

import (
	"context"
	"fmt"
	"net/mail"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// Platform level. A platform administrator runs the whole installation: it
// creates and suspends tenants (organizations), sets their limits and decides
// which projects another tenant may see. That is a different identity from an
// organization administrator, who runs one tenant, and it is never inferred
// from a membership role.

var organizationSlug = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{1,62}$`)

type PlatformAdmin struct {
	UserID    string    `json:"user_id"`
	Name      string    `json:"name"`
	Email     string    `json:"email"`
	GrantedBy string    `json:"granted_by"`
	CreatedAt time.Time `json:"created_at"`
}

type PlatformOrganization struct {
	Organization
	StatusReason string    `json:"status_reason"`
	MaxUsers     int       `json:"max_users"`
	MaxProjects  int       `json:"max_projects"`
	Users        int       `json:"users"`
	Projects     int       `json:"projects"`
	CreatedBy    string    `json:"created_by"`
	CreatedAt    time.Time `json:"created_at"`
}

type OrganizationInput struct {
	Name        string
	Slug        string
	AdminName   string
	AdminEmail  string
	MaxUsers    int
	MaxProjects int
}

type OrganizationUpdate struct {
	Name        *string
	Status      *string
	Reason      *string
	MaxUsers    *int
	MaxProjects *int
}

type CreatedOrganization struct {
	Organization PlatformOrganization `json:"organization"`
	Admin        User                 `json:"admin"`
	// Token is the one-time sign-in secret for the first administrator. It is
	// shown once and only its hash is stored.
	Token      *IssuedToken `json:"token,omitempty"`
	TokenError string       `json:"token_error,omitempty"`
}

type ProjectGrant struct {
	ID                     string     `json:"id"`
	ProjectID              string     `json:"project_id"`
	ProjectTitle           string     `json:"project_title"`
	SourceOrganizationID   string     `json:"source_organization_id"`
	SourceOrganizationName string     `json:"source_organization_name"`
	TargetOrganizationID   string     `json:"target_organization_id"`
	TargetOrganizationName string     `json:"target_organization_name"`
	Note                   string     `json:"note"`
	GrantedBy              string     `json:"granted_by"`
	CreatedAt              time.Time  `json:"created_at"`
	RevokedAt              *time.Time `json:"revoked_at"`
}

// SharedProject is everything a tenant sees of a project shared with it.
type SharedProject struct {
	GrantID                string    `json:"grant_id"`
	ProjectID              string    `json:"project_id"`
	Ref                    string    `json:"ref"`
	Title                  string    `json:"title"`
	Description            string    `json:"description"`
	Status                 string    `json:"status"`
	DevelopmentStatus      string    `json:"development_status"`
	DeploymentStatus       string    `json:"deployment_status"`
	Version                string    `json:"version"`
	ApplicationURL         string    `json:"application_url"`
	SourceOrganizationName string    `json:"source_organization_name"`
	GrantedAt              time.Time `json:"granted_at"`
}

type ProjectChoice struct {
	ID     string `json:"id"`
	Ref    string `json:"ref"`
	Title  string `json:"title"`
	Status string `json:"status"`
}

// rawTx runs fn in a transaction that is not bound to one organization. Only
// platform operations use it, and each one binds the organization it touches
// with bindTo before reading or writing tenant rows.
func (s *Store) rawTx(ctx context.Context, fn func(pgx.Tx) error) error {
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() {
		cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		_ = tx.Rollback(cleanup)
	}()
	if err = fn(tx); err != nil {
		return normalize(err)
	}
	return normalize(tx.Commit(ctx))
}

func bindTo(ctx context.Context, tx pgx.Tx, organizationID string) error {
	_, err := tx.Exec(ctx, "SELECT set_config('jarvis.organization_id',$1,true)", organizationID)
	return err
}

func (s *Store) IsPlatformAdmin(ctx context.Context, userID string) (bool, error) {
	var found bool
	err := s.Pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM platform_admins a JOIN users u ON u.id=a.user_id
	 WHERE a.user_id=$1 AND u.status='active')`, userID).Scan(&found)
	return found, err
}

func (s *Store) PlatformAdmins(ctx context.Context) ([]PlatformAdmin, error) {
	rows, err := s.Pool.Query(ctx, `SELECT a.user_id,u.name,u.email,a.granted_by,a.created_at
	 FROM platform_admins a JOIN users u ON u.id=a.user_id ORDER BY a.created_at,a.user_id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := []PlatformAdmin{}
	for rows.Next() {
		var a PlatformAdmin
		if err = rows.Scan(&a.UserID, &a.Name, &a.Email, &a.GrantedBy, &a.CreatedAt); err != nil {
			return nil, err
		}
		result = append(result, a)
	}
	return result, rows.Err()
}

// GrantPlatformAdmin promotes an existing active user. It never creates the
// user: identity comes first, authority second.
func (s *Store) GrantPlatformAdmin(ctx context.Context, email string) (PlatformAdmin, error) {
	var a PlatformAdmin
	email = strings.ToLower(strings.TrimSpace(email))
	if address, err := mail.ParseAddress(email); err != nil || address.Address != email {
		return a, fmt.Errorf("%w: a valid email address is required", ErrInvalid)
	}
	err := s.rawTx(ctx, func(tx pgx.Tx) error {
		var id, status string
		if err := tx.QueryRow(ctx, `SELECT id,status FROM users WHERE lower(email)=$1`, email).Scan(&id, &status); err != nil {
			return err
		}
		if status != "active" {
			return fmt.Errorf("%w: user is suspended", ErrConflict)
		}
		if _, err := tx.Exec(ctx, `INSERT INTO platform_admins(user_id,granted_by) VALUES($1,$2) ON CONFLICT DO NOTHING`, id, actorLabel(ctx)); err != nil {
			return err
		}
		return tx.QueryRow(ctx, `SELECT a.user_id,u.name,u.email,a.granted_by,a.created_at
		 FROM platform_admins a JOIN users u ON u.id=a.user_id WHERE a.user_id=$1`, id).
			Scan(&a.UserID, &a.Name, &a.Email, &a.GrantedBy, &a.CreatedAt)
	})
	return a, err
}

func (s *Store) RevokePlatformAdmin(ctx context.Context, userID string) error {
	return s.rawTx(ctx, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('platform-admins',0))`); err != nil {
			return err
		}
		var remaining int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM platform_admins a JOIN users u ON u.id=a.user_id
		 WHERE u.status='active' AND a.user_id<>$1`, userID).Scan(&remaining); err != nil {
			return err
		}
		if remaining == 0 {
			return fmt.Errorf("%w: at least one platform administrator must remain", ErrConflict)
		}
		tag, err := tx.Exec(ctx, `DELETE FROM platform_admins WHERE user_id=$1`, userID)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrNotFound
		}
		return nil
	})
}

// SeedPlatformAdmins promotes the listed users at startup and reports which
// addresses have no account yet. It is idempotent.
func (s *Store) SeedPlatformAdmins(ctx context.Context, emails []string) (granted int, missing []string, err error) {
	for _, email := range emails {
		email = strings.ToLower(strings.TrimSpace(email))
		if email == "" {
			continue
		}
		tag, execErr := s.Pool.Exec(ctx, `INSERT INTO platform_admins(user_id,granted_by)
		 SELECT id,'startup' FROM users WHERE lower(email)=$1 AND status='active' ON CONFLICT DO NOTHING`, email)
		if execErr != nil {
			return granted, missing, execErr
		}
		if tag.RowsAffected() > 0 {
			granted++
			continue
		}
		var exists bool
		if err = s.Pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM users WHERE lower(email)=$1 AND status='active')`, email).Scan(&exists); err != nil {
			return granted, missing, err
		}
		if !exists {
			missing = append(missing, email)
		}
	}
	return granted, missing, nil
}

func actorLabel(ctx context.Context) string {
	if value, ok := ctx.Value(actorKey{}).(string); ok && value != "" {
		return value
	}
	return "system"
}

const platformOrganizationColumns = `o.id,COALESCE(o.external_id,''),o.slug,o.name,o.status,o.status_reason,o.max_users,o.max_projects,
 o.created_by,o.created_at,COALESCE(c.users,0),COALESCE(c.projects,0)`

func scanPlatformOrganization(row pgx.Row) (PlatformOrganization, error) {
	var o PlatformOrganization
	err := row.Scan(&o.ID, &o.ExternalID, &o.Slug, &o.Name, &o.Status, &o.StatusReason, &o.MaxUsers, &o.MaxProjects,
		&o.CreatedBy, &o.CreatedAt, &o.Users, &o.Projects)
	return o, err
}

func (s *Store) PlatformOrganizations(ctx context.Context) ([]PlatformOrganization, error) {
	rows, err := s.Pool.Query(ctx, `SELECT `+platformOrganizationColumns+`
	 FROM organizations o LEFT JOIN jarvis_platform_counts() c ON c.organization_id=o.id ORDER BY o.created_at,o.id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := []PlatformOrganization{}
	for rows.Next() {
		o, err := scanPlatformOrganization(rows)
		if err != nil {
			return nil, err
		}
		result = append(result, o)
	}
	return result, rows.Err()
}

// PlatformOrganization returns one organization with its usage. An
// organization's own administrators use it to read their limits.
func (s *Store) PlatformOrganization(ctx context.Context, id string) (PlatformOrganization, error) {
	o, err := scanPlatformOrganization(s.Pool.QueryRow(ctx, `SELECT `+platformOrganizationColumns+`
	 FROM organizations o LEFT JOIN jarvis_platform_counts() c ON c.organization_id=o.id WHERE o.id=$1`, id))
	return o, normalize(err)
}

func (s *Store) CreateOrganization(ctx context.Context, in OrganizationInput) (CreatedOrganization, error) {
	var created CreatedOrganization
	in.Name, in.Slug = strings.TrimSpace(in.Name), strings.ToLower(strings.TrimSpace(in.Slug))
	in.AdminName, in.AdminEmail = strings.TrimSpace(in.AdminName), strings.ToLower(strings.TrimSpace(in.AdminEmail))
	address, mailErr := mail.ParseAddress(in.AdminEmail)
	switch {
	case in.Name == "" || len(in.Name) > 128:
		return created, fmt.Errorf("%w: organization name must be 1-128 characters", ErrInvalid)
	case !organizationSlug.MatchString(in.Slug):
		return created, fmt.Errorf("%w: slug must be 2-63 lowercase letters, digits or hyphens", ErrInvalid)
	case mailErr != nil || address.Address != in.AdminEmail || len(in.AdminEmail) > 320:
		return created, fmt.Errorf("%w: a valid first administrator email is required", ErrInvalid)
	case in.AdminName == "" || len(in.AdminName) > 128:
		return created, fmt.Errorf("%w: first administrator name must be 1-128 characters", ErrInvalid)
	case in.MaxUsers < 0 || in.MaxUsers > 100000 || in.MaxProjects < 0 || in.MaxProjects > 100000:
		return created, fmt.Errorf("%w: limits must be between 0 (unlimited) and 100000", ErrInvalid)
	}
	id := "org_" + ID()
	var userID string
	err := s.rawTx(ctx, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `INSERT INTO organizations(id,slug,name,max_users,max_projects,created_by) VALUES($1,$2,$3,$4,$5,$6)`,
			id, in.Slug, in.Name, in.MaxUsers, in.MaxProjects, actorLabel(ctx)); err != nil {
			return err
		}
		var status string
		err := tx.QueryRow(ctx, `SELECT id,status FROM users WHERE lower(email)=$1`, in.AdminEmail).Scan(&userID, &status)
		switch {
		case err == pgx.ErrNoRows:
			userID = ID()
			if _, err = tx.Exec(ctx, `INSERT INTO users(id,name,email,role) VALUES($1,$2,$3,'admin')`, userID, in.AdminName, in.AdminEmail); err != nil {
				return err
			}
		case err != nil:
			return err
		case status != "active":
			return fmt.Errorf("%w: that user is suspended", ErrConflict)
		}
		if _, err = tx.Exec(ctx, `INSERT INTO organization_memberships(organization_id,user_id,role) VALUES($1,$2,'admin')`, id, userID); err != nil {
			return err
		}
		if err = bindTo(ctx, tx, id); err != nil {
			return err
		}
		return event(ctx, tx, "", "user", "organization.created", id, map[string]any{"slug": in.Slug, "admin_email": in.AdminEmail})
	})
	if err != nil {
		return created, err
	}
	if created.Organization, err = s.PlatformOrganization(ctx, id); err != nil {
		return created, err
	}
	orgCtx := WithOrganization(ctx, id)
	if created.Admin, err = s.User(orgCtx, userID); err != nil {
		return created, err
	}
	expires := time.Now().UTC().Add(7 * 24 * time.Hour)
	token, tokenErr := s.IssueUserToken(orgCtx, userID, "Onboarding", &expires)
	if tokenErr != nil {
		created.TokenError = "the organization was created but its sign-in token could not be issued; issue one from the organization row"
		return created, nil
	}
	created.Token = &token
	return created, nil
}

// IssueOnboardingToken gives an active administrator of the organization a new
// sign-in token, for a lost first token or a re-invitation.
func (s *Store) IssueOnboardingToken(ctx context.Context, organizationID, email string) (IssuedToken, error) {
	var userID string
	email = strings.ToLower(strings.TrimSpace(email))
	err := s.Pool.QueryRow(ctx, `SELECT u.id FROM users u JOIN organization_memberships m ON m.user_id=u.id
	 JOIN organizations o ON o.id=m.organization_id
	 WHERE lower(u.email)=$1 AND m.organization_id=$2 AND m.role='admin' AND m.status='active' AND u.status='active' AND o.status='active'`,
		email, organizationID).Scan(&userID)
	if err != nil {
		return IssuedToken{}, normalize(err)
	}
	expires := time.Now().UTC().Add(7 * 24 * time.Hour)
	return s.IssueUserToken(WithOrganization(ctx, organizationID), userID, "Onboarding", &expires)
}

func (s *Store) UpdateOrganization(ctx context.Context, id string, in OrganizationUpdate) (PlatformOrganization, error) {
	if in.Name == nil && in.Status == nil && in.MaxUsers == nil && in.MaxProjects == nil && in.Reason == nil {
		return PlatformOrganization{}, ErrInvalid
	}
	if in.Name != nil {
		name := strings.TrimSpace(*in.Name)
		if name == "" || len(name) > 128 {
			return PlatformOrganization{}, fmt.Errorf("%w: organization name must be 1-128 characters", ErrInvalid)
		}
		in.Name = &name
	}
	if in.Status != nil && *in.Status != "active" && *in.Status != "suspended" {
		return PlatformOrganization{}, fmt.Errorf("%w: status must be active or suspended", ErrInvalid)
	}
	if in.Reason != nil {
		reason := strings.TrimSpace(*in.Reason)
		if len(reason) > 500 {
			return PlatformOrganization{}, fmt.Errorf("%w: reason is too long", ErrInvalid)
		}
		in.Reason = &reason
	}
	for _, limit := range []*int{in.MaxUsers, in.MaxProjects} {
		if limit != nil && (*limit < 0 || *limit > 100000) {
			return PlatformOrganization{}, fmt.Errorf("%w: limits must be between 0 (unlimited) and 100000", ErrInvalid)
		}
	}
	if in.Status != nil && *in.Status == "suspended" && (id == BootstrapOrganizationID || id == OrganizationID(ctx)) {
		return PlatformOrganization{}, fmt.Errorf("%w: you cannot suspend the organization you are signed in to", ErrConflict)
	}
	err := s.rawTx(ctx, func(tx pgx.Tx) error {
		var status string
		if err := tx.QueryRow(ctx, `SELECT status FROM organizations WHERE id=$1 FOR UPDATE`, id).Scan(&status); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE organizations SET name=COALESCE($2,name),status=COALESCE($3,status),
		 status_reason=CASE WHEN $3::text='active' THEN '' ELSE COALESCE($4,status_reason) END,
		 max_users=COALESCE($5,max_users),max_projects=COALESCE($6,max_projects),updated_at=now() WHERE id=$1`,
			id, in.Name, in.Status, in.Reason, in.MaxUsers, in.MaxProjects); err != nil {
			return err
		}
		if err := bindTo(ctx, tx, id); err != nil {
			return err
		}
		kind := "organization.updated"
		if in.Status != nil && *in.Status != status {
			kind = "organization." + map[string]string{"active": "reactivated", "suspended": "suspended"}[*in.Status]
		}
		return event(ctx, tx, "", "user", kind, id, map[string]any{"status": in.Status, "max_users": in.MaxUsers, "max_projects": in.MaxProjects})
	})
	if err != nil {
		return PlatformOrganization{}, err
	}
	return s.PlatformOrganization(ctx, id)
}

// enforceOrganizationLimit stops a tenant from growing past what the platform
// administrator allowed. The organization row is locked so that two concurrent
// creations cannot both pass the check.
func enforceOrganizationLimit(ctx context.Context, tx pgx.Tx, what string) error {
	org := OrganizationID(ctx)
	var maxUsers, maxProjects int
	if err := tx.QueryRow(ctx, `SELECT max_users,max_projects FROM organizations WHERE id=$1 FOR UPDATE`, org).Scan(&maxUsers, &maxProjects); err != nil {
		return err
	}
	var limit, used int
	switch what {
	case "users":
		limit = maxUsers
		if limit == 0 {
			return nil
		}
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM organization_memberships WHERE organization_id=$1 AND status<>'inactive'`, org).Scan(&used); err != nil {
			return err
		}
	case "projects":
		limit = maxProjects
		if limit == 0 {
			return nil
		}
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM projects WHERE status<>'archived'`).Scan(&used); err != nil {
			return err
		}
	default:
		return fmt.Errorf("unknown limit %q", what)
	}
	if used >= limit {
		return fmt.Errorf("%w: this organization has reached its limit of %d %s; ask the platform administrator to raise it", ErrConflict, limit, what)
	}
	return nil
}

// PlatformProjects lists the projects of one organization so a platform
// administrator can choose which to share.
func (s *Store) PlatformProjects(ctx context.Context, organizationID string) ([]ProjectChoice, error) {
	result := []ProjectChoice{}
	err := s.rawTx(ctx, func(tx pgx.Tx) error {
		var found bool
		if err := tx.QueryRow(ctx, `SELECT true FROM organizations WHERE id=$1`, organizationID).Scan(&found); err != nil {
			return err
		}
		if err := bindTo(ctx, tx, organizationID); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, `SELECT id,ref,title,status FROM projects WHERE status<>'archived' ORDER BY title,id`)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var p ProjectChoice
			if err = rows.Scan(&p.ID, &p.Ref, &p.Title, &p.Status); err != nil {
				return err
			}
			result = append(result, p)
		}
		return rows.Err()
	})
	return result, err
}

func (s *Store) PlatformGrants(ctx context.Context) ([]ProjectGrant, error) {
	rows, err := s.Pool.Query(ctx, `SELECT id,project_id,project_title,source_organization_id,source_organization_name,
	 target_organization_id,target_organization_name,note,granted_by,created_at,revoked_at FROM jarvis_platform_project_grants()`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := []ProjectGrant{}
	for rows.Next() {
		var g ProjectGrant
		if err = rows.Scan(&g.ID, &g.ProjectID, &g.ProjectTitle, &g.SourceOrganizationID, &g.SourceOrganizationName,
			&g.TargetOrganizationID, &g.TargetOrganizationName, &g.Note, &g.GrantedBy, &g.CreatedAt, &g.RevokedAt); err != nil {
			return nil, err
		}
		result = append(result, g)
	}
	return result, rows.Err()
}

// GrantProject shows one project of the source organization to the target
// organization, read-only. Both organizations record the change in their own
// audit history.
func (s *Store) GrantProject(ctx context.Context, sourceOrg, projectID, targetOrg, note string) (ProjectGrant, error) {
	var g ProjectGrant
	note = strings.TrimSpace(note)
	if sourceOrg == "" || projectID == "" || targetOrg == "" || len(note) > 500 {
		return g, ErrInvalid
	}
	if sourceOrg == targetOrg {
		return g, fmt.Errorf("%w: a project is already visible inside its own organization", ErrInvalid)
	}
	g.ID = ID()
	err := s.rawTx(ctx, func(tx pgx.Tx) error {
		for _, org := range []string{sourceOrg, targetOrg} {
			var status string
			if err := tx.QueryRow(ctx, `SELECT status FROM organizations WHERE id=$1`, org).Scan(&status); err != nil {
				return err
			}
			if status != "active" {
				return fmt.Errorf("%w: both organizations must be active", ErrConflict)
			}
		}
		if err := bindTo(ctx, tx, sourceOrg); err != nil {
			return err
		}
		var title string
		if err := tx.QueryRow(ctx, `SELECT title FROM projects WHERE id=$1 AND status<>'archived'`, projectID).Scan(&title); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO project_grants(id,project_id,source_organization_id,target_organization_id,note,granted_by)
		 VALUES($1,$2,$3,$4,$5,$6)`, g.ID, projectID, sourceOrg, targetOrg, note, actorLabel(ctx)); err != nil {
			return err
		}
		if err := event(ctx, tx, "", "user", "project.shared", projectID, map[string]any{"target_organization_id": targetOrg}); err != nil {
			return err
		}
		if err := bindTo(ctx, tx, targetOrg); err != nil {
			return err
		}
		return event(ctx, tx, "", "user", "project.shared_with_you", projectID, map[string]any{"source_organization_id": sourceOrg, "title": title})
	})
	if err != nil {
		return g, err
	}
	grants, err := s.PlatformGrants(ctx)
	if err != nil {
		return g, err
	}
	for _, candidate := range grants {
		if candidate.ID == g.ID {
			return candidate, nil
		}
	}
	return g, ErrNotFound
}

func (s *Store) RevokeProjectGrant(ctx context.Context, id string) error {
	return s.rawTx(ctx, func(tx pgx.Tx) error {
		var source, target, project string
		if err := tx.QueryRow(ctx, `UPDATE project_grants SET revoked_at=now(),revoked_by=$2
		 WHERE id=$1 AND revoked_at IS NULL RETURNING source_organization_id,target_organization_id,project_id`,
			id, actorLabel(ctx)).Scan(&source, &target, &project); err != nil {
			return err
		}
		if err := bindTo(ctx, tx, source); err != nil {
			return err
		}
		if err := event(ctx, tx, "", "user", "project.share_revoked", project, map[string]any{"target_organization_id": target}); err != nil {
			return err
		}
		if err := bindTo(ctx, tx, target); err != nil {
			return err
		}
		return event(ctx, tx, "", "user", "project.share_withdrawn", project, map[string]any{"source_organization_id": source})
	})
}

// SharedProjects returns the projects other organizations have shared with
// the caller's organization, as the narrow projection only.
func (s *Store) SharedProjects(ctx context.Context) ([]SharedProject, error) {
	rows, err := s.Pool.Query(ctx, `SELECT grant_id,project_id,ref,title,description,status,development_status,deployment_status,
	 version,application_url,source_organization_name,granted_at FROM jarvis_shared_projects($1)`, OrganizationID(ctx))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := []SharedProject{}
	for rows.Next() {
		var p SharedProject
		if err = rows.Scan(&p.GrantID, &p.ProjectID, &p.Ref, &p.Title, &p.Description, &p.Status, &p.DevelopmentStatus,
			&p.DeploymentStatus, &p.Version, &p.ApplicationURL, &p.SourceOrganizationName, &p.GrantedAt); err != nil {
			return nil, err
		}
		result = append(result, p)
	}
	return result, rows.Err()
}
