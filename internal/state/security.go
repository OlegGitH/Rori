package state

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// Finding is one detection by the sentinel or the runtime.
type Finding struct {
	ID          string          `json:"id"`
	Ref         string          `json:"ref"`
	Kind        string          `json:"kind"`
	Rule        string          `json:"rule"`
	Severity    string          `json:"severity"`
	Title       string          `json:"title"`
	Detail      string          `json:"detail"`
	SubjectType string          `json:"subject_type"`
	SubjectID   string          `json:"subject_id"`
	RunID       *string         `json:"run_id"`
	Evidence    json.RawMessage `json:"evidence"`
	Status      string          `json:"status"`
	Occurrences int             `json:"occurrences"`
	IncidentID  *string         `json:"incident_id"`
	FirstSeen   time.Time       `json:"first_seen"`
	LastSeen    time.Time       `json:"last_seen"`
}

// FindingInput describes a detection. Fingerprint identifies one occurrence:
// recording the same fingerprint again only refreshes last_seen.
type FindingInput struct {
	Kind, Rule, Severity, Title, Detail string
	SubjectType, SubjectID, RunID       string
	Evidence                            any
	Fingerprint                         string
}

var validSeverity = map[string]bool{"low": true, "medium": true, "high": true, "critical": true}

const findingColumns = "id,ref,kind,rule,severity,title,detail,subject_type,subject_id,run_id,evidence,status,occurrences,incident_id,first_seen,last_seen"

func scanFinding(row pgx.Row) (Finding, error) {
	var f Finding
	err := row.Scan(&f.ID, &f.Ref, &f.Kind, &f.Rule, &f.Severity, &f.Title, &f.Detail, &f.SubjectType, &f.SubjectID, &f.RunID, &f.Evidence, &f.Status, &f.Occurrences, &f.IncidentID, &f.FirstSeen, &f.LastSeen)
	return f, err
}

// RecordFinding stores a detection once per fingerprint and reports whether
// it was new.
func (s *Store) RecordFinding(ctx context.Context, in FindingInput) (bool, error) {
	if !validSeverity[in.Severity] || in.Fingerprint == "" || strings.TrimSpace(in.Title) == "" {
		return false, ErrInvalid
	}
	if len(in.Detail) > 4000 {
		in.Detail = in.Detail[:4000]
	}
	created := false
	err := s.tx(ctx, func(tx pgx.Tx) error {
		id := ID()
		tag, err := tx.Exec(ctx, `INSERT INTO security_findings(id,kind,rule,severity,title,detail,subject_type,subject_id,run_id,evidence,fingerprint)
		 VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11) ON CONFLICT (organization_id,fingerprint) DO UPDATE SET last_seen=now(),occurrences=security_findings.occurrences+1`,
			id, in.Kind, in.Rule, in.Severity, in.Title, in.Detail, in.SubjectType, in.SubjectID, nullable(in.RunID), jsonBytes(in.Evidence), in.Fingerprint)
		if err != nil {
			return err
		}
		var exists bool
		if err = tx.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM security_findings WHERE id=$1)", id).Scan(&exists); err != nil {
			return err
		}
		if !exists || tag.RowsAffected() == 0 {
			return nil
		}
		created = true
		return event(ctx, tx, "", "worker", "security.finding", id, map[string]any{"kind": in.Kind, "rule": in.Rule, "severity": in.Severity, "title": in.Title})
	})
	return created, normalize(err)
}

type FindingFilter struct {
	Kinds  []string
	Status string
	Limit  int
}

