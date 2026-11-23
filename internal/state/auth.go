package state

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/mail"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

type actorKey struct{}

// WithActor binds an authenticated identity to all audit events written in ctx.
func WithActor(ctx context.Context, actor string) context.Context {
	return context.WithValue(ctx, actorKey{}, actor)
}

func auditActor(ctx context.Context, fallback string) string {
	if fallback == "user" {
		if value, ok := ctx.Value(actorKey{}).(string); ok && value != "" {
			return value
		}
	}
	return fallback
}

func actorUserID(ctx context.Context) string {
	value, _ := ctx.Value(actorKey{}).(string)
	if strings.HasPrefix(value, "user:") && len(value) > len("user:") {
		return strings.TrimPrefix(value, "user:")
	}
	return "owner"
}

type User struct {
	ID             string    `json:"id"`
	Name           string    `json:"name"`
	Email          string    `json:"email"`
	Role           string    `json:"role"`
	Status         string    `json:"status"`
	OrganizationID string    `json:"organization_id"`
	CredentialID   string    `json:"-"`
	AuthMethod     string    `json:"-"`
	TokenType      string    `json:"-"`
	Scopes         []string  `json:"-"`
	CreatedAt      time.Time `json:"created_at"`
}

type UserToken struct {
	ID         string     `json:"id"`
	UserID     string     `json:"user_id"`
	Name       string     `json:"name"`
	ExpiresAt  *time.Time `json:"expires_at"`
	LastUsedAt *time.Time `json:"last_used_at"`
	RevokedAt  *time.Time `json:"revoked_at"`
	CreatedAt  time.Time  `json:"created_at"`
	TokenType  string     `json:"token_type"`
	Scopes     []string   `json:"scopes"`
}

type IssuedToken struct {
	UserToken
	Token string `json:"token"`
}

func (s *Store) AuthenticateUserToken(ctx context.Context, token string) (User, error) {
	var user User
	if len(token) < 32 || len(token) > 256 {
		return user, ErrNotFound
	}
	digest := sha256.Sum256([]byte(token))
	var scopes []byte
	var membershipStatus string
	err := s.Pool.QueryRow(ctx, `SELECT credential_id,organization_id,user_id,user_name,user_email,membership_role,
	 membership_status,user_status,token_type,scopes,user_created_at FROM jarvis_authenticate_token($1)`, digest[:]).
		Scan(&user.CredentialID, &user.OrganizationID, &user.ID, &user.Name, &user.Email, &user.Role,
			&membershipStatus, &user.Status, &user.TokenType, &scopes, &user.CreatedAt)
	if err == nil {
		user.AuthMethod = user.TokenType + "_token"
		err = json.Unmarshal(scopes, &user.Scopes)
	}
	return user, normalize(err)
}

func (s *Store) User(ctx context.Context, id string) (User, error) {
	var user User
	organizationID := OrganizationID(ctx)
	err := s.tx(ctx, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT u.id,u.name,u.email,m.role,u.status,u.created_at
		 FROM users u JOIN organization_memberships m ON m.user_id=u.id
		 WHERE u.id=$1 AND m.organization_id=$2 AND m.status='active'`, id, organizationID).
			Scan(&user.ID, &user.Name, &user.Email, &user.Role, &user.Status, &user.CreatedAt)
	})
	user.OrganizationID = organizationID
	return user, normalize(err)
}

func (s *Store) Users(ctx context.Context) ([]User, error) {
	users := []User{}
	organizationID := OrganizationID(ctx)
	err := s.tx(ctx, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT u.id,u.name,u.email,m.role,
		 CASE WHEN u.status='active' AND m.status='active' THEN 'active' ELSE 'suspended' END,u.created_at
		 FROM users u JOIN organization_memberships m ON m.user_id=u.id
		 WHERE m.organization_id=$1 ORDER BY u.created_at,u.id`, organizationID)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var user User
			if err = rows.Scan(&user.ID, &user.Name, &user.Email, &user.Role, &user.Status, &user.CreatedAt); err != nil {
				return err
			}
			user.OrganizationID = organizationID
			users = append(users, user)
		}
		return rows.Err()
	})
	return users, err
}

