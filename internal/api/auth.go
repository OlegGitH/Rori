package api

import (
	"context"
	"crypto/subtle"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"paro/internal/state"
)

type principalKey struct{}

type principal struct {
	User           state.User
	OrganizationID string
	Role           string
	Permissions    []string
	AuthMethod     string
	AlienAgentID   string
	CredentialID   string
	// Platform marks a person who runs the whole installation. It is looked up
	// only for platform routes and never follows from an organization role.
	Platform bool
}

func principalFrom(ctx context.Context) (principal, bool) {
	value, ok := ctx.Value(principalKey{}).(principal)
	return value, ok
}

func (s *Server) authenticate(r *http.Request) (principal, error) {
	header := r.Header.Get("Authorization")
	scheme, token, ok := strings.Cut(header, " ")
	if !ok || !strings.EqualFold(scheme, "Bearer") || token == "" || strings.Contains(token, " ") {
		return principal{}, state.ErrNotFound
	}
	if s.Token != "" && subtle.ConstantTimeCompare([]byte(token), []byte(s.Token)) == 1 {
		ctx := state.WithOrganization(r.Context(), state.BootstrapOrganizationID)
		user, err := s.Store.User(ctx, "owner")
		return principalFor(user, "bootstrap_token", "bootstrap"), err
	}
	if strings.HasPrefix(token, "jv_col_") {
		org, id, err := s.Store.AuthenticateCyberCollector(r.Context(), token)
		return principal{User: state.User{ID: "collector:" + id}, OrganizationID: org, Role: "collector", AuthMethod: "collector_token", CredentialID: id}, err
	}
	if strings.HasPrefix(token, "jv_alien_") {
		guest, err := s.Store.AuthenticateAlien(r.Context(), token)
		return principal{User: state.User{ID: "alien:" + guest.AgentID}, OrganizationID: guest.OrganizationID, Role: "alien", Permissions: []string{"alien:tasks"}, AuthMethod: "alien_token", CredentialID: guest.CredentialID, AlienAgentID: guest.AgentID}, err
	}
	if s.Identity != nil && !strings.HasPrefix(token, "jv_pat_") && !strings.HasPrefix(token, "jv_svc_") {
		claims, err := s.Identity.Verify(r.Context(), token)
		if err != nil {
			return principal{}, state.ErrNotFound
		}
		resolved, err := s.Store.ExternalPrincipal(r.Context(), claims.UserID, claims.OrganizationID)
		if err != nil {
			return principal{}, err
		}
		user := resolved.User
		user.AuthMethod = "workos_session"
		p := principalFor(user, user.AuthMethod, claims.SessionID)
		// The local membership is authoritative for role. When WorkOS publishes
		// permissions, the request receives only the intersection with that local
		// role so a session claim can never expand authority.
		if len(claims.Permissions) > 0 {
			p.Permissions = permissionIntersection(p.Permissions, claims.Permissions)
		}
		return p, nil
	}
	user, err := s.Store.AuthenticateUserToken(r.Context(), token)
	if errors.Is(err, state.ErrNotFound) {
		// A decoy credential is refused like any other, but its use is the
		// strongest signal the system has that something was copied.
		if trip, tripped, checkErr := s.Store.CheckHoneytoken(r.Context(), token); checkErr == nil && tripped {
			if tripErr := s.Store.TripHoneytoken(r.Context(), trip, s.clientAddress(r), r.UserAgent(), r.URL.Path); tripErr != nil && s.Log != nil {
				s.Log.Error("honeytoken.trip_not_recorded", "error", tripErr)
			}
			s.noteAuthFailure(r, token, "honeytoken", "honeytoken")
			return principal{}, errHoneytoken
		}
	}
	return principalFor(user, user.AuthMethod, user.CredentialID), err
}

// errHoneytoken is a refusal the middleware must not record a second time:
// the honeytoken path already recorded it with its real method.
var errHoneytoken = fmt.Errorf("%w: honeytoken", state.ErrNotFound)

