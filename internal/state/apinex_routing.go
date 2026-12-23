package state

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"github.com/OlegGitH/Rori/internal/apinex"
	"github.com/jackc/pgx/v5"
)

// APINexRoutingRule is an organization-wide allowlist and ordered preference.
// It changes future submissions only; runs retain their frozen route chains.
type APINexRoutingRule struct {
	Enabled          bool                `json:"enabled"`
	Slots            map[string][]string `json:"slots"`
	Version          int                 `json:"version"`
	CatalogCheckedAt *time.Time          `json:"catalog_checked_at"`
	UpdatedBy        string              `json:"updated_by"`
	UpdatedAt        *time.Time          `json:"updated_at"`
}

// SuggestedAPINexRouting uses provider-advertised IDs, not verified upstream
// identities or quality benchmarks. Engineering is deliberately left on its
// existing tool-capable route. Operators may add text-only engineering slots.
func SuggestedAPINexRouting() APINexRoutingRule {
	return APINexRoutingRule{Slots: map[string][]string{
		"research/quick":    {"apinex::free/gemini-3.8-flash", "apinex::free/gpt-6-luna"},
		"research/standard": {"apinex::free/kimi-k3", "apinex::free/gemini-3.8-flash"},
		"research/hard":     {"apinex::free/gemini-3.1-pro", "apinex::free/claude-sonnet-4.6"},
		"critic/quick":      {"apinex::free/gpt-6-luna", "apinex::free/deepseek-v4.1-flash"},
		"critic/standard":   {"apinex::free/claude-sonnet-4.6", "apinex::free/gpt-6-luna"},
		"critic/hard":       {"apinex::free/claude-opus-4.6", "apinex::free/deepseek-v4-pro-0813"},
	}}
}

func ValidAPINexRouting(in APINexRoutingRule) bool {
	if in.Version < 0 || in.Version > 1000000 || in.Slots == nil || len(in.Slots) > 9 || (in.Enabled && len(in.Slots) == 0) {
		return false
	}
	for slot, routes := range in.Slots {
		role, tier, ok := strings.Cut(slot, "/")
		if !ok || (role != "research" && role != "critic" && role != "engineering") || (tier != "quick" && tier != "standard" && tier != "hard") || len(routes) == 0 || len(routes) > 3 {
			return false
		}
		seen := map[string]bool{}
		for _, ref := range routes {
			if !strings.HasPrefix(ref, "apinex::free/") || len(ref) <= len("apinex::free/") || len(ref) > 128 || strings.ContainsAny(ref, " \r\n\t?#\\") || strings.Contains(strings.TrimPrefix(ref, "apinex::"), "::") || seen[ref] {
				return false
			}
			seen[ref] = true
		}
	}
	return true
}

func (s *Store) APINexRouting(ctx context.Context) (APINexRoutingRule, error) {
	out := SuggestedAPINexRouting()
	err := s.tx(ctx, func(tx pgx.Tx) error {
		var slots []byte
		err := tx.QueryRow(ctx, `SELECT enabled,slots,version,catalog_checked_at,updated_by,updated_at FROM apinex_routing_rules WHERE organization_id=jarvis_current_organization()`).Scan(&out.Enabled, &slots, &out.Version, &out.CatalogCheckedAt, &out.UpdatedBy, &out.UpdatedAt)
		if err == pgx.ErrNoRows {
			return nil
		}
		if err != nil {
			return err
		}
		out.Slots = nil
		return json.Unmarshal(slots, &out.Slots)
	})
	return out, normalize(err)
}

// SaveAPINexRouting validates against a freshly fetched authenticated catalog
// when enabling. CAS, new profiles and the audit event commit atomically.
func (s *Store) SaveAPINexRouting(ctx context.Context, in APINexRoutingRule, catalog []apinex.Model) (APINexRoutingRule, error) {
	if !ValidAPINexRouting(in) {
		return APINexRoutingRule{}, ErrInvalid
	}
	available := map[string]bool{}
	for _, model := range catalog {
		if model.Free {
			available["apinex::"+model.ID] = true
		}
	}
	if in.Enabled {
		for _, routes := range in.Slots {
			for _, ref := range routes {
				if !available[ref] {
					return APINexRoutingRule{}, ErrInvalid
				}
			}
		}
	}
	err := s.tx(ctx, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1,0))", OrganizationID(ctx)+":apinex:routing"); err != nil {
			return err
		}
		var version int
		err := tx.QueryRow(ctx, `SELECT version FROM apinex_routing_rules WHERE organization_id=jarvis_current_organization()`).Scan(&version)
		if err != nil && err != pgx.ErrNoRows {
			return err
		}
		if version != in.Version {
			return ErrConflict
		}
		if in.Enabled {
			var enabled bool
			if err = tx.QueryRow(ctx, `SELECT enabled FROM provider_integrations WHERE organization_id=jarvis_current_organization() AND provider='apinex' FOR SHARE`).Scan(&enabled); err != nil {
				return err
			}
			if !enabled {
				return ErrConflict
			}
			for _, routes := range in.Slots {
				for _, ref := range routes {
					if _, err = ensureProfile(ctx, tx, ref); err != nil {
						return err
					}
					// A profile can still say "no credential" after an earlier disabled
					// integration. Successful credential/catalog validation makes it
					// eligible as unknown immediately; preserve failures and operator mode.
					if _, err = tx.Exec(ctx, `UPDATE model_profiles SET status='unknown',status_reason='Credential and catalog validated; generation quality unverified',status_changed_at=now(),updated_at=now() WHERE organization_id=jarvis_current_organization() AND reference=$1 AND status='unavailable'`, ref); err != nil {
						return err
					}
				}
			}
		}
		raw, err := json.Marshal(in.Slots)
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `INSERT INTO apinex_routing_rules(enabled,slots,version,catalog_checked_at,updated_by) VALUES($1,$2,1,CASE WHEN $1 THEN now() END,$3) ON CONFLICT(organization_id) DO UPDATE SET enabled=$1,slots=$2,version=apinex_routing_rules.version+1,catalog_checked_at=CASE WHEN $1 THEN now() ELSE apinex_routing_rules.catalog_checked_at END,updated_by=$3,updated_at=now()`, in.Enabled, raw, auditActor(ctx, "user"))
		if err != nil {
			return err
		}
		return event(ctx, tx, "", "user", "model.routing_rule.updated", "apinex", map[string]any{"enabled": in.Enabled, "version": version + 1, "slots": in.Slots, "scope": "future_runs"})
	})
	if err != nil {
		return APINexRoutingRule{}, normalize(err)
	}
	return s.APINexRouting(ctx)
}
