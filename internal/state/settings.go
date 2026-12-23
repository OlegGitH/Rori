package state

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/OlegGitH/Rori/internal/egress"
)

// OrganizationSettings are runtime limits and protections. Autonomy fields
// are frozen into each new run; the firewall and egress settings apply to
// every model and tool call.
type OrganizationSettings struct {
	DeviceReads        bool      `json:"device_reads"`
	DeviceCommands     bool      `json:"device_commands"`
	MaxSpecialistTurns int       `json:"max_specialist_turns"`
	MaxJobs            int       `json:"max_jobs"`
	MaxManagerRounds   int       `json:"max_manager_rounds"`
	FirewallMode       string    `json:"firewall_mode"`
	EgressEnforced     bool      `json:"egress_enforced"`
	UpdatedBy          string    `json:"updated_by"`
	UpdatedAt          time.Time `json:"updated_at"`
}

// DefaultSettings are the settings of an organization nobody configured.
func DefaultSettings() OrganizationSettings {
	return OrganizationSettings{DeviceReads: true, DeviceCommands: true, MaxSpecialistTurns: 8, MaxJobs: 12, MaxManagerRounds: 8, FirewallMode: "flag", UpdatedBy: "system"}
}

func (s *Store) Settings(ctx context.Context) (OrganizationSettings, error) {
	settings := DefaultSettings()
	err := s.tx(ctx, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, `SELECT device_reads,device_commands,max_specialist_turns,max_jobs,max_manager_rounds,firewall_mode,egress_enforced,updated_by,updated_at
		 FROM organization_settings WHERE organization_id=jarvis_current_organization()`).
			Scan(&settings.DeviceReads, &settings.DeviceCommands, &settings.MaxSpecialistTurns, &settings.MaxJobs, &settings.MaxManagerRounds, &settings.FirewallMode, &settings.EgressEnforced, &settings.UpdatedBy, &settings.UpdatedAt)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		return err
	})
	return settings, normalize(err)
}

func (s *Store) UpdateSettings(ctx context.Context, in OrganizationSettings) (OrganizationSettings, error) {
	if in.MaxSpecialistTurns < 1 || in.MaxSpecialistTurns > 20 || in.MaxJobs < 1 || in.MaxJobs > 40 || in.MaxManagerRounds < 1 || in.MaxManagerRounds > 16 {
		return in, fmt.Errorf("%w: limits out of range", ErrInvalid)
	}
	switch in.FirewallMode {
	case "off", "flag", "redact", "block":
	default:
		return in, fmt.Errorf("%w: firewall mode must be off, flag, redact, or block", ErrInvalid)
	}
	err := s.tx(ctx, func(tx pgx.Tx) error {
		if in.EgressEnforced {
			var rules int
			if err := tx.QueryRow(ctx, "SELECT count(*) FROM egress_rules WHERE organization_id=jarvis_current_organization()").Scan(&rules); err != nil {
				return err
			}
			if rules == 0 {
				return fmt.Errorf("%w: add at least one allowed host before enforcing egress", ErrInvalid)
			}
		}
		if _, err := tx.Exec(ctx, `INSERT INTO organization_settings(device_reads,device_commands,max_specialist_turns,max_jobs,max_manager_rounds,firewall_mode,egress_enforced,updated_by,updated_at)
		 VALUES($1,$2,$3,$4,$5,$6,$7,$8,now()) ON CONFLICT (organization_id) DO UPDATE SET device_reads=$1,device_commands=$2,max_specialist_turns=$3,max_jobs=$4,
		 max_manager_rounds=$5,firewall_mode=$6,egress_enforced=$7,updated_by=$8,updated_at=now()`,
			in.DeviceReads, in.DeviceCommands, in.MaxSpecialistTurns, in.MaxJobs, in.MaxManagerRounds, in.FirewallMode, in.EgressEnforced, auditActor(ctx, "user")); err != nil {
			return err
		}
		return event(ctx, tx, "", "user", "settings.updated", OrganizationID(ctx), in)
	})
	if err != nil {
		return in, normalize(err)
	}
	return s.Settings(ctx)
}

// ToolPolicy is an operator's decision about one tool. Tools without a row
// run under their default mode.
type ToolPolicy struct {
	Tool      string    `json:"tool"`
	Mode      string    `json:"mode"`
	Note      string    `json:"note"`
	UpdatedBy string    `json:"updated_by"`
	UpdatedAt time.Time `json:"updated_at"`
}

func (s *Store) ToolPolicies(ctx context.Context) (map[string]ToolPolicy, error) {
	policies := map[string]ToolPolicy{}
	err := s.tx(ctx, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, "SELECT tool,mode,note,updated_by,updated_at FROM tool_policies WHERE organization_id=jarvis_current_organization()")
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var p ToolPolicy
			if err = rows.Scan(&p.Tool, &p.Mode, &p.Note, &p.UpdatedBy, &p.UpdatedAt); err != nil {
				return err
			}
			policies[p.Tool] = p
		}
		return rows.Err()
	})
	return policies, normalize(err)
}