func principalFor(user state.User, method, credentialID string) principal {
	permissions := []string{"read"}
	if user.Role == "operator" || user.Role == "admin" {
		permissions = append(permissions, "execute", "write")
	}
	if user.Role == "admin" {
		permissions = append(permissions, "admin", "tokens:manage", "credentials:manage")
	}
	if len(user.Scopes) > 0 {
		permissions = permissionIntersection(permissions, user.Scopes)
	}
	return principal{User: user, OrganizationID: user.OrganizationID, Role: user.Role,
		Permissions: permissions, AuthMethod: method, CredentialID: credentialID}
}

func permissionIntersection(allowed, granted []string) []string {
	set := make(map[string]bool, len(granted))
	for _, permission := range granted {
		set[permission] = true
	}
	result := make([]string, 0, len(allowed))
	for _, permission := range allowed {
		if set[permission] {
			result = append(result, permission)
		}
	}
	return result
}

func hasPermission(p principal, permission string) bool {
	permissions := p.Permissions
	if permissions == nil {
		permissions = principalFor(p.User, "", "").Permissions
	}
	for _, value := range permissions {
		if value == permission {
			return true
		}
	}
	return false
}

func authorized(p principal, r *http.Request) bool {
	role := p.Role
	if role == "" {
		role = p.User.Role
	}
	path := r.URL.Path
	if p.AuthMethod == "collector_token" {
		return (r.Method == "GET" && (path == "/v1/cyberguard/collector/identity" || path == "/v1/cyberguard/collector/enforcement")) || (r.Method == "POST" && (path == "/v1/cyberguard/collector/batches" || path == "/v1/cyberguard/collector/receipts"))
	}
	if strings.HasPrefix(path, "/v1/cyberguard/collector/") {
		return false
	}
	if p.AuthMethod == "alien_token" {
		return strings.HasPrefix(path, "/v1/alien/") && (r.Method == http.MethodGet || r.Method == http.MethodPost) && hasPermission(p, "alien:tasks")
	}
	// Guest protocol is not accessible through administrator/user credentials.
	if strings.HasPrefix(path, "/v1/alien/") {
		return false
	}
	// Tenant management belongs to platform administrators alone. This check
	// comes before the organization-admin shortcut below, which must not open it.
	if strings.HasPrefix(path, "/v1/platform/") {
		return p.Platform && hasPermission(p, "admin")
	}
	if !hasPermission(p, "read") {
		return false
	}
	if role == "admin" && hasPermission(p, "admin") {
		return true
	}
	if strings.HasPrefix(path, "/v1/alien-agents/") && strings.Contains(path, "/tokens") {
		return false
	}
	if strings.HasPrefix(path, "/v1/alien-runtime-workers/") && strings.HasSuffix(path, "/fallback") && r.Method != http.MethodGet {
		return false
	}
	// A full data export leaves the system; it is an administrator action.
	if path == "/v1/data/export" {
		return false
	}
	if strings.HasPrefix(path, "/v1/users") || strings.HasPrefix(path, "/v1/user-tokens") || strings.HasPrefix(path, "/v1/vault/") || strings.HasPrefix(path, "/v1/device-enrollments") {
		return false
	}
	if strings.HasPrefix(path, "/v1/organizations/") && strings.Contains(path, "/tokens") {
		return false
	}
	if strings.HasPrefix(path, "/v1/organizations/") && r.Method != http.MethodGet && role != "admin" {
		return false
	}
	if strings.HasPrefix(path, "/v1/projects/") && strings.HasSuffix(path, "/site-access") && r.Method != http.MethodGet && r.Method != http.MethodHead {
		return false
	}
	if (strings.HasPrefix(path, "/v1/cyberguard/collectors") || strings.HasPrefix(path, "/v1/cyberguard/integrations") || strings.HasPrefix(path, "/v1/cyberguard/peers") || strings.HasPrefix(path, "/v1/cyberguard/packages")) && r.Method != "GET" && r.Method != "HEAD" {
		return false
	}
	// Planting or revoking a decoy credential is an administrator action.
	if strings.HasPrefix(path, "/v1/cyberguard/honeytokens") && r.Method != http.MethodGet && r.Method != http.MethodHead {
		return false
	}
	// A notification channel sends project events out of the organization, so
	// only an administrator may add, change, test or remove one.
	if strings.HasPrefix(path, "/v1/projects/") && strings.Contains(path, "/notification-channels") && r.Method != http.MethodGet && r.Method != http.MethodHead {
		return false
	}
	if r.Method == http.MethodGet || r.Method == http.MethodHead {
		return role == "admin" || role == "operator" || role == "viewer"
	}
	// Personal attention state does not change agent or organization authority.
	if path == "/v1/notifications/read" && r.Method == http.MethodPost || path == "/v1/notifications/preferences" && r.Method == http.MethodPut {
		return role == "viewer" || role == "operator"
	}
	if role == "viewer" {
		return false
	}
	if role != "operator" || !hasPermission(p, "write") {
		return false
	}
	if strings.HasPrefix(path, "/v1/alien-agents") {
		return false
	}
	if strings.HasPrefix(path, "/v1/project-scans") {
		return r.Method == http.MethodPost && strings.HasSuffix(path, "/scan")
	}
	// Organization-wide controls change what every run may do; only an
	// administrator may change them.
	for _, prefix := range []string{"/v1/settings", "/v1/network", "/v1/integrations", "/v1/mcp"} {
		if strings.HasPrefix(path, prefix) {
			return false
		}
	}
	if path == "/v1/devices" && r.Method == http.MethodPost {
		return false
	}
	if strings.HasPrefix(path, "/v1/devices/") && r.Method == http.MethodPatch {
		return false
	}
	return true
}

