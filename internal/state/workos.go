package state

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

type WorkOSEvent struct {
	ID        string          `json:"id"`
	Event     string          `json:"event"`
	CreatedAt time.Time       `json:"created_at"`
	Data      json.RawMessage `json:"data"`
}

type workOSObject struct {
	ID             string `json:"id"`
	Name           string `json:"name"`
	Email          string `json:"email"`
	FirstName      string `json:"first_name"`
	LastName       string `json:"last_name"`
	UserID         string `json:"user_id"`
	OrganizationID string `json:"organization_id"`
	Status         string `json:"status"`
	Role           any    `json:"role"`
}

func externalLocalID(prefix, external string) string {
	digest := sha256.Sum256([]byte(external))
	return prefix + hex.EncodeToString(digest[:12])
}
func roleName(value any) string {
	if text, ok := value.(string); ok {
		return normalizeRole(text)
	}
	if object, ok := value.(map[string]any); ok {
		if text, ok := object["slug"].(string); ok {
			return normalizeRole(text)
		}
	}
	return "viewer"
}
func normalizeRole(value string) string {
	switch strings.ToLower(value) {
	case "admin", "operator", "viewer":
		return strings.ToLower(value)
	default:
		return "viewer"
	}
}

func (s *Store) ApplyWorkOSEvent(ctx context.Context, eventInput WorkOSEvent, raw []byte) error {
	if eventInput.ID == "" || eventInput.Event == "" || len(raw) == 0 {
		return ErrInvalid
	}
	var object workOSObject
	if json.Unmarshal(eventInput.Data, &object) != nil || object.ID == "" {
		return ErrInvalid
	}
	if eventInput.CreatedAt.IsZero() {
		eventInput.CreatedAt = time.Now().UTC()
	}
	hash := sha256.Sum256(raw)
	return s.tx(ctx, func(tx pgx.Tx) error {
		var exists bool
		if err := tx.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM identity_webhook_events WHERE id=$1)", eventInput.ID).Scan(&exists); err != nil {
			return err
		}
		if exists {
			return nil
		}
		switch eventInput.Event {
		case "organization.created", "organization.updated":
			name := strings.TrimSpace(object.Name)
			if name == "" {
				name = "Provisioning organization"
			}
			slug := "workos-" + strings.TrimPrefix(externalLocalID("", object.ID), "")
			_, err := tx.Exec(ctx, `INSERT INTO organizations(id,external_id,slug,name,identity_updated_at) VALUES($1,$2,$3,$4,$5)
			 ON CONFLICT(external_id) DO UPDATE SET name=EXCLUDED.name,identity_updated_at=EXCLUDED.identity_updated_at,updated_at=now()
			 WHERE organizations.identity_updated_at IS NULL OR organizations.identity_updated_at <= EXCLUDED.identity_updated_at`, externalLocalID("org_", object.ID), object.ID, slug, name, eventInput.CreatedAt)
			if err != nil {
				return err
			}
		case "user.created", "user.updated":
			email := strings.ToLower(strings.TrimSpace(object.Email))
			if email == "" {
				email = externalLocalID("user-", object.ID) + "@workos.invalid"
			}
			name := strings.TrimSpace(object.FirstName + " " + object.LastName)
			if name == "" {
				name = email
			}
			_, err := tx.Exec(ctx, `INSERT INTO users(id,external_id,name,email,role,status,identity_updated_at) VALUES($1,$2,$3,$4,'viewer','active',$5)
			 ON CONFLICT(external_id) DO UPDATE SET name=EXCLUDED.name,email=EXCLUDED.email,identity_updated_at=EXCLUDED.identity_updated_at,updated_at=now()
			 WHERE users.identity_updated_at IS NULL OR users.identity_updated_at <= EXCLUDED.identity_updated_at`, externalLocalID("usr_", object.ID), object.ID, name, email, eventInput.CreatedAt)
			if err != nil {
				return err
			}
		case "organization_membership.created", "organization_membership.updated", "organization_membership.deleted":
			if object.UserID == "" || object.OrganizationID == "" {
				return ErrInvalid
			}
			organizationID, userID := externalLocalID("org_", object.OrganizationID), externalLocalID("usr_", object.UserID)
			_, err := tx.Exec(ctx, `INSERT INTO organizations(id,external_id,slug,name,identity_updated_at) VALUES($1,$2,$3,'Provisioning organization',$4) ON CONFLICT(external_id) DO NOTHING`, organizationID, object.OrganizationID, "workos-"+strings.TrimPrefix(externalLocalID("", object.OrganizationID), ""), eventInput.CreatedAt)
			if err != nil {
				return err
			}
			_, err = tx.Exec(ctx, `INSERT INTO users(id,external_id,name,email,role,status,identity_updated_at) VALUES($1,$2,'Provisioning user',$3,'viewer','active',$4) ON CONFLICT(external_id) DO NOTHING`, userID, object.UserID, externalLocalID("user-", object.UserID)+"@workos.invalid", eventInput.CreatedAt)
			if err != nil {
				return err
			}
			status := "active"
			if eventInput.Event == "organization_membership.deleted" || object.Status == "inactive" {
				status = "inactive"
			}
			_, err = tx.Exec(ctx, `INSERT INTO organization_memberships(organization_id,user_id,external_id,role,status,identity_updated_at) VALUES($1,$2,$3,$4,$5,$6)
			 ON CONFLICT(organization_id,user_id) DO UPDATE SET external_id=EXCLUDED.external_id,role=EXCLUDED.role,status=EXCLUDED.status,identity_updated_at=EXCLUDED.identity_updated_at,updated_at=now()
			 WHERE organization_memberships.identity_updated_at IS NULL OR organization_memberships.identity_updated_at <= EXCLUDED.identity_updated_at`, organizationID, userID, object.ID, roleName(object.Role), status, eventInput.CreatedAt)
			if err != nil {
				return err
			}
		default:
			// Unknown signed events are recorded for idempotency and future replay.
		}
		_, err := tx.Exec(ctx, "INSERT INTO identity_webhook_events(id,event_type,occurred_at,payload_hash) VALUES($1,$2,$3,$4)", eventInput.ID, eventInput.Event, eventInput.CreatedAt, hex.EncodeToString(hash[:]))
		return err
	})
}
