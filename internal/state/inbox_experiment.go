package state

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/jackc/pgx/v5"
	"strings"
	"time"
)

type InboxExperiment struct {
	ID                  string                  `json:"id"`
	ProjectID           string                  `json:"project_id"`
	IncomeProjectID     string                  `json:"income_project_id"`
	Title               string                  `json:"title"`
	Offer               string                  `json:"offer"`
	PlannedHoursLow     int                     `json:"planned_hours_low"`
	PlannedHoursHigh    int                     `json:"planned_hours_high"`
	InterviewTarget     int                     `json:"interview_target"`
	TesterTarget        int                     `json:"tester_target"`
	PayingTarget        int                     `json:"paying_target"`
	Problem             string                  `json:"chosen_problem"`
	StartedAt           *time.Time              `json:"started_at"`
	CreatedBy           string                  `json:"created_by"`
	Records             []InboxExperimentRecord `json:"records"`
	Participants        []InboxParticipant      `json:"participants"`
	InterviewCount      int                     `json:"interview_count"`
	ReturningTesters    int                     `json:"returning_testers"`
	WeeksComplete       int                     `json:"weeks_complete"`
	ExpenseMinor        int64                   `json:"recorded_expense_minor"`
	RecordedMinutes     int                     `json:"recorded_minutes"`
	EffortEntries       int                     `json:"effort_entries"`
	ExpenseEntries      int                     `json:"expense_entries"`
	StarsEligible       bool                    `json:"stars_eligible"`
	PaymentStatus       string                  `json:"payment_status"`
	VerifiedPayingUsers int                     `json:"verified_paying_users"`
	Status              string                  `json:"status"`
}
type InboxExperimentRecord struct {
	ID          string          `json:"id"`
	Kind        string          `json:"kind"`
	Alias       string          `json:"participant_alias"`
	Content     json.RawMessage `json:"content"`
	AmountMinor *int64          `json:"amount_minor"`
	Minutes     *int            `json:"minutes"`
	CreatedBy   string          `json:"created_by"`
	CreatedAt   time.Time       `json:"created_at"`
}
type InboxParticipant struct {
	ID     string `json:"id"`
	UserID string `json:"user_id"`
	Alias  string `json:"alias"`
	Week1  bool   `json:"week_1_active"`
	Week2  bool   `json:"week_2_active"`
}
type InboxExperimentInput struct {
	IncomeProjectID string `json:"income_project_id"`
}

const inboxExperimentColumns = "id,project_id,income_project_id,title,offer,planned_hours_low,planned_hours_high,interview_target,tester_target,paying_target,chosen_problem,started_at,created_by"

