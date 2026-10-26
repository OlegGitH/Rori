package state

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

type ProjectScanConfig struct {
	Name             string   `json:"name"`
	Kind             string   `json:"kind"`
	Enabled          bool     `json:"enabled"`
	ProjectIDs       []string `json:"project_ids"`
	IntervalMinutes  int      `json:"interval_minutes"`
	LookbackHours    int      `json:"lookback_hours"`
	StaleHours       int      `json:"stale_hours"`
	CostThresholdUSD float64  `json:"cost_threshold_usd"`
}

type ProjectScanAgent struct {
	ProjectScanConfig
	ID            string     `json:"id"`
	NextScanAt    time.Time  `json:"next_scan_at"`
	RequestedAt   *time.Time `json:"requested_at"`
	LeaseUntil    *time.Time `json:"lease_until"`
	LastScannedAt *time.Time `json:"last_scanned_at"`
	LastError     string     `json:"last_error"`
	Status        string     `json:"status"`
}

type ProjectScanClaim struct {
	ProjectScanConfig
	AgentID, ScanID, LeaseToken string
	StartedAt                   time.Time
}

type ProjectScanObservation struct {
	ProjectID    string   `json:"project_id"`
	Ref          string   `json:"ref"`
	Title        string   `json:"title"`
	Status       string   `json:"status"`
	Summary      string   `json:"summary"`
	RecordIDs    []string `json:"record_ids"`
	ActiveRuns   int      `json:"active_runs"`
	FailedRuns   int      `json:"failed_runs"`
	StaleRuns    int      `json:"stale_runs"`
	PlannedTasks int      `json:"planned_tasks"`
	Approvals    int      `json:"pending_approvals"`
	Findings     int      `json:"open_findings"`
	Severe       int      `json:"severe_findings"`
	Tokens       int64    `json:"tokens"`
	CostUSD      float64  `json:"estimated_cost_usd"`
	Unpriced     int64    `json:"unpriced_tokens"`
}

type ProjectScanReport struct {
	ID          string                   `json:"id"`
	AgentID     string                   `json:"agent_id"`
	AgentName   string                   `json:"agent_name"`
	Kind        string                   `json:"kind"`
	Status      string                   `json:"status"`
	Projects    []ProjectScanObservation `json:"projects"`
	Error       string                   `json:"error"`
	StartedAt   time.Time                `json:"started_at"`
	CompletedAt time.Time                `json:"completed_at"`
}

func ValidateProjectScanConfig(in ProjectScanConfig) error {
	if strings.TrimSpace(in.Name) == "" || len(in.Name) > 120 ||
		(in.Kind != "tasks" && in.Kind != "spend" && in.Kind != "security") ||
		in.IntervalMinutes < 5 || in.IntervalMinutes > 10080 || in.LookbackHours < 1 || in.LookbackHours > 720 ||
		in.StaleHours < 1 || in.StaleHours > 168 || math.IsNaN(in.CostThresholdUSD) || math.IsInf(in.CostThresholdUSD, 0) ||
		in.CostThresholdUSD <= 0 || in.CostThresholdUSD > 100000 || len(in.ProjectIDs) < 1 || len(in.ProjectIDs) > 100 {
		return fmt.Errorf("%w: choose a watcher, 1–100 projects, a 5–10080 minute interval, and valid thresholds", ErrInvalid)
	}
	seen := map[string]bool{}
	for _, id := range in.ProjectIDs {
		if id == "" || len(id) > 128 || seen[id] {
			return fmt.Errorf("%w: project IDs must be distinct and nonempty", ErrInvalid)
		}
		seen[id] = true
	}
	return nil
}

