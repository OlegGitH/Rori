package state

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
)

// ReadinessFacts are the stored facts behind the console's readiness check.
type ReadinessFacts struct {
	// LastStewardCycle is a model-observation timestamp, never a worker heartbeat.
	// Retained for diagnostics; readiness uses Temporal polling independently.
	LastStewardCycle   *time.Time
	ConnectedProviders []string
	PolicyVersion      int64
	ActiveRuns         int
	WaitingRuns        int
	PendingApprovals   int
	ActiveDevices      int // Active registrations; not proof of a live connection.
	OnlineDevices      int // Active devices with a heartbeat within 90 seconds.
}

func (s *Store) ReadinessFacts(ctx context.Context) (ReadinessFacts, error) {
	var facts ReadinessFacts
	err := s.tx(ctx, func(tx pgx.Tx) error {
		const org = "organization_id=jarvis_current_organization()"
		if err := tx.QueryRow(ctx, `SELECT
		 (SELECT max(observed_at) FROM model_profiles WHERE `+org+`),
		 COALESCE((SELECT max(version) FROM model_policies WHERE `+org+`),0),
		 (SELECT count(*) FROM runs WHERE `+org+` AND status IN ('queued','running','waiting_provider','cancel_requested')),
		 (SELECT count(*) FROM runs WHERE `+org+` AND status='waiting_provider'),
		 (SELECT count(*) FROM approvals WHERE `+org+` AND status='pending'),
		 (SELECT count(*) FROM devices WHERE `+org+` AND status='active'),
		 (SELECT count(*) FROM devices WHERE `+org+` AND status='active' AND last_seen_at>now()-interval '90 seconds' AND last_seen_at<=now())`).
			Scan(&facts.LastStewardCycle, &facts.PolicyVersion, &facts.ActiveRuns, &facts.WaitingRuns, &facts.PendingApprovals, &facts.ActiveDevices, &facts.OnlineDevices); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, "SELECT DISTINCT provider FROM provider_credentials WHERE "+org+" AND status='active' AND last_test_status='connected' ORDER BY provider")
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var provider string
			if err = rows.Scan(&provider); err != nil {
				return err
			}
			facts.ConnectedProviders = append(facts.ConnectedProviders, provider)
		}
		return rows.Err()
	})
	return facts, normalize(err)
}