func scanInboxExperiment(row pgx.Row) (InboxExperiment, error) {
	var out InboxExperiment
	e := row.Scan(&out.ID, &out.ProjectID, &out.IncomeProjectID, &out.Title, &out.Offer, &out.PlannedHoursLow, &out.PlannedHoursHigh, &out.InterviewTarget, &out.TesterTarget, &out.PayingTarget, &out.Problem, &out.StartedAt, &out.CreatedBy)
	return out, e
}
func (s *Store) EnsureInboxExperiment(ctx context.Context, project string, in InboxExperimentInput) (InboxExperiment, error) {
	if in.IncomeProjectID == "" || in.IncomeProjectID == project {
		return InboxExperiment{}, ErrInvalid
	}
	e := s.tx(ctx, func(tx pgx.Tx) error {
		if _, e := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1,24))", OrganizationID(ctx)+project); e != nil {
			return e
		}
		for _, id := range []string{project, in.IncomeProjectID} {
			var found string
			if e := tx.QueryRow(ctx, "SELECT id FROM projects WHERE id=$1 AND status<>'archived'", id).Scan(&found); e != nil {
				return e
			}
		}
		var income string
		e := tx.QueryRow(ctx, "SELECT income_project_id FROM inbox_experiments WHERE project_id=$1", project).Scan(&income)
		if e == nil {
			if income != in.IncomeProjectID {
				return ErrConflict
			}
			return nil
		}
		if e != pgx.ErrNoRows {
			return e
		}
		id := ID()
		if _, e = tx.Exec(ctx, "INSERT INTO inbox_experiments(id,project_id,income_project_id,title,offer,created_by) VALUES($1,$2,$3,$4,$5,$6) ON CONFLICT(organization_id,project_id) DO NOTHING", id, project, in.IncomeProjectID, "Telegram Inbox · save, find and export", "Forward a useful message, find it later with its source and history, and export it into your work.", actorUserID(ctx)); e != nil {
			return e
		}
		return event(ctx, tx, "", "user", "income.experiment.created", id, map[string]string{"project_id": project, "income_project_id": in.IncomeProjectID})
	})
	if e != nil {
		return InboxExperiment{}, e
	}
	return s.InboxExperiment(ctx, project)
}
func (s *Store) InboxExperiment(ctx context.Context, project string) (InboxExperiment, error) {
	var out InboxExperiment
	e := s.tx(ctx, func(tx pgx.Tx) error {
		var e error
		out, e = scanInboxExperiment(tx.QueryRow(ctx, "SELECT "+inboxExperimentColumns+" FROM inbox_experiments WHERE project_id=$1", project))
		if e != nil {
			return e
		}
		out.Records = []InboxExperimentRecord{}
		out.Participants = []InboxParticipant{}
		rows, e := tx.Query(ctx, "SELECT id,kind,participant_alias,content,amount_minor,minutes,created_by,created_at FROM inbox_experiment_records WHERE experiment_id=$1 ORDER BY created_at DESC,id DESC LIMIT 100", out.ID)
		if e != nil {
			return e
		}
		for rows.Next() {
			var record InboxExperimentRecord
			if e = rows.Scan(&record.ID, &record.Kind, &record.Alias, &record.Content, &record.AmountMinor, &record.Minutes, &record.CreatedBy, &record.CreatedAt); e != nil {
				rows.Close()
				return e
			}
			out.Records = append(out.Records, record)
		}
		e = rows.Err()
		rows.Close()
		if e != nil {
			return e
		}
		if e = tx.QueryRow(ctx, "SELECT count(DISTINCT participant_alias) FILTER(WHERE kind='interview'),COALESCE(sum(amount_minor) FILTER(WHERE kind='expense'),0),COALESCE(sum(minutes) FILTER(WHERE kind='effort'),0),count(*) FILTER(WHERE kind='effort'),count(*) FILTER(WHERE kind='expense') FROM inbox_experiment_records WHERE experiment_id=$1", out.ID).Scan(&out.InterviewCount, &out.ExpenseMinor, &out.RecordedMinutes, &out.EffortEntries, &out.ExpenseEntries); e != nil {
			return e
		}
		rows, e = tx.Query(ctx, `SELECT p.id,p.user_id,p.alias,EXISTS(SELECT 1 FROM inbox_activity a WHERE a.project_id=$2 AND a.user_id=p.user_id AND a.eligible AND a.created_at>=p.consented_at AND a.created_at>=$3 AND a.created_at<$3+interval '7 days'),EXISTS(SELECT 1 FROM inbox_activity a WHERE a.project_id=$2 AND a.user_id=p.user_id AND a.eligible AND a.created_at>=p.consented_at AND a.created_at>=$3+interval '7 days' AND a.created_at<$3+interval '14 days') FROM inbox_experiment_participants p WHERE p.experiment_id=$1 AND EXISTS(SELECT 1 FROM organization_memberships m WHERE m.organization_id=p.organization_id AND m.user_id=p.user_id AND m.status='active') ORDER BY p.consented_at,p.id`, out.ID, project, out.StartedAt)
		if e != nil {
			return e
		}
		for rows.Next() {
			var p InboxParticipant
			if e = rows.Scan(&p.ID, &p.UserID, &p.Alias, &p.Week1, &p.Week2); e != nil {
				rows.Close()
				return e
			}
			out.Participants = append(out.Participants, p)
			if p.Week1 && p.Week2 {
				out.ReturningTesters++
			}
		}
		e = rows.Err()
		rows.Close()
		if e != nil {
			return e
		}
		out.Status = "validation_required"
		if out.InterviewCount >= out.InterviewTarget {
			out.Status = "ready_for_pilot_setup"
		}
		if out.StartedAt != nil {
			out.Status = "piloting"
			out.WeeksComplete = int(time.Since(*out.StartedAt) / (7 * 24 * time.Hour))
			if out.WeeksComplete > 2 {
				out.WeeksComplete = 2
			}
			out.StarsEligible = out.WeeksComplete >= 2 && out.ReturningTesters >= out.TesterTarget && out.InterviewCount >= out.InterviewTarget
			if out.StarsEligible {
				out.Status = "repeat_use_demonstrated"
			}
		}
		out.PaymentStatus = "not_connected"
		return nil
	})
	return out, e
}