func (s *Store) ProjectScanAgents(ctx context.Context) ([]ProjectScanAgent, error) {
	agents := []ProjectScanAgent{}
	err := s.tx(ctx, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT a.id,a.name,a.kind,a.enabled,a.interval_minutes,a.lookback_hours,a.stale_hours,a.cost_threshold_usd::float8,
		 a.next_scan_at,a.requested_at,a.lease_until,a.last_scanned_at,a.last_error,
		 CASE WHEN a.lease_until>now() THEN 'running' WHEN a.scan_id IS NOT NULL THEN 'recovering'
		 WHEN a.requested_at IS NOT NULL OR (a.enabled AND a.next_scan_at<=now()) THEN 'queued' WHEN a.enabled THEN 'scheduled' ELSE 'paused' END,
		 ARRAY(SELECT t.project_id FROM project_scan_targets t WHERE t.agent_id=a.id AND t.enabled ORDER BY t.project_id)
		 FROM project_scan_agents a WHERE a.retired_at IS NULL ORDER BY a.created_at`)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var a ProjectScanAgent
			if err := rows.Scan(&a.ID, &a.Name, &a.Kind, &a.Enabled, &a.IntervalMinutes, &a.LookbackHours, &a.StaleHours, &a.CostThresholdUSD,
				&a.NextScanAt, &a.RequestedAt, &a.LeaseUntil, &a.LastScannedAt, &a.LastError, &a.Status, &a.ProjectIDs); err != nil {
				return err
			}
			agents = append(agents, a)
		}
		return rows.Err()
	})
	return agents, normalize(err)
}

func (s *Store) SaveProjectScanAgent(ctx context.Context, id string, in ProjectScanConfig) (string, error) {
	if err := ValidateProjectScanConfig(in); err != nil {
		return "", err
	}
	in.Name = strings.TrimSpace(in.Name)
	creating := id == ""
	if creating {
		id = ID()
	}
	err := s.tx(ctx, func(tx pgx.Tx) error {
		// Serialize per-organization creation and cap recurring background work.
		if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1,0))", "project_scans/"+OrganizationID(ctx)); err != nil {
			return err
		}
		var count int
		if err := tx.QueryRow(ctx, "SELECT count(*) FROM projects WHERE id=ANY($1)", in.ProjectIDs).Scan(&count); err != nil {
			return err
		}
		if count != len(in.ProjectIDs) {
			return ErrNotFound
		}
		if creating {
			if err := tx.QueryRow(ctx, "SELECT count(*) FROM project_scan_agents WHERE retired_at IS NULL").Scan(&count); err != nil {
				return err
			}
			if count >= 20 {
				return fmt.Errorf("%w: at most 20 scan agents per organization", ErrConflict)
			}
			_, err := tx.Exec(ctx, `INSERT INTO project_scan_agents(id,name,kind,enabled,interval_minutes,lookback_hours,stale_hours,cost_threshold_usd,created_by,updated_by)
			 VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$9)`, id, in.Name, in.Kind, in.Enabled, in.IntervalMinutes, in.LookbackHours, in.StaleHours, in.CostThresholdUSD, auditActor(ctx, "user"))
			if err != nil {
				return err
			}
		} else {
			result, err := tx.Exec(ctx, `UPDATE project_scan_agents SET name=$2,kind=$3,enabled=$4,interval_minutes=$5,lookback_hours=$6,stale_hours=$7,
			 cost_threshold_usd=$8,updated_by=$9,updated_at=now(),next_scan_at=LEAST(next_scan_at,now()+make_interval(mins=>$5)) WHERE id=$1 AND retired_at IS NULL`,
				id, in.Name, in.Kind, in.Enabled, in.IntervalMinutes, in.LookbackHours, in.StaleHours, in.CostThresholdUSD, auditActor(ctx, "user"))
			if err != nil {
				return err
			}
			if result.RowsAffected() == 0 {
				return ErrNotFound
			}
		}
		if _, err := tx.Exec(ctx, "UPDATE project_scan_targets SET enabled=false WHERE agent_id=$1", id); err != nil {
			return err
		}
		for _, projectID := range in.ProjectIDs {
			if _, err := tx.Exec(ctx, `INSERT INTO project_scan_targets(agent_id,project_id) VALUES($1,$2)
			 ON CONFLICT(organization_id,agent_id,project_id) DO UPDATE SET enabled=true`, id, projectID); err != nil {
				return err
			}
		}
		return event(ctx, tx, "", "user", "project_scan.configured", id, in)
	})
	return id, normalize(err)
}

func (s *Store) RetireProjectScanAgent(ctx context.Context, id string) error {
	return normalize(s.tx(ctx, func(tx pgx.Tx) error {
		result, err := tx.Exec(ctx, `UPDATE project_scan_agents SET retired_at=now(),enabled=false,requested_at=NULL,lease_token=NULL,lease_until=NULL,
		 updated_by=$2,updated_at=now() WHERE id=$1 AND retired_at IS NULL`, id, auditActor(ctx, "user"))
		if err != nil {
			return err
		}
		if result.RowsAffected() == 0 {
			return ErrNotFound
		}
		return event(ctx, tx, "", "user", "project_scan.removed", id, map[string]string{"history": "retained"})
	}))
}

func (s *Store) RequestProjectScan(ctx context.Context, id string) error {
	return normalize(s.tx(ctx, func(tx pgx.Tx) error {
		// Repeated requests coalesce, including while a scan is already running.
		var requested *time.Time
		var scanID *string
		if err := tx.QueryRow(ctx, "SELECT requested_at,scan_id FROM project_scan_agents WHERE id=$1 AND retired_at IS NULL FOR UPDATE", id).Scan(&requested, &scanID); err != nil {
			return err
		}
		if requested != nil || scanID != nil {
			return nil
		}
		if _, err := tx.Exec(ctx, "UPDATE project_scan_agents SET requested_at=now() WHERE id=$1", id); err != nil {
			return err
		}
		return event(ctx, tx, "", "user", "project_scan.requested", id, map[string]string{"mode": "manual"})
	}))
}

func (s *Store) ClaimProjectScan(ctx context.Context) (*ProjectScanClaim, error) {
	var claim *ProjectScanClaim
	err := s.tx(ctx, func(tx pgx.Tx) error {
		var id string
		var frozen []byte
		var scanID *string
		var started *time.Time
		err := tx.QueryRow(ctx, `SELECT id,scan_id,scan_started_at,frozen_config FROM project_scan_agents
		 WHERE retired_at IS NULL AND (lease_until IS NULL OR lease_until<now())
		 AND (scan_id IS NOT NULL OR requested_at IS NOT NULL OR (enabled AND next_scan_at<=now()))
		 ORDER BY COALESCE(requested_at,next_scan_at) LIMIT 1 FOR UPDATE SKIP LOCKED`).Scan(&id, &scanID, &started, &frozen)
		if err == pgx.ErrNoRows {
			return nil
		}
		if err != nil {
			return err
		}
		var config ProjectScanConfig
		if scanID == nil {
			if err := tx.QueryRow(ctx, `SELECT name,kind,enabled,interval_minutes,lookback_hours,stale_hours,cost_threshold_usd::float8,
			 ARRAY(SELECT project_id FROM project_scan_targets WHERE agent_id=$1 AND enabled ORDER BY project_id)
			 FROM project_scan_agents WHERE id=$1`, id).Scan(&config.Name, &config.Kind, &config.Enabled, &config.IntervalMinutes, &config.LookbackHours, &config.StaleHours, &config.CostThresholdUSD, &config.ProjectIDs); err != nil {
				return err
			}
			frozen, _ = json.Marshal(config)
		} else if err := json.Unmarshal(frozen, &config); err != nil {
			return err
		}
		claim = &ProjectScanClaim{ProjectScanConfig: config, AgentID: id, LeaseToken: ID()}
		newID := ID()
		if err := tx.QueryRow(ctx, `UPDATE project_scan_agents SET scan_id=COALESCE(scan_id,$2),scan_started_at=COALESCE(scan_started_at,now()),
		 frozen_config=$3,lease_token=$4,lease_until=now()+interval '90 seconds' WHERE id=$1 RETURNING scan_id,scan_started_at`, id, newID, frozen, claim.LeaseToken).Scan(&claim.ScanID, &claim.StartedAt); err != nil {
			return err
		}
		if scanID == nil {
			return event(ctx, tx, "", "project_scanner", "project_scan.started", claim.ScanID, map[string]string{"agent_id": id})
		}
		return nil
	})
	return claim, normalize(err)
}

func (s *Store) FinishProjectScan(ctx context.Context, c ProjectScanClaim, projects []ProjectScanObservation, scanError string) error {
	if projects == nil {
		projects = []ProjectScanObservation{}
	}
	status := "healthy"
	for _, p := range projects {
		if p.Status != "healthy" {
			status = "attention"
		}
	}
	if scanError != "" {
		status = "failed"
	}
	body, err := json.Marshal(projects)
	if err != nil {
		return err
	}
	return normalize(s.tx(ctx, func(tx pgx.Tx) error {
		var frozen []byte
		var started time.Time
		err := tx.QueryRow(ctx, `SELECT frozen_config,scan_started_at FROM project_scan_agents WHERE id=$1 AND scan_id=$2 AND lease_token=$3 AND lease_until>now() AND retired_at IS NULL FOR UPDATE`, c.AgentID, c.ScanID, c.LeaseToken).Scan(&frozen, &started)
		if err == pgx.ErrNoRows {
			return nil
		}
		if err != nil {
			return err
		}
		var config ProjectScanConfig
		if err := json.Unmarshal(frozen, &config); err != nil {
			return err
		}
		selected := map[string]bool{}
		for _, id := range config.ProjectIDs {
			selected[id] = true
		}
		for _, project := range projects {
			if !selected[project.ProjectID] {
				return ErrInvalid
			}
			delete(selected, project.ProjectID)
		}
		if scanError == "" && len(selected) != 0 {
			return fmt.Errorf("%w: scan did not report every selected project", ErrInvalid)
		}
		if _, err := tx.Exec(ctx, `INSERT INTO project_scan_reports(id,agent_id,agent_name,kind,status,projects,error,started_at) VALUES($1,$2,$3,$4,$5,$6,$7,$8)`,
			c.ScanID, c.AgentID, config.Name, config.Kind, status, body, scanError, started); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE project_scan_agents SET scan_id=NULL,scan_started_at=NULL,frozen_config=NULL,lease_token=NULL,lease_until=NULL,requested_at=NULL,
		 last_scanned_at=now(),last_error=$2,next_scan_at=now()+make_interval(mins=>interval_minutes) WHERE id=$1`, c.AgentID, scanError); err != nil {
			return err
		}
		return event(ctx, tx, "", "project_scanner", "project_scan.completed", c.ScanID, map[string]string{"agent_id": c.AgentID, "status": status})
	}))
}

func (s *Store) ProjectScanReports(ctx context.Context, agentID string) ([]ProjectScanReport, error) {
	reports := []ProjectScanReport{}
	err := s.tx(ctx, func(tx pgx.Tx) error {
		if agentID != "" {
			var id string
			if err := tx.QueryRow(ctx, "SELECT id FROM project_scan_agents WHERE id=$1", agentID).Scan(&id); err != nil {
				return err
			}
		}
		rows, err := tx.Query(ctx, `SELECT id,agent_id,agent_name,kind,status,projects,error,started_at,completed_at FROM project_scan_reports WHERE ($1='' OR agent_id=$1) ORDER BY completed_at DESC LIMIT 50`, agentID)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var r ProjectScanReport
			var body []byte
			if err := rows.Scan(&r.ID, &r.AgentID, &r.AgentName, &r.Kind, &r.Status, &body, &r.Error, &r.StartedAt, &r.CompletedAt); err != nil {
				return err
			}
			if err := json.Unmarshal(body, &r.Projects); err != nil {
				return err
			}
			reports = append(reports, r)
		}
		return rows.Err()
	})
	return reports, normalize(err)
}
