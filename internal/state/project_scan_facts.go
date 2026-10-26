package state

import (
	"context"
	"fmt"
	"slices"

	"github.com/jackc/pgx/v5"
)

// ScanProject reads recorded signals only. It neither calls providers nor
// fetches websites, checks out repositories, or executes project code.
func (s *Store) ScanProject(ctx context.Context, c ProjectScanClaim, projectID string) (ProjectScanObservation, error) {
	if !slices.Contains(c.ProjectIDs, projectID) {
		return ProjectScanObservation{}, ErrNotFound
	}
	p := ProjectScanObservation{ProjectID: projectID, Status: "healthy", RecordIDs: []string{}}
	err := s.tx(ctx, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, "SELECT ref,title FROM projects WHERE id=$1", projectID).Scan(&p.Ref, &p.Title); err != nil {
			return err
		}
		switch c.Kind {
		case "tasks":
			return scanTaskFacts(ctx, tx, c, &p)
		case "spend":
			return scanSpendFacts(ctx, tx, c, &p)
		case "security":
			return scanSecurityFacts(ctx, tx, c, &p)
		default:
			return ErrInvalid
		}
	})
	return p, normalize(err)
}

func scanTaskFacts(ctx context.Context, tx pgx.Tx, c ProjectScanClaim, p *ProjectScanObservation) error {
	err := tx.QueryRow(ctx, `SELECT count(*) FILTER (WHERE status IN ('queued','running','waiting_provider','cancel_requested')),
	 count(*) FILTER (WHERE status='failed' AND updated_at >= $2::timestamptz-make_interval(hours=>$3)),
	 count(*) FILTER (WHERE status IN ('queued','running','waiting_provider','cancel_requested') AND updated_at < $2::timestamptz-make_interval(hours=>$4)),
	 ARRAY(SELECT id FROM runs WHERE project_id=$1 AND (status IN ('queued','running','waiting_provider','cancel_requested') OR (status='failed' AND updated_at >= $2::timestamptz-make_interval(hours=>$3))) ORDER BY updated_at DESC LIMIT 20)
	 FROM runs WHERE project_id=$1`, p.ProjectID, c.StartedAt, c.LookbackHours, c.StaleHours).Scan(&p.ActiveRuns, &p.FailedRuns, &p.StaleRuns, &p.RecordIDs)
	if err != nil {
		return err
	}
	if err := tx.QueryRow(ctx, "SELECT count(*) FROM work_items WHERE project_id=$1 AND run_id IS NULL", p.ProjectID).Scan(&p.PlannedTasks); err != nil {
		return err
	}
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM approvals a WHERE a.status='pending' AND
	 ((a.resource_type='project' AND a.resource_id=$1) OR
	 (a.resource_type='run' AND EXISTS(SELECT 1 FROM runs r WHERE r.id=a.resource_id AND r.project_id=$1)) OR
	 EXISTS(SELECT 1 FROM device_jobs d WHERE d.id=a.device_job_id AND d.project_id=$1))`, p.ProjectID).Scan(&p.Approvals); err != nil {
		return err
	}
	p.Summary = fmt.Sprintf("%d active runs; %d failed in %d hours; %d stale for %d hours; %d planned tasks; %d pending approvals.", p.ActiveRuns, p.FailedRuns, c.LookbackHours, p.StaleRuns, c.StaleHours, p.PlannedTasks, p.Approvals)
	if p.FailedRuns > 0 || p.StaleRuns > 0 || p.Approvals > 0 {
		p.Status = "attention"
	}
	return nil
}

func scanSpendFacts(ctx context.Context, tx pgx.Tx, c ProjectScanClaim, p *ProjectScanObservation) error {
	rows, err := tx.Query(ctx, `SELECT a.model_ref,COALESCE(sum(a.input_tokens),0)::bigint,COALESCE(sum(a.output_tokens),0)::bigint
	 FROM job_attempts a JOIN runs r ON r.id=a.run_id AND r.organization_id=a.organization_id
	 WHERE r.project_id=$1 AND a.created_at >= $2::timestamptz-make_interval(hours=>$3)
	 GROUP BY a.model_ref`, p.ProjectID, c.StartedAt, c.LookbackHours)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var ref string
		var input, output int64
		if err := rows.Scan(&ref, &input, &output); err != nil {
			return err
		}
		p.Tokens += input + output
		cost, priced := estimatedUsageCost(ref, input, output)
		if priced {
			p.CostUSD += cost
		} else {
			p.Unpriced += input + output
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	p.Summary = fmt.Sprintf("%d saved tokens; estimated $%.4f in %d hours; alert threshold $%.2f; %d tokens without pricing.", p.Tokens, p.CostUSD, c.LookbackHours, c.CostThresholdUSD, p.Unpriced)
	if p.CostUSD >= c.CostThresholdUSD || p.Unpriced > 0 {
		p.Status = "attention"
	}
	return nil
}

func scanSecurityFacts(ctx context.Context, tx pgx.Tx, c ProjectScanClaim, p *ProjectScanObservation) error {
	err := tx.QueryRow(ctx, `WITH relevant AS (SELECT f.* FROM security_findings f WHERE status<>'resolved' AND
	 ((subject_type='project' AND subject_id=$1) OR EXISTS(SELECT 1 FROM runs r WHERE r.project_id=$1 AND (r.id=f.run_id OR (f.subject_type='run' AND f.subject_id=r.id)))
	 OR EXISTS(SELECT 1 FROM jobs j WHERE j.project_id=$1 AND f.subject_type='job' AND f.subject_id=j.id)))
	 SELECT count(*),count(*) FILTER (WHERE severity IN ('high','critical')),
	 ARRAY(SELECT id FROM relevant ORDER BY last_seen DESC LIMIT 20) FROM relevant`, p.ProjectID).Scan(&p.Findings, &p.Severe, &p.RecordIDs)
	if err != nil {
		return err
	}
	p.Summary = fmt.Sprintf("%d recorded open project findings; %d high or critical. Organization-wide and unlinked findings remain in Security Center.", p.Findings, p.Severe)
	if p.Findings > 0 {
		p.Status = "attention"
	}
	return nil
}