// SetToolPolicy records a tool's mode. allowApproval is false for tools that
// have no approval path (memory reads, provider tools).
func (s *Store) SetToolPolicy(ctx context.Context, tool, mode, note string, allowApproval bool) (ToolPolicy, error) {
	if mode != "auto" && mode != "disabled" && !(mode == "approval" && allowApproval) {
		return ToolPolicy{}, fmt.Errorf("%w: unsupported mode %q for %s", ErrInvalid, mode, tool)
	}
	var p ToolPolicy
	err := s.tx(ctx, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `INSERT INTO tool_policies(tool,mode,note,updated_by) VALUES($1,$2,$3,$4)
		 ON CONFLICT (organization_id,tool) DO UPDATE SET mode=$2,note=$3,updated_by=$4,updated_at=now() RETURNING tool,mode,note,updated_by,updated_at`,
			tool, mode, strings.TrimSpace(note), auditActor(ctx, "user")).Scan(&p.Tool, &p.Mode, &p.Note, &p.UpdatedBy, &p.UpdatedAt); err != nil {
			return err
		}
		return event(ctx, tx, "", "user", "tool_policy.updated", tool, map[string]string{"mode": mode, "note": note})
	})
	return p, normalize(err)
}

type EgressRule struct {
	Host      string    `json:"host"`
	Note      string    `json:"note"`
	CreatedBy string    `json:"created_by"`
	CreatedAt time.Time `json:"created_at"`
}

var hostPattern = regexp.MustCompile(`^(\*\.)?[a-z0-9]([a-z0-9-]*[a-z0-9])?(\.[a-z0-9]([a-z0-9-]*[a-z0-9])?)*$`)

func (s *Store) EgressRules(ctx context.Context) ([]EgressRule, error) {
	rules := []EgressRule{}
	err := s.tx(ctx, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, "SELECT host,note,created_by,created_at FROM egress_rules WHERE organization_id=jarvis_current_organization() ORDER BY host")
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var r EgressRule
			if err = rows.Scan(&r.Host, &r.Note, &r.CreatedBy, &r.CreatedAt); err != nil {
				return err
			}
			rules = append(rules, r)
		}
		return rows.Err()
	})
	return rules, normalize(err)
}

func (s *Store) AddEgressRule(ctx context.Context, host, note string) (EgressRule, error) {
	host = strings.ToLower(strings.TrimSpace(host))
	if !hostPattern.MatchString(host) || len(host) > 253 {
		return EgressRule{}, fmt.Errorf("%w: host must be a domain such as api.openai.com or *.example.com", ErrInvalid)
	}
	var r EgressRule
	err := s.tx(ctx, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `INSERT INTO egress_rules(host,note,created_by) VALUES($1,$2,$3)
		 ON CONFLICT (organization_id,host) DO UPDATE SET note=$2 RETURNING host,note,created_by,created_at`, host, strings.TrimSpace(note), auditActor(ctx, "user")).
			Scan(&r.Host, &r.Note, &r.CreatedBy, &r.CreatedAt); err != nil {
			return err
		}
		return event(ctx, tx, "", "user", "egress.allowed", host, map[string]string{"note": note})
	})
	return r, normalize(err)
}

// RemoveEgressRule refuses to remove the last rule while egress is enforced,
// which would silently block every provider call.
func (s *Store) RemoveEgressRule(ctx context.Context, host string) error {
	return s.tx(ctx, func(tx pgx.Tx) error {
		var enforced bool
		var rules int
		if err := tx.QueryRow(ctx, `SELECT COALESCE((SELECT egress_enforced FROM organization_settings WHERE organization_id=jarvis_current_organization()),false),
		 (SELECT count(*) FROM egress_rules WHERE organization_id=jarvis_current_organization())`).Scan(&enforced, &rules); err != nil {
			return err
		}
		if enforced && rules <= 1 {
			return fmt.Errorf("%w: turn off egress enforcement before removing the last allowed host", ErrConflict)
		}
		tag, err := tx.Exec(ctx, "DELETE FROM egress_rules WHERE organization_id=jarvis_current_organization() AND host=$1", strings.ToLower(host))
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrNotFound
		}
		return event(ctx, tx, "", "user", "egress.removed", host, map[string]string{})
	})
}

// HostAllowed reports whether a host may be contacted under the
// organization's egress rules.
func HostAllowed(rules []EgressRule, host string) bool {
	host = strings.ToLower(host)
	for _, rule := range rules {
		if rule.Host == host || (strings.HasPrefix(rule.Host, "*.") && strings.HasSuffix(host, rule.Host[1:])) {
			return true
		}
	}
	return false
}

// CheckEgress refuses a host the organization's egress rules do not allow and
// records the attempt as a finding once per host and day. The error matches
// both ErrConflict and egress.ErrBlocked. It implements egress.Checker.
func (s *Store) CheckEgress(ctx context.Context, host string) error {
	settings, err := s.Settings(ctx)
	if err != nil || !settings.EgressEnforced {
		return err
	}
	rules, err := s.EgressRules(ctx)
	if err != nil {
		return err
	}
	if HostAllowed(rules, host) {
		return nil
	}
	_, _ = s.RecordFinding(ctx, FindingInput{Kind: "threat", Rule: "egress-blocked", Severity: "medium", Title: "An outbound call was blocked by egress rules",
		Detail: "Rori refused to contact " + host + " because it is not an allowed host.", SubjectType: "host", SubjectID: host,
		Evidence: map[string]string{"host": host}, Fingerprint: "egress-blocked:" + host + ":" + time.Now().UTC().Format("2006-01-02")})
	return fmt.Errorf("%w: %w", ErrConflict, &egress.BlockedError{Host: host})
}