func (s *Server) organizations(w http.ResponseWriter, r *http.Request) {
	p, ok := principalFrom(r.Context())
	if !ok {
		write(w, http.StatusUnauthorized, map[string]string{"error": "unauthorized"})
		return
	}
	organizations, err := s.Store.Memberships(r.Context(), p.User.ID)
	s.respond(w, r, organizations, err, http.StatusOK)
}

func activeOrganization(r *http.Request) (principal, bool) {
	p, ok := principalFrom(r.Context())
	return p, ok && r.PathValue("id") == p.OrganizationID
}

func (s *Server) organizationTokens(w http.ResponseWriter, r *http.Request) {
	p, ok := activeOrganization(r)
	if !ok {
		write(w, http.StatusNotFound, map[string]string{"error": "record not found"})
		return
	}
	tokens, err := s.Store.UserTokens(r.Context(), p.User.ID)
	s.respond(w, r, tokens, err, http.StatusOK)
}

func (s *Server) issueOrganizationToken(w http.ResponseWriter, r *http.Request) {
	p, ok := activeOrganization(r)
	if !ok {
		write(w, http.StatusNotFound, map[string]string{"error": "record not found"})
		return
	}
	var in struct {
		Name      string   `json:"name"`
		Type      string   `json:"type"`
		Scopes    []string `json:"scopes"`
		ExpiresAt string   `json:"expires_at"`
	}
	if err := decode(w, r, &in); err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	if in.Type == "" {
		in.Type = "personal"
	}
	expiresAt, err := time.Parse(time.RFC3339, in.ExpiresAt)
	if err != nil {
		s.respond(w, r, nil, state.ErrInvalid, 0)
		return
	}
	issued, err := s.Store.IssueToken(r.Context(), p.User.ID, in.Name, in.Type, in.Scopes, &expiresAt)
	s.respond(w, r, issued, err, http.StatusCreated)
}

func (s *Server) revokeOrganizationToken(w http.ResponseWriter, r *http.Request) {
	if _, ok := activeOrganization(r); !ok {
		write(w, http.StatusNotFound, map[string]string{"error": "record not found"})
		return
	}
	err := s.Store.RevokeUserToken(r.Context(), r.PathValue("token_id"))
	s.respond(w, r, nil, err, http.StatusNoContent)
}

func (s *Server) organizationAdminPortalLink(w http.ResponseWriter, r *http.Request) {
	p, ok := activeOrganization(r)
	if !ok {
		write(w, http.StatusNotFound, map[string]string{"error": "record not found"})
		return
	}
	if s.WorkOSPortal == nil {
		write(w, http.StatusServiceUnavailable, map[string]string{"error": "WorkOS Admin Portal is unavailable"})
		return
	}
	var in struct {
		Intent string `json:"intent"`
	}
	if err := decode(w, r, &in); err != nil || (in.Intent != "sso" && in.Intent != "dsync") {
		s.respond(w, r, nil, state.ErrInvalid, 0)
		return
	}
	memberships, err := s.Store.Memberships(r.Context(), p.User.ID)
	if err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	externalID := ""
	for _, membership := range memberships {
		if membership.OrganizationID == p.OrganizationID {
			externalID = membership.Organization.ExternalID
			break
		}
	}
	if externalID == "" {
		write(w, http.StatusConflict, map[string]string{"error": "organization is not linked to WorkOS"})
		return
	}
	link, err := s.WorkOSPortal(r.Context(), externalID, in.Intent, s.PublicURL+"/settings")
	s.respond(w, r, map[string]string{"link": link}, err, http.StatusCreated)
}

