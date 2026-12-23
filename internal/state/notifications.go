package state

import (
	"context"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

var notificationCategories = []string{"tasks", "providers", "approvals", "security", "attention"}

type NotificationPreferences struct {
	Categories []string `json:"categories"`
}
type EventFeedFilter struct {
	Limit                         int
	Before                        int64
	ProjectID, RunID, Kind        string
	NotificationsOnly, UnreadOnly bool
}
type FeedEvent struct {
	RoutingRoutes   map[string][]string `json:"routing_routes,omitempty"`
	AlienTaskID     string              `json:"alien_task_id"`
	AlienTaskRef    string              `json:"alien_task_ref"`
	AlienTaskTitle  string              `json:"alien_task_title"`
	ID              string              `json:"id"`
	RunID           string              `json:"run_id"`
	Sequence        *int64              `json:"sequence"`
	Type            string              `json:"type"`
	Actor           string              `json:"actor"`
	RecordID        string              `json:"record_id"`
	Outcome         string              `json:"outcome"`
	CreatedAt       time.Time           `json:"created_at"`
	Category        string              `json:"category"`
	Read            bool                `json:"read"`
	ProjectID       string              `json:"project_id"`
	ProjectRef      string              `json:"project_ref"`
	ProjectTitle    string              `json:"project_title"`
	WorkID          string              `json:"work_id"`
	WorkRef         string              `json:"work_ref"`
	WorkTitle       string              `json:"work_title"`
	JobID           string              `json:"job_id"`
	JobRef          string              `json:"job_ref"`
	Model           string              `json:"model"`
	CredentialRef   string              `json:"credential_ref"`
	CredentialLabel string              `json:"credential_label"`
	InputTokens     *int64              `json:"input_tokens"`
	OutputTokens    *int64              `json:"output_tokens"`
	CostUSD         *float64            `json:"cost_usd"`
	CostEstimated   *bool               `json:"cost_estimated"`
	ReservedUSD     *float64            `json:"reserved_usd"`
}
type EventFeed struct {
	Items       []FeedEvent             `json:"items"`
	UnreadCount int64                   `json:"unread_count"`
	Preferences NotificationPreferences `json:"preferences"`
	NextBefore  string                  `json:"next_before"`
	HasMore     bool                    `json:"has_more"`
	AsOf        time.Time               `json:"as_of"`
}

// Explicit categories keep ordinary audit events out of the attention inbox.
// Arbitrary payloads, prompts and provider errors never enter the projection.
const eventCategorySQL = `CASE
 WHEN e.outcome='failed' OR e.type IN ('provider.exhausted','provider.waiting','model.failover','budget.threshold','rate_limit.rejected') THEN 'attention'
 WHEN e.type='external_action.unknown' THEN 'attention'
 WHEN e.type LIKE 'approval.%' THEN 'approvals'
 WHEN e.type LIKE 'incident.%' OR e.type LIKE 'quarantine.%' OR e.type LIKE 'security.%' OR e.type IN ('credential.created','credential.rotated','credential.revoked','device_receipt.rejected','alien.token_issued','alien.token_revoked') THEN 'security'
 WHEN e.type IN ('model.started','model.completed','model.routing.selected','model.routing_rule.updated') THEN 'providers'
 WHEN e.type IN ('work.created','work.launched','run.created','run.started','run.completed','run.canceled','run.cancel_requested','job.started','job.completed','alien.task_assigned','alien.task_claimed','alien.task_handed_over','alien.handoff_saved','alien.report_saved','alien.handoff_reviewed','alien.task_canceled','device_job.created','device_job.started','device_job.completed','device_job.canceled','external_action.verified','external_action.completed','external_action.not_applied','external_action.denied') THEN 'tasks'
 ELSE '' END`
const eventFeedJoins = ` FROM events e
 LEFT JOIN runs r ON r.id=e.run_id AND r.organization_id=e.organization_id
 LEFT JOIN work_items w ON w.organization_id=e.organization_id AND (w.run_id=r.id OR w.id=e.record_id)
 LEFT JOIN alien_tasks alien ON alien.organization_id=e.organization_id AND alien.id=e.record_id
 LEFT JOIN projects p ON p.organization_id=e.organization_id AND p.id=COALESCE(r.project_id,w.project_id,alien.project_id,CASE WHEN e.type LIKE 'project.%' THEN e.record_id END)
 LEFT JOIN job_attempts a ON a.organization_id=e.organization_id AND a.id=e.data->>'attempt_id' AND a.run_id=e.run_id
 LEFT JOIN jobs j ON j.organization_id=e.organization_id AND j.id=COALESCE(a.job_id,CASE WHEN e.type LIKE 'job.%' THEN e.record_id END)
 LEFT JOIN provider_credentials c ON c.organization_id=e.organization_id AND c.id=a.credential_ref
 LEFT JOIN notification_reads nr ON nr.organization_id=e.organization_id AND nr.user_id=$1 AND nr.event_id=e.id `

func bindNotificationUser(ctx context.Context, tx pgx.Tx, user string) error {
	if strings.TrimSpace(user) == "" {
		return ErrInvalid
	}
	var active bool
	if e := tx.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM organization_memberships WHERE organization_id=jarvis_current_organization() AND user_id=$1 AND status='active')", user).Scan(&active); e != nil {
		return e
	}
	if !active {
		return ErrNotFound
	}
	_, e := tx.Exec(ctx, "SELECT set_config('jarvis.user_id',$1,true)", user)
	return e
}
func notificationPreferences(ctx context.Context, tx pgx.Tx, user string) (NotificationPreferences, error) {
	out := NotificationPreferences{Categories: append([]string{}, notificationCategories...)}
	e := tx.QueryRow(ctx, "SELECT categories FROM notification_preferences WHERE organization_id=jarvis_current_organization() AND user_id=$1", user).Scan(&out.Categories)
	if e == pgx.ErrNoRows {
		return out, nil
	}
	return out, e
}
func validNotificationPreferences(in NotificationPreferences) bool {
	if in.Categories == nil || len(in.Categories) > len(notificationCategories) {
		return false
	}
	seen := map[string]bool{}
	for _, category := range in.Categories {
		valid := false
		for _, allowed := range notificationCategories {
			if category == allowed {
				valid = true
			}
		}
		if !valid || seen[category] {
			return false
		}
		seen[category] = true
	}
	return true
}
func (s *Store) SetNotificationPreferences(ctx context.Context, user string, in NotificationPreferences) (NotificationPreferences, error) {
	if !validNotificationPreferences(in) {
		return in, ErrInvalid
	}
	e := s.tx(ctx, func(tx pgx.Tx) error {
		if e := bindNotificationUser(ctx, tx, user); e != nil {
			return e
		}
		tag, e := tx.Exec(ctx, `INSERT INTO notification_preferences(organization_id,user_id,categories) VALUES(jarvis_current_organization(),$1,$2) ON CONFLICT(organization_id,user_id) DO UPDATE SET categories=EXCLUDED.categories,updated_at=now() WHERE notification_preferences.categories IS DISTINCT FROM EXCLUDED.categories`, user, in.Categories)
		if e != nil {
			return e
		}
		if tag.RowsAffected() == 0 {
			return nil
		}
		return event(ctx, tx, "", "user", "notifications.preferences_updated", user, in)
	})
	return in, normalize(e)
}
func (s *Store) EventFeed(ctx context.Context, user string, f EventFeedFilter) (EventFeed, error) {
	out := EventFeed{Items: []FeedEvent{}}
	if f.Limit < 1 || f.Limit > 100 || f.Before < 0 || len(f.Kind) > 100 || len(f.RunID) > 200 || len(f.ProjectID) > 200 {
		return out, ErrInvalid
	}
	e := s.tx(ctx, func(tx pgx.Tx) error {
		if e := bindNotificationUser(ctx, tx, user); e != nil {
			return e
		}
		var e error
		out.Preferences, e = notificationPreferences(ctx, tx, user)
		if e != nil {
			return e
		}
		if e = tx.QueryRow(ctx, `SELECT count(*) FROM events e WHERE e.organization_id=jarvis_current_organization() AND (`+eventCategorySQL+`)=ANY($2) AND NOT EXISTS(SELECT 1 FROM notification_reads n WHERE n.organization_id=e.organization_id AND n.user_id=$1 AND n.event_id=e.id)`, user, out.Preferences.Categories).Scan(&out.UnreadCount); e != nil {
			return e
		}
		if e = tx.QueryRow(ctx, "SELECT now()").Scan(&out.AsOf); e != nil {
			return e
		}
		query := `SELECT e.id::text,COALESCE(e.run_id,''),e.seq,e.type,e.actor,e.record_id,e.outcome,e.created_at,` + eventCategorySQL + `,nr.event_id IS NOT NULL,
  COALESCE(p.id,''),COALESCE(p.ref,''),COALESCE(p.title,''),COALESCE(w.id,''),COALESCE(w.ref,''),COALESCE(w.title,''),COALESCE(alien.id,''),COALESCE(alien.ref,''),COALESCE(alien.title,''),COALESCE(j.id,''),COALESCE(j.ref,''),COALESCE(a.model_ref,''),COALESCE(a.credential_ref,''),COALESCE(c.label,''),
  CASE WHEN e.type IN ('model.completed','model.failed') THEN a.input_tokens END,CASE WHEN e.type IN ('model.completed','model.failed') THEN a.output_tokens END,
  CASE WHEN e.type='model.completed' THEN a.cost_usd::float8 END,CASE WHEN e.type='model.completed' THEN a.cost_estimated END,
  CASE WHEN e.type='model.started' AND jsonb_typeof(e.data->'reserved_usd')='number' THEN (e.data->>'reserved_usd')::float8 END,CASE WHEN e.type='model.routing.selected' THEN COALESCE(r.config->'routing'->'apinex_routes','{}'::jsonb) ELSE '{}'::jsonb END` + eventFeedJoins + `
  WHERE e.organization_id=jarvis_current_organization() AND ($2::bigint=0 OR e.id<$2) AND ($3='' OR p.id=$3 OR p.ref=$3) AND ($4='' OR e.run_id=$4) AND ($5='' OR e.type=$5)
  AND (NOT $6 OR (` + eventCategorySQL + `)=ANY($7)) AND (NOT $8 OR nr.event_id IS NULL) ORDER BY e.id DESC LIMIT $9`
		rows, e := tx.Query(ctx, query, user, f.Before, f.ProjectID, f.RunID, f.Kind, f.NotificationsOnly, out.Preferences.Categories, f.UnreadOnly, f.Limit+1)
		if e != nil {
			return e
		}
		defer rows.Close()
		for rows.Next() {
			var v FeedEvent
			if e = rows.Scan(&v.ID, &v.RunID, &v.Sequence, &v.Type, &v.Actor, &v.RecordID, &v.Outcome, &v.CreatedAt, &v.Category, &v.Read, &v.ProjectID, &v.ProjectRef, &v.ProjectTitle, &v.WorkID, &v.WorkRef, &v.WorkTitle, &v.AlienTaskID, &v.AlienTaskRef, &v.AlienTaskTitle, &v.JobID, &v.JobRef, &v.Model, &v.CredentialRef, &v.CredentialLabel, &v.InputTokens, &v.OutputTokens, &v.CostUSD, &v.CostEstimated, &v.ReservedUSD, &v.RoutingRoutes); e != nil {
				return e
			}
			out.Items = append(out.Items, v)
		}
		if e = rows.Err(); e != nil {
			return e
		}
		if len(out.Items) > f.Limit {
			out.Items = out.Items[:f.Limit]
			out.HasMore = true
			out.NextBefore = out.Items[len(out.Items)-1].ID
		}
		return nil
	})
	return out, normalize(e)
}
func (s *Store) ReadNotifications(ctx context.Context, user string, ids []string) error {
	if len(ids) < 1 || len(ids) > 100 {
		return ErrInvalid
	}
	numbers := []int64{}
	seen := map[int64]bool{}
	for _, id := range ids {
		n, e := strconv.ParseInt(id, 10, 64)
		if e != nil || n < 1 {
			return ErrInvalid
		}
		if !seen[n] {
			numbers = append(numbers, n)
			seen[n] = true
		}
	}
	e := s.tx(ctx, func(tx pgx.Tx) error {
		if e := bindNotificationUser(ctx, tx, user); e != nil {
			return e
		}
		var count int
		if e := tx.QueryRow(ctx, "SELECT count(*) FROM events WHERE organization_id=jarvis_current_organization() AND id=ANY($1)", numbers).Scan(&count); e != nil {
			return e
		}
		if count != len(numbers) {
			return ErrNotFound
		}
		_, e := tx.Exec(ctx, `INSERT INTO notification_reads(organization_id,user_id,event_id) SELECT organization_id,$1,id FROM events WHERE organization_id=jarvis_current_organization() AND id=ANY($2) ON CONFLICT DO NOTHING`, user, numbers)
		return e
	})
	return normalize(e)
}
