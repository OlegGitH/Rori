package state

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// Identity signals: refused authentications, token origins and the sentinel
// facts built from them. Nothing in this file changes authority; it only makes
// attacks visible and reviewable.

// AuthFailure is one refused authentication.
type AuthFailure struct {
	ID        int64     `json:"id"`
	Method    string    `json:"method"`
	TokenHint string    `json:"token_hint"`
	RemoteIP  string    `json:"remote_ip"`
	UserAgent string    `json:"user_agent"`
	Path      string    `json:"path"`
	Reason    string    `json:"reason"`
	CreatedAt time.Time `json:"created_at"`
}

// TokenHint identifies a presented token for correlation without storing
// it: the first 12 hex characters of its SHA-256.
func TokenHint(token string) string {
	if token == "" {
		return ""
	}
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])[:12]
}

func clip(value string, limit int) string {
	value = strings.ToValidUTF8(strings.TrimSpace(value), "")
	if len(value) > limit {
		return value[:limit]
	}
	return value
}

// RecordAuthFailure stores a refused authentication. It runs outside any
// organization context; attribution happens inside the database function.
func (s *Store) RecordAuthFailure(ctx context.Context, token, method, remoteIP, userAgent, path, reason string) error {
	var hash []byte
	if token != "" {
		sum := sha256.Sum256([]byte(token))
		hash = sum[:]
	}
	switch method {
	case "bearer", "session", "device", "alien", "none":
	default:
		method = "none"
	}
	_, err := s.Pool.Exec(ctx, `SELECT jarvis_record_auth_failure($1,$2,$3,$4,$5,$6,$7)`,
		hash, method, TokenHint(token), clip(remoteIP, 64), clip(userAgent, 200), clip(path, 200), clip(reason, 120))
	return err
}

// AuthFailures lists the failures attributed to the organization bound to ctx.
func (s *Store) AuthFailures(ctx context.Context, hours, limit int) ([]AuthFailure, error) {
	if hours <= 0 || hours > 24*30 {
		hours = 24
	}
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	rows, err := s.Pool.Query(ctx, `SELECT id,method,token_hint,remote_ip,user_agent,path,reason,created_at FROM jarvis_auth_failures($1,$2,$3)`, OrganizationID(ctx), hours, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := []AuthFailure{}
	for rows.Next() {
		var f AuthFailure
		if err = rows.Scan(&f.ID, &f.Method, &f.TokenHint, &f.RemoteIP, &f.UserAgent, &f.Path, &f.Reason, &f.CreatedAt); err != nil {
			return nil, err
		}
		result = append(result, f)
	}
	return result, rows.Err()
}

// PruneAuthFailures removes failures older than the retention window.
func (s *Store) PruneAuthFailures(ctx context.Context, days int) (int64, error) {
	var n int64
	err := s.Pool.QueryRow(ctx, `SELECT jarvis_prune_auth_failures($1)`, days).Scan(&n)
	return n, err
}

// TouchTokenOrigin records where a token was just used from. It reports
// whether that address is new for the token and whether the token had any
// recorded address before, so the first use after this upgrade is not an
// alarm.
func (s *Store) TouchTokenOrigin(ctx context.Context, credentialID, remoteIP, userAgent string) (newOrigin, hadOrigins bool, err error) {
	remoteIP, userAgent = clip(remoteIP, 64), clip(userAgent, 200)
	if credentialID == "" || remoteIP == "" {
		return false, false, nil
	}
	err = s.tx(ctx, func(tx pgx.Tx) error {
		var known []string
		if err := tx.QueryRow(ctx, `SELECT known_ips FROM user_tokens WHERE id=$1 AND organization_id=jarvis_current_organization() FOR UPDATE`, credentialID).Scan(&known); err != nil {
			return err
		}
		hadOrigins = len(known) > 0
		for _, ip := range known {
			if ip == remoteIP {
				_, err := tx.Exec(ctx, `UPDATE user_tokens SET last_ip=$2,last_user_agent=$3 WHERE id=$1`, credentialID, remoteIP, userAgent)
				return err
			}
		}
		newOrigin = true
		if len(known) >= 20 {
			known = known[len(known)-19:]
		}
		known = append(known, remoteIP)
		if _, err := tx.Exec(ctx, `UPDATE user_tokens SET last_ip=$2,last_user_agent=$3,known_ips=$4 WHERE id=$1`, credentialID, remoteIP, userAgent, known); err != nil {
			return err
		}
		if !hadOrigins {
			return nil
		}
		return event(ctx, tx, "", "system", "user_token.new_origin", credentialID, map[string]any{"remote_ip": remoteIP, "user_agent": userAgent, "known": len(known)})
	})
	return newOrigin, hadOrigins, normalize(err)
}

// OperationalRules are sentinel rules about cost, capacity and health. Their
// findings expire after a week without recurrence; security findings never do.
var OperationalRules = []string{"provider-exhausted", "retry-storm", "stale-device", "budget-exhausted", "cost-spike", "concurrency-burst", "reject-chain", "tool-call-loop", "runaway-delegation"}

// ExpireOperationalFindings resolves open operational findings not seen for
// seven days, so the security pages show what is current.
func (s *Store) ExpireOperationalFindings(ctx context.Context) (int64, error) {
	var n int64
	err := s.tx(ctx, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `UPDATE security_findings SET status='resolved',updated_at=now() WHERE organization_id=jarvis_current_organization() AND status='open' AND rule=ANY($1) AND last_seen<now()-interval '7 days'`, OperationalRules)
		n = tag.RowsAffected()
		return err
	})
	return n, err
}

