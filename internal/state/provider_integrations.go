package state

import (
	"context"
	"errors"
	"github.com/OlegGitH/Rori/internal/apinex"
	"github.com/jackc/pgx/v5"
	"time"
)

type ProviderIntegration struct {
	Provider  string     `json:"provider"`
	Enabled   bool       `json:"enabled"`
	FreeOnly  bool       `json:"free_only"`
	Version   int        `json:"version"`
	UpdatedBy string     `json:"updated_by"`
	UpdatedAt *time.Time `json:"updated_at"`
}

func (s *Store) APINexIntegration(ctx context.Context) (ProviderIntegration, error) {
	out := ProviderIntegration{Provider: "apinex", FreeOnly: true}
	e := s.tx(ctx, func(tx pgx.Tx) error {
		e := tx.QueryRow(ctx, `SELECT enabled,free_only,version,updated_by,updated_at FROM provider_integrations WHERE organization_id=jarvis_current_organization() AND provider='apinex'`).Scan(&out.Enabled, &out.FreeOnly, &out.Version, &out.UpdatedBy, &out.UpdatedAt)
		if errors.Is(e, pgx.ErrNoRows) {
			return nil
		}
		return e
	})
	return out, normalize(e)
}
func (s *Store) SetAPINexIntegration(ctx context.Context, enabled, freeOnly bool, version int) (ProviderIntegration, error) {
	if version < 0 {
		return ProviderIntegration{}, ErrInvalid
	}
	e := s.tx(ctx, func(tx pgx.Tx) error {
		if _, e := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1,0))", OrganizationID(ctx)+":provider:apinex"); e != nil {
			return e
		}
		var current int
		e := tx.QueryRow(ctx, `SELECT version FROM provider_integrations WHERE organization_id=jarvis_current_organization() AND provider='apinex'`).Scan(&current)
		if e != nil && e != pgx.ErrNoRows {
			return e
		}
		if current != version {
			return ErrConflict
		}
		if _, e = tx.Exec(ctx, `INSERT INTO provider_integrations(provider,enabled,free_only,version,updated_by) VALUES('apinex',$1,$2,1,$3) ON CONFLICT(organization_id,provider) DO UPDATE SET enabled=$1,free_only=$2,version=provider_integrations.version+1,updated_by=$3,updated_at=now()`, enabled, freeOnly, auditActor(ctx, "user")); e != nil {
			return e
		}
		return event(ctx, tx, "", "user", "provider.integration.updated", "apinex", map[string]any{"enabled": enabled, "free_only": freeOnly, "version": version + 1})
	})
	if e != nil {
		return ProviderIntegration{}, normalize(e)
	}
	return s.APINexIntegration(ctx)
}
func (s *Store) CheckAPINex(ctx context.Context, model string) error {
	settings, e := s.APINexIntegration(ctx)
	if e != nil {
		return e
	}
	return apinex.Allowed(settings.Enabled, settings.FreeOnly, model)
}

// APINexCredentialID inspects metadata without marking a key as used.
func (s *Store) APINexCredentialID(ctx context.Context) (string, error) {
	var id string
	e := s.tx(ctx, func(tx pgx.Tx) error {
		e := tx.QueryRow(ctx, `SELECT id FROM provider_credentials WHERE organization_id=jarvis_current_organization() AND provider='apinex' AND status='active' ORDER BY created_at DESC LIMIT 1`).Scan(&id)
		if e == pgx.ErrNoRows {
			return nil
		}
		return e
	})
	return id, normalize(e)
}
