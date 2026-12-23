package api

import (
	"net/http"
	"net/url"

	"github.com/OlegGitH/Rori/internal/state"
)

// platformRoutes registers tenant management. Everything under /v1/platform/
// is reachable only by a platform administrator (see authorized); the other
// routes are read-only views for any signed-in member of a tenant.
func (s *Server) platformRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /v1/platform/organizations", s.platformOrganizations)
	mux.HandleFunc("POST /v1/platform/organizations", s.platformCreateOrganization)
	mux.HandleFunc("PATCH /v1/platform/organizations/{id}", s.platformUpdateOrganization)
	mux.HandleFunc("POST /v1/platform/organizations/{id}/onboarding-token", s.platformOnboardingToken)
	mux.HandleFunc("GET /v1/platform/organizations/{id}/projects", s.platformProjects)
	mux.HandleFunc("GET /v1/platform/grants", s.platformGrants)
	mux.HandleFunc("POST /v1/platform/grants", s.platformGrantProject)
	mux.HandleFunc("DELETE /v1/platform/grants/{id}", s.platformRevokeGrant)
	mux.HandleFunc("GET /v1/platform/admins", s.platformAdmins)
	mux.HandleFunc("POST /v1/platform/admins", s.platformGrantAdmin)
	mux.HandleFunc("DELETE /v1/platform/admins/{id}", s.platformRevokeAdmin)
	mux.HandleFunc("GET /v1/organization", s.currentOrganization)
	mux.HandleFunc("GET /v1/shared-projects", s.sharedProjects)
	mux.HandleFunc("GET /v1/roles", s.roles)
}

func (s *Server) platformOrganizations(w http.ResponseWriter, r *http.Request) {
	items, err := s.Store.PlatformOrganizations(r.Context())
	s.respond(w, r, items, err, http.StatusOK)
}

func (s *Server) platformCreateOrganization(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Name        string `json:"name"`
		Slug        string `json:"slug"`
		AdminName   string `json:"admin_name"`
		AdminEmail  string `json:"admin_email"`
		MaxUsers    int    `json:"max_users"`
		MaxProjects int    `json:"max_projects"`
	}
	if err := decode(w, r, &in); err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	created, err := s.Store.CreateOrganization(r.Context(), state.OrganizationInput{Name: in.Name, Slug: in.Slug,
		AdminName: in.AdminName, AdminEmail: in.AdminEmail, MaxUsers: in.MaxUsers, MaxProjects: in.MaxProjects})
	// A token is a secret: never let a proxy or browser cache the response.
	w.Header().Set("Cache-Control", "no-store")
	s.respond(w, r, created, err, http.StatusCreated)
}

func (s *Server) platformUpdateOrganization(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Name        *string `json:"name"`
		Status      *string `json:"status"`
		Reason      *string `json:"reason"`
		MaxUsers    *int    `json:"max_users"`
		MaxProjects *int    `json:"max_projects"`
	}
	if err := decode(w, r, &in); err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	updated, err := s.Store.UpdateOrganization(r.Context(), r.PathValue("id"), state.OrganizationUpdate{
		Name: in.Name, Status: in.Status, Reason: in.Reason, MaxUsers: in.MaxUsers, MaxProjects: in.MaxProjects})
	s.respond(w, r, updated, err, http.StatusOK)
}

func (s *Server) platformOnboardingToken(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Email string `json:"email"`
	}
	if err := decode(w, r, &in); err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	token, err := s.Store.IssueOnboardingToken(r.Context(), r.PathValue("id"), in.Email)
	w.Header().Set("Cache-Control", "no-store")
	s.respond(w, r, token, err, http.StatusCreated)
}

func (s *Server) platformProjects(w http.ResponseWriter, r *http.Request) {
	items, err := s.Store.PlatformProjects(r.Context(), r.PathValue("id"))
	s.respond(w, r, items, err, http.StatusOK)
}

func (s *Server) platformGrants(w http.ResponseWriter, r *http.Request) {
	items, err := s.Store.PlatformGrants(r.Context())
	s.respond(w, r, items, err, http.StatusOK)
}

func (s *Server) platformGrantProject(w http.ResponseWriter, r *http.Request) {
	var in struct {
		ProjectID            string `json:"project_id"`
		SourceOrganizationID string `json:"source_organization_id"`
		TargetOrganizationID string `json:"target_organization_id"`
		Note                 string `json:"note"`
	}
	if err := decode(w, r, &in); err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	grant, err := s.Store.GrantProject(r.Context(), in.SourceOrganizationID, in.ProjectID, in.TargetOrganizationID, in.Note)
	s.respond(w, r, grant, err, http.StatusCreated)
}