// identityFacts adds identity and authority signals to a
// sentinel scan. Each row's key is stable so a finding is recorded once.
func (s *Store) identityFacts(ctx context.Context, tx pgx.Tx, facts *SentinelFacts) error {
	org := OrganizationID(ctx)
	queries := []struct {
		target *[]SignalRow
		sql    string
		args   []any
	}{
		{&facts.AuthBursts, `SELECT remote_ip||':'||to_char(date_trunc('hour',last_at),'YYYY-MM-DD"T"HH24'),'address',remote_ip,'',failures::int,0,
		 failures||' refused authentications in one hour from '||remote_ip,last_at FROM jarvis_auth_failure_bursts($1)`, []any{org}},
		{&facts.TokenOrigins, `SELECT 'event:'||id,'token',record_id,'',1,0,'token used from new address '||COALESCE(data->>'remote_ip',''),created_at
		 FROM events WHERE organization_id=jarvis_current_organization() AND type='user_token.new_origin' AND created_at>now()-interval '24 hours'`, nil},
		{&facts.AuthorityChanges, `SELECT 'event:'||e.id,'event',e.type,'',1,0,e.type||' '||left(e.data::text,300),e.created_at FROM events e
		 WHERE e.organization_id=jarvis_current_organization() AND e.created_at>now()-interval '24 hours' AND (
		  (e.type='user.updated' AND e.data->>'role'='admin')
		  OR e.type IN ('organization.suspended','organization.reactivated','project.shared','webhook.created','mcp_server.created','mcp_server.pinned')
		  OR (e.type='settings.updated' AND (e.data->>'firewall_mode'='off' OR e.data->>'egress_enforced'='false'))
		  OR (e.type='user_token.created' AND EXISTS (SELECT 1 FROM organization_memberships m WHERE m.organization_id=e.organization_id AND m.user_id=e.data->>'user_id' AND m.role='admin')))`, nil},
		{&facts.FirewallBursts, `SELECT g||':'||to_char(date_trunc('day',max(last_seen)),'YYYY-MM-DD'),'run',g,COALESCE(max(run_id),''),count(*)::int,0,
		 count(*)||' memory-firewall interceptions in one day',max(last_seen)
		 FROM (SELECT COALESCE(run_id,subject_id) g,run_id,last_seen FROM security_findings WHERE organization_id=jarvis_current_organization() AND kind='firewall' AND last_seen>now()-interval '24 hours') f
		 GROUP BY g HAVING count(*)>=5`, nil},
	}
	for _, q := range queries {
		rows, err := tx.Query(ctx, q.sql, q.args...)
		if err != nil {
			return err
		}
		for rows.Next() {
			var r SignalRow
			if err = rows.Scan(&r.Key, &r.SubjectType, &r.SubjectID, &r.RunID, &r.Count, &r.Amount, &r.Detail, &r.At); err != nil {
				rows.Close()
				return err
			}
			*q.target = append(*q.target, r)
		}
		rows.Close()
		if err = rows.Err(); err != nil {
			return err
		}
	}
	return nil
}

// SecurityEvidence is the bounded package a specialist may read when it
// investigates. Everything in it was written by Rori, but some strings came
// from outside (device errors, tool names), so callers treat it as data.
func (s *Store) SecurityEvidence(ctx context.Context) (map[string]any, error) {
	out := map[string]any{"untrusted_content": true, "as_of": time.Now().UTC()}
	counts, err := s.FindingCounts(ctx)
	if err != nil {
		return nil, err
	}
	out["finding_counts"] = counts
	findings, err := s.Findings(ctx, FindingFilter{Status: "open", Limit: 40})
	if err != nil {
		return nil, err
	}
	open := make([]map[string]any, 0, len(findings))
	for _, f := range findings {
		open = append(open, map[string]any{"ref": f.Ref, "kind": f.Kind, "rule": f.Rule, "severity": f.Severity, "title": f.Title, "subject": f.SubjectType + ":" + f.SubjectID, "occurrences": f.Occurrences, "last_seen": f.LastSeen})
	}
	out["open_findings"] = open
	incidents, err := s.Incidents(ctx)
	if err != nil {
		return nil, err
	}
	openIncidents := []map[string]any{}
	for _, i := range incidents {
		if i.Status != "resolved" && len(openIncidents) < 20 {
			openIncidents = append(openIncidents, map[string]any{"ref": i.Ref, "title": i.Title, "severity": i.Severity, "status": i.Status, "opened": i.CreatedAt})
		}
	}
	out["open_incidents"] = openIncidents
	failures, err := s.AuthFailures(ctx, 24, 200)
	if err != nil {
		return nil, err
	}
	byIP := map[string]int{}
	for _, f := range failures {
		byIP[f.RemoteIP]++
	}
	out["auth_failures_24h"] = map[string]any{"total": len(failures), "by_address": byIP}
	settings, err := s.Settings(ctx)
	if err != nil {
		return nil, err
	}
	out["protections"] = map[string]any{"firewall_mode": settings.FirewallMode, "egress_enforced": settings.EgressEnforced}
	return out, nil
}