type InboxExperimentRecordInput struct {
	Kind             string `json:"kind"`
	Alias            string `json:"participant_alias"`
	InterviewDate    string `json:"interview_date"`
	SavedMessagesGap string `json:"saved_messages_gap"`
	Notes            string `json:"notes"`
	Evidence         string `json:"evidence_reference"`
	AmountMinor      int64  `json:"amount_minor"`
	Minutes          int    `json:"minutes"`
	Key              string `json:"operation_key"`
}

func (in *InboxExperimentRecordInput) Validate() error {
	in.Alias = strings.ToLower(strings.TrimSpace(in.Alias))
	if in.Key == "" || len(in.Key) > 128 || strings.TrimSpace(in.Notes) == "" || len(in.Notes) > 6000 || len(in.Evidence) > 1000 || len(in.Alias) > 60 {
		return ErrInvalid
	}
	switch in.Kind {
	case "interview":
		date, e := time.Parse("2006-01-02", in.InterviewDate)
		if e != nil || date.After(time.Now().UTC()) || in.Alias == "" || strings.TrimSpace(in.SavedMessagesGap) == "" || len(in.SavedMessagesGap) > 2000 || strings.TrimSpace(in.Evidence) == "" {
			return ErrInvalid
		}
	case "expense":
		if in.AmountMinor < 0 || in.AmountMinor > 100000000 || strings.TrimSpace(in.Evidence) == "" {
			return ErrInvalid
		}
	case "effort":
		if in.Minutes < 1 || in.Minutes > 1440 {
			return ErrInvalid
		}
	case "decision":
	default:
		return ErrInvalid
	}
	return nil
}
func (s *Store) AddInboxExperimentRecord(ctx context.Context, project string, in InboxExperimentRecordInput) (string, error) {
	if in.Validate() != nil {
		return "", ErrInvalid
	}
	var id string
	e := s.tx(ctx, func(tx pgx.Tx) error {
		var experiment string
		if e := tx.QueryRow(ctx, "SELECT id FROM inbox_experiments WHERE project_id=$1", project).Scan(&experiment); e != nil {
			return e
		}
		if _, e := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1,23))", OrganizationID(ctx)+experiment+in.Key); e != nil {
			return e
		}
		var old string
		e := tx.QueryRow(ctx, "SELECT id,request_hash FROM inbox_experiment_records WHERE experiment_id=$1 AND operation_key=$2", experiment, in.Key).Scan(&id, &old)
		hash := alienHash(in)
		if e == nil {
			if hash != old {
				return ErrConflict
			}
			return nil
		}
		if e != pgx.ErrNoRows {
			return e
		}
		id = ID()
		var amount, minutes any
		if in.Kind == "expense" {
			amount = in.AmountMinor
		}
		if in.Kind == "effort" {
			minutes = in.Minutes
		}
		if _, e = tx.Exec(ctx, "INSERT INTO inbox_experiment_records(id,experiment_id,kind,participant_alias,content,amount_minor,minutes,operation_key,request_hash,created_by) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)", id, experiment, in.Kind, in.Alias, jsonBytes(in), amount, minutes, in.Key, hash, actorUserID(ctx)); e != nil {
			return e
		}
		return event(ctx, tx, "", "user", "income.experiment."+in.Kind+"_recorded", id, map[string]string{"project_id": project, "experiment_id": experiment, "evidence_source": "owner_recorded"})
	})
	return id, e
}

type InboxParticipantInput struct {
	UserID    string `json:"user_id"`
	Alias     string `json:"alias"`
	Consented bool   `json:"consented"`
}