func (s *Store) CreateUser(ctx context.Context, name, email, role string) (User, error) {
	var user User
	name, email = strings.TrimSpace(name), strings.ToLower(strings.TrimSpace(email))
	address, err := mail.ParseAddress(email)
	if err != nil || address.Address != email || len(name) == 0 || len(name) > 128 || len(email) > 320 || !validRole(role) {
		return user, ErrInvalid
	}
	user.ID = ID()
	err = s.tx(ctx, func(tx pgx.Tx) error {
		if err := enforceOrganizationLimit(ctx, tx, "users"); err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, `INSERT INTO users(id,name,email,role) VALUES($1,$2,$3,$4)
		 RETURNING id,name,email,role,status,created_at`, user.ID, name, email, role).
			Scan(&user.ID, &user.Name, &user.Email, &user.Role, &user.Status, &user.CreatedAt); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO organization_memberships(organization_id,user_id,role)
		 VALUES($1,$2,$3)`, OrganizationID(ctx), user.ID, role); err != nil {
			return err
		}
		user.OrganizationID = OrganizationID(ctx)
		return event(ctx, tx, "", "user", "user.created", user.ID, map[string]any{"email": email, "role": role})
	})
	return user, err
}

func (s *Store) UpdateUser(ctx context.Context, id, role, status string) (User, error) {
	var user User
	if (role != "" && !validRole(role)) || (status != "" && status != "active" && status != "suspended") {
		return user, ErrInvalid
	}
	if role == "" && status == "" {
		return user, ErrInvalid
	}
	err := s.tx(ctx, func(tx pgx.Tx) error {
		if err := protectLastLocalAdmin(ctx, tx, id, role, status); err != nil {
			return err
		}
		// An organization administrator controls the local membership, never
		// another organization's membership or the platform-global identity.
		if err := tx.QueryRow(ctx, `UPDATE organization_memberships m SET
		 role=COALESCE(NULLIF($3,''),m.role),
		 status=CASE $4 WHEN 'active' THEN 'active' WHEN 'suspended' THEN 'inactive' ELSE m.status END,
		 updated_at=now() FROM users u WHERE m.organization_id=$1 AND m.user_id=$2 AND u.id=m.user_id
		 RETURNING u.id,u.name,u.email,m.role,
		 CASE WHEN u.status='active' AND m.status='active' THEN 'active' ELSE 'suspended' END,u.created_at`, OrganizationID(ctx), id, role, status).
			Scan(&user.ID, &user.Name, &user.Email, &user.Role, &user.Status, &user.CreatedAt); err != nil {
			return err
		}
		user.OrganizationID = OrganizationID(ctx)
		if user.OrganizationID == BootstrapOrganizationID && user.statusInvalidOwner() {
			return fmt.Errorf("%w: bootstrap owner must remain an active admin", ErrConflict)
		}
		return event(ctx, tx, "", "user", "user.updated", id, map[string]any{"role": user.Role, "status": user.Status})
	})
	return user, err
}

// Serialize local membership changes within an organization. A UI/API change
// must not leave an organization without an active administrator. Signed IdP
// revocations intentionally remain authoritative through the separate WorkOS
// path: keeping a deprovisioned identity active would grant forbidden access.
func protectLastLocalAdmin(ctx context.Context, tx pgx.Tx, id, role, status string) error {
	org := OrganizationID(ctx)
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, "membership-admin/"+org); err != nil {
		return err
	}
	var currentRole, membershipStatus, userStatus string
	if err := tx.QueryRow(ctx, `SELECT m.role,m.status,u.status FROM organization_memberships m
        JOIN users u ON u.id=m.user_id WHERE m.organization_id=$1 AND m.user_id=$2 FOR UPDATE OF m`, org, id).
		Scan(&currentRole, &membershipStatus, &userStatus); err != nil {
		return err
	}
	removesAdmin := (role != "" && role != "admin") || status == "suspended"
	if currentRole != "admin" || membershipStatus != "active" || userStatus != "active" || !removesAdmin {
		return nil
	}
	var other bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM organization_memberships m JOIN users u ON u.id=m.user_id
        WHERE m.organization_id=$1 AND m.user_id<>$2 AND m.role='admin' AND m.status='active' AND u.status='active')`, org, id).Scan(&other); err != nil {
		return err
	}
	if !other {
		return fmt.Errorf("%w: an active organization administrator must remain", ErrConflict)
	}
	return nil
}