func (s *Store) Findings(ctx context.Context, filter FindingFilter) ([]Finding, error) {
	if filter.Limit <= 0 || filter.Limit > 500 {
		filter.Limit = 200
	}
	findings := []Finding{}
	err := s.tx(ctx, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT `+findingColumns+` FROM security_findings
			 WHERE organization_id=jarvis_current_organization() AND (COALESCE(cardinality($1::text[]),0)=0 OR kind=ANY($1)) AND ($2='' OR status=$2)
		 ORDER BY CASE status WHEN 'open' THEN 0 WHEN 'acknowledged' THEN 1 ELSE 2 END,
		  CASE severity WHEN 'critical' THEN 0 WHEN 'high' THEN 1 WHEN 'medium' THEN 2 ELSE 3 END, last_seen DESC LIMIT $3`, filter.Kinds, filter.Status, filter.Limit)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			f, err := scanFinding(rows)
			if err != nil {
				return err
			}
			findings = append(findings, f)
		}
		return rows.Err()
	})
	return findings, normalize(err)
}

func (s *Store) UpdateFindingStatus(ctx context.Context, id, status string) (Finding, error) {
	if status != "open" && status != "acknowledged" && status != "resolved" {
		return Finding{}, ErrInvalid
	}
	var f Finding
	err := s.tx(ctx, func(tx pgx.Tx) error {
		var err error
		if f, err = scanFinding(tx.QueryRow(ctx, "UPDATE security_findings SET status=$2,updated_at=now() WHERE organization_id=jarvis_current_organization() AND (id=$1 OR ref=$1) RETURNING "+findingColumns, id, status)); err != nil {
			return err
		}
		return event(ctx, tx, "", "user", "security.finding_"+status, f.ID, map[string]string{})
	})
	return f, normalize(err)
}

// Incident groups findings and containment actions under one investigation.
type Incident struct {
	ID          string       `json:"id"`
	Ref         string       `json:"ref"`
	Title       string       `json:"title"`
	Severity    string       `json:"severity"`
	Status      string       `json:"status"`
	Summary     string       `json:"summary"`
	OpenedBy    string       `json:"opened_by"`
	CreatedAt   time.Time    `json:"created_at"`
	UpdatedAt   time.Time    `json:"updated_at"`
	ResolvedAt  *time.Time   `json:"resolved_at"`
	Findings    []Finding    `json:"findings,omitempty"`
	Quarantines []Quarantine `json:"quarantines,omitempty"`
	Timeline    []Event      `json:"timeline,omitempty"`
}

const incidentColumns = "id,ref,title,severity,status,summary,opened_by,created_at,updated_at,resolved_at"

func scanIncident(row pgx.Row) (Incident, error) {
	var i Incident
	err := row.Scan(&i.ID, &i.Ref, &i.Title, &i.Severity, &i.Status, &i.Summary, &i.OpenedBy, &i.CreatedAt, &i.UpdatedAt, &i.ResolvedAt)
	return i, err
}

func (s *Store) OpenIncident(ctx context.Context, title, severity, summary string, findingIDs []string) (Incident, error) {
	if strings.TrimSpace(title) == "" || len(title) > 200 || !validSeverity[severity] || len(summary) > 8000 || len(findingIDs) > 100 {
		return Incident{}, ErrInvalid
	}
	id := ID()
	err := s.tx(ctx, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "INSERT INTO incidents(id,title,severity,summary,opened_by) VALUES($1,$2,$3,$4,$5)", id, strings.TrimSpace(title), severity, summary, auditActor(ctx, "user")); err != nil {
			return err
		}
		if len(findingIDs) > 0 {
			if _, err := tx.Exec(ctx, "UPDATE security_findings SET incident_id=$1,status=CASE WHEN status='open' THEN 'acknowledged' ELSE status END,updated_at=now() WHERE organization_id=jarvis_current_organization() AND (id=ANY($2) OR ref=ANY($2))", id, findingIDs); err != nil {
				return err
			}
		}
		return event(ctx, tx, "", "user", "incident.opened", id, map[string]any{"severity": severity, "findings": len(findingIDs)})
	})
	if err != nil {
		return Incident{}, normalize(err)
	}
	return s.Incident(ctx, id)
}

func (s *Store) Incidents(ctx context.Context) ([]Incident, error) {
	incidents := []Incident{}
	err := s.tx(ctx, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, "SELECT "+incidentColumns+" FROM incidents WHERE organization_id=jarvis_current_organization() ORDER BY status='resolved', created_at DESC LIMIT 200")
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			i, err := scanIncident(rows)
			if err != nil {
				return err
			}
			incidents = append(incidents, i)
		}
		return rows.Err()
	})
	return incidents, normalize(err)
}

// Incident returns an incident with its findings, quarantines, and the audit
// events of all of them as a timeline.
func (s *Store) Incident(ctx context.Context, id string) (Incident, error) {
	var incident Incident
	err := s.tx(ctx, func(tx pgx.Tx) error {
		var err error
		if incident, err = scanIncident(tx.QueryRow(ctx, "SELECT "+incidentColumns+" FROM incidents WHERE organization_id=jarvis_current_organization() AND (id=$1 OR ref=$1)", id)); err != nil {
			return err
		}
		records := []string{incident.ID}
		rows, err := tx.Query(ctx, "SELECT "+findingColumns+" FROM security_findings WHERE organization_id=jarvis_current_organization() AND incident_id=$1 ORDER BY first_seen", incident.ID)
		if err != nil {
			return err
		}
		for rows.Next() {
			f, err := scanFinding(rows)
			if err != nil {
				rows.Close()
				return err
			}
			incident.Findings = append(incident.Findings, f)
			records = append(records, f.ID)
		}
		rows.Close()
		if incident.Quarantines, err = quarantinesTx(ctx, tx, incident.ID); err != nil {
			return err
		}
		for _, q := range incident.Quarantines {
			records = append(records, q.ID)
		}
		rows, err = tx.Query(ctx, "SELECT id,run_id,seq,actor,type,record_id,outcome,data,created_at FROM events WHERE organization_id=jarvis_current_organization() AND record_id=ANY($1) ORDER BY id LIMIT 500", records)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var e Event
			if err = rows.Scan(&e.ID, &e.RunID, &e.Seq, &e.Actor, &e.Type, &e.RecordID, &e.Outcome, &e.Data, &e.CreatedAt); err != nil {
				return err
			}
			incident.Timeline = append(incident.Timeline, e)
		}
		return rows.Err()
	})
	return incident, normalize(err)
}

func (s *Store) UpdateIncident(ctx context.Context, id, status, summary string) (Incident, error) {
	switch status {
	case "open", "investigating", "contained", "resolved":
	default:
		return Incident{}, ErrInvalid
	}
	var canonical string
	err := s.tx(ctx, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `UPDATE incidents SET status=$2,summary=CASE WHEN $3='' THEN summary ELSE $3 END,updated_at=now(),
		 resolved_at=CASE WHEN $2='resolved' THEN now() ELSE NULL END WHERE organization_id=jarvis_current_organization() AND (id=$1 OR ref=$1) RETURNING id`, id, status, summary).Scan(&canonical); err != nil {
			return err
		}
		if status == "resolved" {
			if _, err := tx.Exec(ctx, "UPDATE security_findings SET status='resolved',updated_at=now() WHERE organization_id=jarvis_current_organization() AND incident_id=$1", canonical); err != nil {
				return err
			}
		}
		return event(ctx, tx, "", "user", "incident."+status, canonical, map[string]string{})
	})
	if err != nil {
		return Incident{}, normalize(err)
	}
	return s.Incident(ctx, canonical)
}

// Quarantine is a containment action and how to undo it.
type Quarantine struct {
	ID            string     `json:"id"`
	Ref           string     `json:"ref"`
	SubjectType   string     `json:"subject_type"`
	SubjectID     string     `json:"subject_id"`
	Reason        string     `json:"reason"`
	PreviousState string     `json:"previous_state"`
	Reversible    bool       `json:"reversible"`
	Status        string     `json:"status"`
	IncidentID    *string    `json:"incident_id"`
	AppliedBy     string     `json:"applied_by"`
	ReleasedBy    *string    `json:"released_by"`
	CreatedAt     time.Time  `json:"created_at"`
	ReleasedAt    *time.Time `json:"released_at"`
}

const quarantineColumns = "id,ref,subject_type,subject_id,reason,previous_state,reversible,status,incident_id,applied_by,released_by,created_at,released_at"

func quarantinesTx(ctx context.Context, tx pgx.Tx, incidentID string) ([]Quarantine, error) {
	rows, err := tx.Query(ctx, "SELECT "+quarantineColumns+" FROM quarantines WHERE organization_id=jarvis_current_organization() AND ($1='' OR incident_id=$1) ORDER BY status='released', created_at DESC LIMIT 300", incidentID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := []Quarantine{}
	for rows.Next() {
		var q Quarantine
		if err = rows.Scan(&q.ID, &q.Ref, &q.SubjectType, &q.SubjectID, &q.Reason, &q.PreviousState, &q.Reversible, &q.Status, &q.IncidentID, &q.AppliedBy, &q.ReleasedBy, &q.CreatedAt, &q.ReleasedAt); err != nil {
			return nil, err
		}
		result = append(result, q)
	}
	return result, rows.Err()
}

func (s *Store) Quarantines(ctx context.Context) ([]Quarantine, error) {
	var result []Quarantine
	err := s.tx(ctx, func(tx pgx.Tx) error {
		var err error
		result, err = quarantinesTx(ctx, tx, "")
		return err
	})
	return result, normalize(err)
}

// Quarantine contains a subject with the enforcement that already exists for
// it: a suspended device, a disabled model route, tool, or MCP server, a
// canceled run, or a revoked token. The last two cannot be undone.
func (s *Store) Quarantine(ctx context.Context, subjectType, subjectID, reason, incidentID string) (Quarantine, error) {
	reason = strings.TrimSpace(reason)
	if subjectID == "" || reason == "" || len(reason) > 2000 {
		return Quarantine{}, ErrInvalid
	}
	id := ID()
	err := s.tx(ctx, func(tx pgx.Tx) error {
		previous, reversible := "", true
		switch subjectType {
		case "device":
			if err := tx.QueryRow(ctx, "SELECT id,status FROM devices WHERE organization_id=jarvis_current_organization() AND (id=$1 OR ref=$1) FOR UPDATE", subjectID).Scan(&subjectID, &previous); err != nil {
				return err
			}
			if previous == "revoked" {
				return fmt.Errorf("%w: device is already revoked", ErrConflict)
			}
			if _, err := tx.Exec(ctx, "UPDATE devices SET status='suspended',updated_at=now() WHERE organization_id=jarvis_current_organization() AND id=$1", subjectID); err != nil {
				return err
			}
		case "model":
			reference, err := ensureProfile(ctx, tx, subjectID)
			if err != nil {
				return err
			}
			subjectID = reference
			if err = tx.QueryRow(ctx, "SELECT mode FROM model_profiles WHERE organization_id=jarvis_current_organization() AND reference=$1 FOR UPDATE", subjectID).Scan(&previous); err != nil {
				return err
			}
			if _, err = tx.Exec(ctx, "UPDATE model_profiles SET mode='disabled',updated_at=now() WHERE organization_id=jarvis_current_organization() AND reference=$1", subjectID); err != nil {
				return err
			}
		case "tool":
			err := tx.QueryRow(ctx, "SELECT mode FROM tool_policies WHERE organization_id=jarvis_current_organization() AND tool=$1 FOR UPDATE", subjectID).Scan(&previous)
			if errors.Is(err, pgx.ErrNoRows) {
				previous = "auto"
				// A pinned MCP tool without a policy waits for approval. A
				// release must not leave it running without one.
				if strings.HasPrefix(subjectID, "mcp:") {
					previous = "approval"
				}
			} else if err != nil {
				return err
			}
			if _, err = tx.Exec(ctx, `INSERT INTO tool_policies(tool,mode,note,updated_by) VALUES($1,'disabled','quarantined',$2)
			 ON CONFLICT (organization_id,tool) DO UPDATE SET mode='disabled',note='quarantined',updated_by=$2,updated_at=now()`, subjectID, auditActor(ctx, "user")); err != nil {
				return err
			}
		case "mcp_server":
			if err := tx.QueryRow(ctx, "SELECT id,status FROM mcp_servers WHERE organization_id=jarvis_current_organization() AND id=$1 FOR UPDATE", subjectID).Scan(&subjectID, &previous); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, "UPDATE mcp_servers SET status='disabled',updated_at=now() WHERE organization_id=jarvis_current_organization() AND id=$1", subjectID); err != nil {
				return err
			}
		case "run":
			reversible = false
			if err := tx.QueryRow(ctx, "SELECT id,status FROM runs WHERE organization_id=jarvis_current_organization() AND id=$1 FOR UPDATE", subjectID).Scan(&subjectID, &previous); err != nil {
				return err
			}
			if err := cancelRunTx(ctx, tx, subjectID); err != nil {
				return err
			}
		case "token":
			reversible = false
			tag, err := tx.Exec(ctx, "UPDATE user_tokens SET revoked_at=COALESCE(revoked_at,now()) WHERE organization_id=jarvis_current_organization() AND id=$1", subjectID)
			if err != nil {
				return err
			}
			if tag.RowsAffected() == 0 {
				return ErrNotFound
			}
			previous = "active"
		default:
			return fmt.Errorf("%w: unsupported quarantine subject %q", ErrInvalid, subjectType)
		}
		if _, err := tx.Exec(ctx, `INSERT INTO quarantines(id,subject_type,subject_id,reason,previous_state,reversible,incident_id,applied_by)
		 VALUES($1,$2,$3,$4,$5,$6,$7,$8)`, id, subjectType, subjectID, reason, previous, reversible, nullable(incidentID), auditActor(ctx, "user")); err != nil {
			return err
		}
		return event(ctx, tx, "", "user", "quarantine.applied", id, map[string]any{"subject_type": subjectType, "subject_id": subjectID, "reason": reason})
	})
	if err != nil {
		return Quarantine{}, normalize(err)
	}
	return s.quarantine(ctx, id)
}

func (s *Store) quarantine(ctx context.Context, id string) (Quarantine, error) {
	all, err := s.Quarantines(ctx)
	if err != nil {
		return Quarantine{}, err
	}
	for _, q := range all {
		if q.ID == id || q.Ref == id {
			return q, nil
		}
	}
	return Quarantine{}, ErrNotFound
}

// ReleaseQuarantine restores the state recorded when the subject was
// contained. Irreversible actions cannot be released.
func (s *Store) ReleaseQuarantine(ctx context.Context, id string) (Quarantine, error) {
	err := s.tx(ctx, func(tx pgx.Tx) error {
		var q Quarantine
		if err := tx.QueryRow(ctx, "SELECT id,subject_type,subject_id,previous_state,reversible,status FROM quarantines WHERE organization_id=jarvis_current_organization() AND (id=$1 OR ref=$1) FOR UPDATE", id).
			Scan(&q.ID, &q.SubjectType, &q.SubjectID, &q.PreviousState, &q.Reversible, &q.Status); err != nil {
			return err
		}
		if q.Status == "released" {
			return nil
		}
		if !q.Reversible {
			return fmt.Errorf("%w: this containment cannot be undone", ErrConflict)
		}
		var err error
		switch q.SubjectType {
		case "device":
			_, err = tx.Exec(ctx, "UPDATE devices SET status=$2,updated_at=now() WHERE organization_id=jarvis_current_organization() AND id=$1 AND status='suspended'", q.SubjectID, q.PreviousState)
		case "model":
			_, err = tx.Exec(ctx, "UPDATE model_profiles SET mode=$2,updated_at=now() WHERE organization_id=jarvis_current_organization() AND reference=$1", q.SubjectID, q.PreviousState)
		case "tool":
			// A policy an administrator set after the quarantine stays.
			_, err = tx.Exec(ctx, "UPDATE tool_policies SET mode=$2,note='',updated_at=now() WHERE organization_id=jarvis_current_organization() AND tool=$1 AND mode='disabled' AND note='quarantined'", q.SubjectID, q.PreviousState)
		case "mcp_server":
			_, err = tx.Exec(ctx, "UPDATE mcp_servers SET status=$2,updated_at=now() WHERE organization_id=jarvis_current_organization() AND id=$1", q.SubjectID, q.PreviousState)
		}
		if err != nil {
			return err
		}
		if _, err = tx.Exec(ctx, "UPDATE quarantines SET status='released',released_by=$2,released_at=now() WHERE organization_id=jarvis_current_organization() AND id=$1", q.ID, auditActor(ctx, "user")); err != nil {
			return err
		}
		id = q.ID
		return event(ctx, tx, "", "user", "quarantine.released", q.ID, map[string]any{"subject_type": q.SubjectType, "subject_id": q.SubjectID})
	})
	if err != nil {
		return Quarantine{}, normalize(err)
	}
	return s.quarantine(ctx, id)
}
