package state

import (
	"context"
	"github.com/jackc/pgx/v5"
	cg "paro/internal/cyberguard"
	"strings"
)

const integrationColumns = "i.id,i.ref,i.project_id,i.vendor,i.name,i.asset_id,i.collector_id,i.notes,i.status,i.last_test_at,i.last_error,i.created_at"

func scanCyberIntegration(row pgx.Row) (cg.Integration, error) {
	var i cg.Integration
	e := row.Scan(&i.ID, &i.Ref, &i.ProjectID, &i.Vendor, &i.Name, &i.AssetID, &i.CollectorID, &i.Notes, &i.Status, &i.LastTestAt, &i.LastError, &i.CreatedAt)
	return i, e
}
func (s *Store) CreateCyberIntegration(ctx context.Context, in cg.IntegrationInput) (cg.Integration, error) {
	if in.ProjectID == "" || in.AssetID == "" || in.CollectorID == "" || strings.TrimSpace(in.Name) == "" || len(in.Name) > 120 || len(in.Notes) > 2000 || !cg.Has([]string{"crowdsec", "wazuh", "suricata"}, in.Vendor) {
		return cg.Integration{}, ErrInvalid
	}
	var out cg.Integration
	err := s.tx(ctx, func(tx pgx.Tx) error {
		var found string
		if e := tx.QueryRow(ctx, "SELECT id FROM cg_collectors WHERE id=$1 AND project_id=$2 AND asset_id=$3 AND vendor=$4 AND status='active'", in.CollectorID, in.ProjectID, in.AssetID, in.Vendor).Scan(&found); e != nil {
			return e
		}
		id := ID()
		if _, e := tx.Exec(ctx, "INSERT INTO cg_integrations(id,project_id,asset_id,collector_id,vendor,name,notes) VALUES($1,$2,$3,$4,$5,$6,$7) ON CONFLICT(organization_id,collector_id) DO NOTHING", id, in.ProjectID, in.AssetID, in.CollectorID, in.Vendor, in.Name, in.Notes); e != nil {
			return e
		}
		var e error
		out, e = scanCyberIntegration(tx.QueryRow(ctx, "SELECT "+integrationColumns+" FROM cg_integrations i WHERE collector_id=$1", in.CollectorID))
		if e != nil {
			return e
		}
		return event(ctx, tx, "", "user", "cyberguard.integration.configured", out.ID, map[string]string{"vendor": in.Vendor})
	})
	return out, err
}
func (s *Store) CyberIntegrations(ctx context.Context, project string) ([]cg.Integration, error) {
	out := []cg.Integration{}
	err := s.tx(ctx, func(tx pgx.Tx) error {
		rows, e := tx.Query(ctx, "SELECT "+integrationColumns+" FROM cg_integrations i WHERE ($1='' OR project_id=$1) ORDER BY created_at DESC LIMIT 100", project)
		if e != nil {
			return e
		}
		defer rows.Close()
		for rows.Next() {
			v, e := scanCyberIntegration(rows)
			if e != nil {
				return e
			}
			out = append(out, v)
		}
		return rows.Err()
	})
	return out, err
}

// This tests the actual local delivery path. It never claims that an engine is
// installed, configured to prevent attacks, or healthy beyond this observation.
func (s *Store) TestCyberIntegration(ctx context.Context, id string) (cg.Integration, error) {
	var out cg.Integration
	err := s.tx(ctx, func(tx pgx.Tx) error {
		_, e := tx.Exec(ctx, `UPDATE cg_integrations i SET status=CASE WHEN c.status<>'active' THEN 'disabled' WHEN c.last_seen IS NULL THEN 'not_connected' WHEN c.last_seen<now()-make_interval(secs=>c.heartbeat_seconds*3) THEN 'stale' WHEN EXISTS(SELECT 1 FROM cg_observations o WHERE o.collector_id=c.id AND NOT o.synthetic AND o.received_at>now()-interval '24 hours') THEN 'verified' ELSE 'not_connected' END,last_test_at=now(),last_error=CASE WHEN c.status<>'active' THEN 'Collector revoked' WHEN c.last_seen IS NULL THEN 'No collector delivery received' WHEN c.last_seen<now()-make_interval(secs=>c.heartbeat_seconds*3) THEN 'Collector heartbeat stale' WHEN NOT EXISTS(SELECT 1 FROM cg_observations o WHERE o.collector_id=c.id AND NOT o.synthetic AND o.received_at>now()-interval '24 hours') THEN 'No non-synthetic alert received in the past day' ELSE '' END FROM cg_collectors c WHERE i.id=$1 AND c.organization_id=i.organization_id AND c.id=i.collector_id`, id)
		if e != nil {
			return e
		}
		out, e = scanCyberIntegration(tx.QueryRow(ctx, "SELECT "+integrationColumns+" FROM cg_integrations i WHERE id=$1", id))
		if e != nil {
			return e
		}
		return event(ctx, tx, "", "user", "cyberguard.integration.tested", id, map[string]string{"status": out.Status})
	})
	return out, err
}
func (s *Store) CyberCollector(ctx context.Context, id string) (cg.Collector, error) {
	var out cg.Collector
	err := s.tx(ctx, func(tx pgx.Tx) error {
		var e error
		out, e = scanCollector(tx.QueryRow(ctx, "SELECT "+collectorColumns+" FROM cg_collectors WHERE id=$1", id))
		return e
	})
	return out, err
}