func (u User) statusInvalidOwner() bool {
	return u.ID == "owner" && (u.Role != "admin" || u.Status != "active")
}

func validRole(role string) bool { return role == "admin" || role == "operator" || role == "viewer" }

func (s *Store) IssueUserToken(ctx context.Context, userID, name string, expiresAt *time.Time) (IssuedToken, error) {
	return s.IssueToken(ctx, userID, name, "personal", nil, expiresAt)
}

func (s *Store) IssueToken(ctx context.Context, userID, name, tokenType string, scopes []string, expiresAt *time.Time) (IssuedToken, error) {
	var issued IssuedToken
	name = strings.TrimSpace(name)
	if scopes == nil {
		scopes = []string{}
	}
	if expiresAt == nil {
		defaultExpiry := time.Now().UTC().Add(30 * 24 * time.Hour)
		expiresAt = &defaultExpiry
	}
	if name == "" || len(name) > 128 || !expiresAt.After(time.Now().UTC()) || (tokenType != "personal" && tokenType != "service") {
		return issued, ErrInvalid
	}
	secret := make([]byte, 32)
	if _, err := rand.Read(secret); err != nil {
		return issued, err
	}
	prefix := "jv_pat_"
	if tokenType == "service" {
		prefix = "jv_svc_"
	}
	issued.Token = prefix + base64.RawURLEncoding.EncodeToString(secret)
	digest := sha256.Sum256([]byte(issued.Token))
	issued.ID, issued.UserID, issued.Name, issued.ExpiresAt, issued.TokenType, issued.Scopes = ID(), userID, name, expiresAt, tokenType, scopes
	err := s.tx(ctx, func(tx pgx.Tx) error {
		var status string
		if err := tx.QueryRow(ctx, `SELECT u.status FROM users u JOIN organization_memberships m ON m.user_id=u.id
		 WHERE u.id=$1 AND m.organization_id=$2 AND m.status='active'`, userID, OrganizationID(ctx)).Scan(&status); err != nil {
			return err
		}
		if status != "active" {
			return fmt.Errorf("%w: user is suspended", ErrConflict)
		}
		if err := tx.QueryRow(ctx, `INSERT INTO user_tokens(id,user_id,name,token_hash,expires_at,token_type,scopes)
		 VALUES($1,$2,$3,$4,$5,$6,$7) RETURNING created_at`, issued.ID, userID, name, digest[:], expiresAt, tokenType, jsonBytes(scopes)).Scan(&issued.CreatedAt); err != nil {
			return err
		}
		return event(ctx, tx, "", "user", "user_token.created", issued.ID, map[string]any{"user_id": userID, "name": name, "expires_at": expiresAt})
	})
	if err != nil {
		issued.Token = ""
	}
	return issued, err
}

func (s *Store) UserTokens(ctx context.Context, userID string) ([]UserToken, error) {
	tokens := []UserToken{}
	err := s.tx(ctx, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT id,user_id,name,expires_at,last_used_at,revoked_at,created_at,token_type,scopes
		 FROM user_tokens WHERE user_id=$1 ORDER BY created_at DESC`, userID)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var token UserToken
			var scopes []byte
			if err = rows.Scan(&token.ID, &token.UserID, &token.Name, &token.ExpiresAt, &token.LastUsedAt, &token.RevokedAt, &token.CreatedAt, &token.TokenType, &scopes); err != nil {
				return err
			}
			if err = json.Unmarshal(scopes, &token.Scopes); err != nil {
				return err
			}
			tokens = append(tokens, token)
		}
		return rows.Err()
	})
	return tokens, err
}

func (s *Store) RevokeUserToken(ctx context.Context, id string) error {
	return s.tx(ctx, func(tx pgx.Tx) error {
		var userID string
		if err := tx.QueryRow(ctx, `UPDATE user_tokens SET revoked_at=COALESCE(revoked_at,now())
		 WHERE id=$1 RETURNING user_id`, id).Scan(&userID); err != nil {
			return err
		}
		return event(ctx, tx, "", "user", "user_token.revoked", id, map[string]any{"user_id": userID})
	})
}