func (s *Server) platformRevokeGrant(w http.ResponseWriter, r *http.Request) {
	err := s.Store.RevokeProjectGrant(r.Context(), r.PathValue("id"))
	s.respond(w, r, map[string]bool{"revoked": true}, err, http.StatusOK)
}

func (s *Server) platformAdmins(w http.ResponseWriter, r *http.Request) {
	items, err := s.Store.PlatformAdmins(r.Context())
	s.respond(w, r, items, err, http.StatusOK)
}

func (s *Server) platformGrantAdmin(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Email string `json:"email"`
	}
	if err := decode(w, r, &in); err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	admin, err := s.Store.GrantPlatformAdmin(r.Context(), in.Email)
	s.respond(w, r, admin, err, http.StatusCreated)
}

func (s *Server) platformRevokeAdmin(w http.ResponseWriter, r *http.Request) {
	err := s.Store.RevokePlatformAdmin(r.Context(), r.PathValue("id"))
	s.respond(w, r, map[string]bool{"revoked": true}, err, http.StatusOK)
}

// currentOrganization lets a member see their own tenant's limits and usage.
func (s *Server) currentOrganization(w http.ResponseWriter, r *http.Request) {
	p, ok := principalFrom(r.Context())
	if !ok {
		write(w, http.StatusUnauthorized, map[string]string{"error": "unauthorized"})
		return
	}
	item, err := s.Store.PlatformOrganization(r.Context(), p.OrganizationID)
	s.respond(w, r, item, err, http.StatusOK)
}

func (s *Server) sharedProjects(w http.ResponseWriter, r *http.Request) {
	items, err := s.Store.SharedProjects(r.Context())
	s.respond(w, r, items, err, http.StatusOK)
}

// roleCapabilities are the actions the role table describes. Each row asks
// the real authorizer, so the table cannot drift from what is enforced.
var roleCapabilities = []struct{ ID, Label, Group, Method, Path string }{
	{"read", "View projects, tasks, runs, approvals and records", "Work", "GET", "/v1/projects"},
	{"run", "Start runs and create tasks", "Work", "POST", "/v1/runs"},
	{"project", "Create and edit projects", "Work", "POST", "/v1/projects"},
	{"approve", "Approve or reject agent actions", "Work", "POST", "/v1/approvals/x/approve"},
	{"devices", "Register and manage computers", "Work", "POST", "/v1/devices"},
	{"notify_read", "Mark notifications read", "Work", "POST", "/v1/notifications/read"},
	{"channels", "Add or change project notification channels", "Organization", "POST", "/v1/projects/x/notification-channels"},
	{"settings", "Change organization settings and policies", "Organization", "PUT", "/v1/settings"},
	{"network", "Change the egress allowlist", "Organization", "POST", "/v1/network/rules"},
	{"users", "Create users and change their roles", "Organization", "POST", "/v1/users"},
	{"vault", "Store and rotate provider credentials", "Organization", "POST", "/v1/vault/credentials"},
	{"export", "Export all organization data", "Organization", "GET", "/v1/data/export"},
}

type roleRow struct {
	ID     string `json:"id"`
	Label  string `json:"label"`
	Group  string `json:"group"`
	Admin  bool   `json:"admin"`
	Oper   bool   `json:"operator"`
	Viewer bool   `json:"viewer"`
}

func roleMatrix() []roleRow {
	rows := make([]roleRow, 0, len(roleCapabilities))
	for _, c := range roleCapabilities {
		row := roleRow{ID: c.ID, Label: c.Label, Group: c.Group}
		for _, role := range []string{"admin", "operator", "viewer"} {
			p := principalFor(state.User{Role: role}, "personal_token", "matrix")
			request := &http.Request{Method: c.Method, URL: &url.URL{Path: c.Path}}
			allowed := authorized(p, request)
			switch role {
			case "admin":
				row.Admin = allowed
			case "operator":
				row.Oper = allowed
			default:
				row.Viewer = allowed
			}
		}
		rows = append(rows, row)
	}
	return rows
}

// roles explains the three organization roles. They are fixed on purpose: a
// custom permission editor would be a second authorization model to keep
// consistent with the first.
func (s *Server) roles(w http.ResponseWriter, r *http.Request) {
	write(w, http.StatusOK, map[string]any{
		"roles": []map[string]string{
			{"id": "admin", "label": "Administrator", "description": "Runs the organization: users, settings, credentials, egress and notification channels."},
			{"id": "operator", "label": "Operator", "description": "Does the work: runs, tasks, approvals, projects and computers. Cannot change organization-wide controls."},
			{"id": "viewer", "label": "Viewer", "description": "Read-only. Can mark their own notifications read."},
		},
		"capabilities": roleMatrix(),
	})
}