func (s *Server) me(w http.ResponseWriter, r *http.Request) {
	p, ok := principalFrom(r.Context())
	if !ok {
		write(w, http.StatusUnauthorized, map[string]string{"error": "unauthorized"})
		return
	}
	memberships, err := s.Store.Memberships(r.Context(), p.User.ID)
	if err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	write(w, http.StatusOK, map[string]any{
		"id": p.User.ID, "name": p.User.Name, "email": p.User.Email,
		"status": p.User.Status, "created_at": p.User.CreatedAt,
		"active_organization_id": p.OrganizationID, "organization_id": p.OrganizationID,
		"role": p.Role, "permissions": p.Permissions, "auth_method": p.AuthMethod,
		"platform":    p.Platform,
		"memberships": memberships,
	})
}

func (s *Server) users(w http.ResponseWriter, r *http.Request) {
	users, err := s.Store.Users(r.Context())
	s.respond(w, r, users, err, http.StatusOK)
}

func (s *Server) createUser(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Name  string `json:"name"`
		Email string `json:"email"`
		Role  string `json:"role"`
	}
	if err := decode(w, r, &in); err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	user, err := s.Store.CreateUser(r.Context(), in.Name, in.Email, in.Role)
	s.respond(w, r, user, err, http.StatusCreated)
}

func (s *Server) updateUser(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Role   string `json:"role"`
		Status string `json:"status"`
	}
	if err := decode(w, r, &in); err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	user, err := s.Store.UpdateUser(r.Context(), r.PathValue("id"), in.Role, in.Status)
	s.respond(w, r, user, err, http.StatusOK)
}

func (s *Server) userTokens(w http.ResponseWriter, r *http.Request) {
	tokens, err := s.Store.UserTokens(r.Context(), r.PathValue("id"))
	s.respond(w, r, tokens, err, http.StatusOK)
}

func (s *Server) issueUserToken(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Name      string `json:"name"`
		ExpiresAt string `json:"expires_at,omitempty"`
	}
	if err := decode(w, r, &in); err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	var expiry *time.Time
	if in.ExpiresAt != "" {
		parsed, err := time.Parse(time.RFC3339, in.ExpiresAt)
		if err != nil {
			s.respond(w, r, nil, state.ErrInvalid, 0)
			return
		}
		expiry = &parsed
	}
	token, err := s.Store.IssueUserToken(r.Context(), r.PathValue("id"), in.Name, expiry)
	s.respond(w, r, token, err, http.StatusCreated)
}

func (s *Server) revokeUserToken(w http.ResponseWriter, r *http.Request) {
	err := s.Store.RevokeUserToken(r.Context(), r.PathValue("id"))
	s.respond(w, r, nil, err, http.StatusNoContent)
}

// platformAccess reports whether the authenticated person is a platform
// administrator. The lookup runs only for the platform routes and /v1/auth/me, so
// ordinary requests pay nothing. Service tokens, guest agents and non-admin
// roles never qualify.
func (s *Server) platformAccess(r *http.Request, p principal) bool {
	if r.URL.Path != "/v1/auth/me" && !strings.HasPrefix(r.URL.Path, "/v1/platform/") {
		return false
	}
	switch p.AuthMethod {
	case "bootstrap_token":
		return true
	case "personal_token", "workos_session":
	default:
		return false
	}
	if p.Role != "admin" || !hasPermission(p, "admin") {
		return false
	}
	found, err := s.Store.IsPlatformAdmin(r.Context(), p.User.ID)
	if err != nil && s.Log != nil {
		s.Log.Error("platform administrator lookup failed", "error", err)
	}
	return err == nil && found
}