func (s *Store) AddInboxParticipant(ctx context.Context, project string, in InboxParticipantInput) error {
	in.Alias = strings.TrimSpace(in.Alias)
	if in.UserID == "" || in.Alias == "" || len(in.Alias) > 60 || !in.Consented {
		return ErrInvalid
	}
	return s.tx(ctx, func(tx pgx.Tx) error {
		var experiment, owner string
		if e := tx.QueryRow(ctx, "SELECT id,created_by FROM inbox_experiments WHERE project_id=$1", project).Scan(&experiment, &owner); e != nil {
			return e
		}
		if in.UserID == owner {
			return fmt.Errorf("%w: owner activity is excluded from the tester target", ErrInvalid)
		}
		var member string
		if e := tx.QueryRow(ctx, "SELECT user_id FROM organization_memberships WHERE organization_id=jarvis_current_organization() AND user_id=$1 AND status='active'", in.UserID).Scan(&member); e != nil {
			return e
		}
		tag, e := tx.Exec(ctx, "INSERT INTO inbox_experiment_participants(id,experiment_id,user_id,alias,created_by) VALUES($1,$2,$3,$4,$5) ON CONFLICT(organization_id,experiment_id,user_id) DO NOTHING", ID(), experiment, in.UserID, in.Alias, actorUserID(ctx))
		if e != nil {
			return e
		}
		if tag.RowsAffected() == 0 {
			var alias string
			if e := tx.QueryRow(ctx, "SELECT alias FROM inbox_experiment_participants WHERE experiment_id=$1 AND user_id=$2", experiment, in.UserID).Scan(&alias); e != nil {
				return e
			}
			if alias != in.Alias {
				return ErrConflict
			}
			return nil
		}
		return event(ctx, tx, "", "user", "income.experiment.tester_enrolled", experiment, map[string]string{"project_id": project, "user_id": in.UserID})
	})
}
func (s *Store) StartInboxPilot(ctx context.Context, project, problem string) error {
	if len(problem) > 3000 || strings.TrimSpace(problem) == "" {
		return ErrInvalid
	}
	return s.tx(ctx, func(tx pgx.Tx) error {
		var id string
		var started *time.Time
		var oldProblem string
		if e := tx.QueryRow(ctx, "SELECT id,started_at,chosen_problem FROM inbox_experiments WHERE project_id=$1 FOR UPDATE", project).Scan(&id, &started, &oldProblem); e != nil {
			return e
		}
		if started != nil {
			if oldProblem != strings.TrimSpace(problem) {
				return ErrConflict
			}
			return nil
		}
		var interviews, testers, bots int
		if e := tx.QueryRow(ctx, "SELECT count(DISTINCT participant_alias) FROM inbox_experiment_records WHERE experiment_id=$1 AND kind='interview'", id).Scan(&interviews); e != nil {
			return e
		}
		if e := tx.QueryRow(ctx, "SELECT count(*) FROM inbox_experiment_participants p JOIN organization_memberships m ON m.organization_id=p.organization_id AND m.user_id=p.user_id AND m.status='active' WHERE experiment_id=$1", id).Scan(&testers); e != nil {
			return e
		}
		if e := tx.QueryRow(ctx, "SELECT count(*) FROM inbox_bot_transports b JOIN inbox_connections c ON c.organization_id=b.organization_id AND c.id=b.connection_id WHERE b.project_id=$1 AND b.enabled AND c.status='enabled' AND b.last_poll_at>now()-interval '1 minute'", project).Scan(&bots); e != nil {
			return e
		}
		if interviews < 5 || testers < 3 || bots == 0 {
			return fmt.Errorf("%w: record 5 interviews, enroll 3 consenting testers and connect a healthy bot before starting", ErrConflict)
		}
		if _, e := tx.Exec(ctx, "UPDATE inbox_experiments SET started_at=clock_timestamp(),chosen_problem=$2 WHERE id=$1", id, strings.TrimSpace(problem)); e != nil {
			return e
		}
		return event(ctx, tx, "", "user", "income.experiment.pilot_started", id, map[string]string{"project_id": project, "chosen_problem": problem})
	})
}
func (s *Store) IncomeInboxExperiments(ctx context.Context, incomeProject string) ([]InboxExperiment, error) {
	ids := []string{}
	e := s.tx(ctx, func(tx pgx.Tx) error {
		var found string
		if e := tx.QueryRow(ctx, "SELECT id FROM projects WHERE id=$1", incomeProject).Scan(&found); e != nil {
			return e
		}
		rows, e := tx.Query(ctx, "SELECT project_id FROM inbox_experiments WHERE income_project_id=$1 ORDER BY created_at DESC LIMIT 25", incomeProject)
		if e != nil {
			return e
		}
		defer rows.Close()
		for rows.Next() {
			var id string
			if e = rows.Scan(&id); e != nil {
				return e
			}
			ids = append(ids, id)
		}
		return rows.Err()
	})
	if e != nil {
		return nil, e
	}
	out := []InboxExperiment{}
	for _, id := range ids {
		v, e := s.InboxExperiment(ctx, id)
		if e != nil {
			return nil, e
		}
		out = append(out, v)
	}
	return out, nil
}
