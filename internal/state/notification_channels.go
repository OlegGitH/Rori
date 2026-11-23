package state

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// Channel kinds a project can deliver notifications through.
const (
	ChannelEmail    = "email"
	ChannelTelegram = "telegram"
	ChannelWebhook  = "webhook"
	ChannelAPICall  = "api_call"
)

// ChannelKinds lists every kind in display order.
var ChannelKinds = []string{ChannelEmail, ChannelTelegram, ChannelWebhook, ChannelAPICall}

// DefaultChannelCategories are chosen for a new channel: decisions waiting for
// a person, security events and anything that needs attention. Routine task
// and provider traffic is opt-in.
var DefaultChannelCategories = []string{"approvals", "security", "attention"}

const maxChannelsPerProject = 20

// NotificationCategories lists the categories a channel can subscribe to.
func NotificationCategories() []string { return slices.Clone(notificationCategories) }

// ValidChannelCategories reports whether categories is a non-empty set of
// known categories without duplicates.
func ValidChannelCategories(categories []string) bool {
	return len(categories) > 0 && validNotificationPreferences(NotificationPreferences{Categories: categories})
}

// NotificationChannel is one destination of a project's notifications. Config
// holds the non-secret settings (address, URL, chat); the secret is only
// ciphertext and is never serialized.
type NotificationChannel struct {
	ID                  string          `json:"id"`
	Ref                 string          `json:"ref"`
	ProjectID           string          `json:"project_id"`
	ProjectRef          string          `json:"project_ref"`
	ProjectTitle        string          `json:"project_title"`
	Kind                string          `json:"kind"`
	Name                string          `json:"name"`
	Config              json.RawMessage `json:"config"`
	HasSecret           bool            `json:"has_secret"`
	Categories          []string        `json:"categories"`
	Status              string          `json:"status"`
	MinIntervalSeconds  int             `json:"min_interval_seconds"`
	CursorEventID       int64           `json:"cursor_event_id"`
	NextAttemptAt       *time.Time      `json:"next_attempt_at"`
	ConsecutiveFailures int             `json:"consecutive_failures"`
	LastDeliveryAt      *time.Time      `json:"last_delivery_at"`
	LastStatus          string          `json:"last_status"`
	CreatedBy           string          `json:"created_by"`
	CreatedAt           time.Time       `json:"created_at"`
	Ciphertext          []byte          `json:"-"`
	Nonce               []byte          `json:"-"`
}

// NotificationChannelInput is a validated channel ready to store.
type NotificationChannelInput struct {
	ID                 string
	Kind               string
	Name               string
	Config             json.RawMessage
	Categories         []string
	MinIntervalSeconds int
	Ciphertext, Nonce  []byte
}

// ChannelEvent is the projection of one audit event a channel delivers. It
// carries references and titles only: never payloads, prompts or errors.
type ChannelEvent struct {
	ID        int64     `json:"id"`
	Type      string    `json:"type"`
	Category  string    `json:"category"`
	Outcome   string    `json:"outcome"`
	Actor     string    `json:"actor"`
	CreatedAt time.Time `json:"created_at"`
	RunID     string    `json:"run_id,omitempty"`
	RecordID  string    `json:"record_id,omitempty"`
	WorkRef   string    `json:"work_ref,omitempty"`
	WorkTitle string    `json:"work_title,omitempty"`
	JobRef    string    `json:"job_ref,omitempty"`
}

const channelColumns = `c.id,c.ref,c.project_id,p.ref,p.title,c.kind,c.name,c.config,c.secret_ciphertext,c.secret_nonce,c.categories,c.status,c.min_interval_seconds,
 c.cursor_event_id,c.next_attempt_at,c.consecutive_failures,c.last_delivery_at,c.last_status,c.created_by,c.created_at`

const channelFrom = ` FROM project_notification_channels c JOIN projects p ON p.organization_id=c.organization_id AND p.id=c.project_id `

func scanChannel(row pgx.Row) (NotificationChannel, error) {
	var c NotificationChannel
	var config []byte
	err := row.Scan(&c.ID, &c.Ref, &c.ProjectID, &c.ProjectRef, &c.ProjectTitle, &c.Kind, &c.Name, &config, &c.Ciphertext, &c.Nonce, &c.Categories, &c.Status, &c.MinIntervalSeconds,
		&c.CursorEventID, &c.NextAttemptAt, &c.ConsecutiveFailures, &c.LastDeliveryAt, &c.LastStatus, &c.CreatedBy, &c.CreatedAt)
	c.Config = config
	c.HasSecret = len(c.Ciphertext) > 0
	return c, err
}

// CreateNotificationChannel stores a channel for a project (by ID or ref). It
// starts at the current end of the event log, so it never replays history.
func (s *Store) CreateNotificationChannel(ctx context.Context, project string, in NotificationChannelInput) (NotificationChannel, error) {
	if !slices.Contains(ChannelKinds, in.Kind) || strings.TrimSpace(in.Name) == "" || len(in.Name) > 120 || !ValidChannelCategories(in.Categories) ||
		in.MinIntervalSeconds < 0 || in.MinIntervalSeconds > 86400 || in.ID == "" || !json.Valid(in.Config) {
		return NotificationChannel{}, ErrInvalid
	}
	var channel NotificationChannel
	err := s.tx(ctx, func(tx pgx.Tx) error {
		var projectID string
		if err := tx.QueryRow(ctx, "SELECT id FROM projects WHERE organization_id=jarvis_current_organization() AND (id=$1 OR ref=$1)", project).Scan(&projectID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1,5))", projectID); err != nil {
			return err
		}
		var count int
		if err := tx.QueryRow(ctx, "SELECT count(*) FROM project_notification_channels WHERE organization_id=jarvis_current_organization() AND project_id=$1", projectID).Scan(&count); err != nil {
			return err
		}
		if count >= maxChannelsPerProject {
			return fmt.Errorf("%w: a project can have at most %d notification channels", ErrConflict, maxChannelsPerProject)
		}
		if _, err := tx.Exec(ctx, `INSERT INTO project_notification_channels(id,project_id,kind,name,config,secret_ciphertext,secret_nonce,categories,min_interval_seconds,cursor_event_id,created_by)
		 VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,(SELECT COALESCE(max(id),0) FROM events),$10)`,
			in.ID, projectID, in.Kind, strings.TrimSpace(in.Name), []byte(in.Config), nonNil(in.Ciphertext), nonNil(in.Nonce), in.Categories, in.MinIntervalSeconds, auditActor(ctx, "user")); err != nil {
			return err
		}
		var err error
		if channel, err = scanChannel(tx.QueryRow(ctx, `SELECT `+channelColumns+channelFrom+`WHERE c.organization_id=jarvis_current_organization() AND c.id=$1`, in.ID)); err != nil {
			return err
		}
		return event(ctx, tx, "", "user", "notification_channel.created", in.ID, map[string]any{"project_id": projectID, "kind": in.Kind, "categories": in.Categories})
	})
	return channel, normalize(err)
}

func nonNil(b []byte) []byte {
	if b == nil {
		return []byte{}
	}
	return b
}

// NotificationChannels lists a project's channels, oldest first.
func (s *Store) NotificationChannels(ctx context.Context, project string) ([]NotificationChannel, error) {
	channels := []NotificationChannel{}
	err := s.tx(ctx, func(tx pgx.Tx) error {
		var exists bool
		if err := tx.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM projects WHERE organization_id=jarvis_current_organization() AND (id=$1 OR ref=$1))", project).Scan(&exists); err != nil {
			return err
		}
		if !exists {
			return pgx.ErrNoRows
		}
		rows, err := tx.Query(ctx, `SELECT `+channelColumns+channelFrom+`WHERE c.organization_id=jarvis_current_organization() AND (p.id=$1 OR p.ref=$1) ORDER BY c.created_at,c.id`, project)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			c, err := scanChannel(rows)
			if err != nil {
				return err
			}
			channels = append(channels, c)
		}
		return rows.Err()
	})
	return channels, normalize(err)
}

// NotificationChannel returns one channel of a project.
func (s *Store) NotificationChannel(ctx context.Context, project, id string) (NotificationChannel, error) {
	var channel NotificationChannel
	err := s.tx(ctx, func(tx pgx.Tx) (err error) {
		channel, err = scanChannel(tx.QueryRow(ctx, `SELECT `+channelColumns+channelFrom+`WHERE c.organization_id=jarvis_current_organization() AND (p.id=$1 OR p.ref=$1) AND (c.id=$2 OR c.ref=$2)`, project, id))
		return err
	})
	return channel, normalize(err)
}

// NotificationChannelPatch changes the editable settings of a channel. Nil
// fields stay as they are. Resuming clears the back-off.
type NotificationChannelPatch struct {
	Name               *string
	Categories         []string
	Status             *string
	MinIntervalSeconds *int
}

func (s *Store) UpdateNotificationChannel(ctx context.Context, project, id string, patch NotificationChannelPatch) (NotificationChannel, error) {
	if (patch.Name != nil && (strings.TrimSpace(*patch.Name) == "" || len(*patch.Name) > 120)) ||
		(patch.Categories != nil && !ValidChannelCategories(patch.Categories)) ||
		(patch.Status != nil && *patch.Status != "active" && *patch.Status != "paused") ||
		(patch.MinIntervalSeconds != nil && (*patch.MinIntervalSeconds < 0 || *patch.MinIntervalSeconds > 86400)) {
		return NotificationChannel{}, ErrInvalid
	}
	var channel NotificationChannel
	err := s.tx(ctx, func(tx pgx.Tx) error {
		current, err := scanChannel(tx.QueryRow(ctx, `SELECT `+channelColumns+channelFrom+`WHERE c.organization_id=jarvis_current_organization() AND (p.id=$1 OR p.ref=$1) AND (c.id=$2 OR c.ref=$2) FOR UPDATE OF c`, project, id))
		if err != nil {
			return err
		}
		name, categories, status, interval := current.Name, current.Categories, current.Status, current.MinIntervalSeconds
		if patch.Name != nil {
			name = strings.TrimSpace(*patch.Name)
		}
		if patch.Categories != nil {
			categories = patch.Categories
		}
		if patch.Status != nil {
			status = *patch.Status
		}
		if patch.MinIntervalSeconds != nil {
			interval = *patch.MinIntervalSeconds
		}
		resume := status == "active" && current.Status != "active"
		if _, err = tx.Exec(ctx, `UPDATE project_notification_channels SET name=$2,categories=$3,status=$4,min_interval_seconds=$5,
		 next_attempt_at=CASE WHEN $6 THEN NULL ELSE next_attempt_at END,consecutive_failures=CASE WHEN $6 THEN 0 ELSE consecutive_failures END WHERE id=$1`,
			current.ID, name, categories, status, interval, resume); err != nil {
			return err
		}
		if channel, err = scanChannel(tx.QueryRow(ctx, `SELECT `+channelColumns+channelFrom+`WHERE c.organization_id=jarvis_current_organization() AND c.id=$1`, current.ID)); err != nil {
			return err
		}
		return event(ctx, tx, "", "user", "notification_channel.updated", current.ID, map[string]any{"project_id": current.ProjectID, "status": status, "categories": categories})
	})
	return channel, normalize(err)
}

// DeleteNotificationChannel removes a channel and its sealed secret.
func (s *Store) DeleteNotificationChannel(ctx context.Context, project, id string) error {
	return normalize(s.tx(ctx, func(tx pgx.Tx) error {
		var channelID, kind string
		err := tx.QueryRow(ctx, `DELETE FROM project_notification_channels c USING projects p WHERE c.organization_id=jarvis_current_organization() AND p.organization_id=c.organization_id AND p.id=c.project_id
		 AND (p.id=$1 OR p.ref=$1) AND (c.id=$2 OR c.ref=$2) RETURNING c.id,c.kind`, project, id).Scan(&channelID, &kind)
		if err != nil {
			return err
		}
		return event(ctx, tx, "", "user", "notification_channel.deleted", channelID, map[string]any{"kind": kind})
	}))
}

// DueNotificationChannels lists the active channels whose back-off and minimum
// interval have elapsed, across every project of the organization.
func (s *Store) DueNotificationChannels(ctx context.Context) ([]NotificationChannel, error) {
	channels := []NotificationChannel{}
	err := s.tx(ctx, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT `+channelColumns+channelFrom+`WHERE c.organization_id=jarvis_current_organization() AND c.status='active' AND p.status<>'archived'
		 AND (c.next_attempt_at IS NULL OR c.next_attempt_at<=now()) ORDER BY c.created_at,c.id LIMIT 200`)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			c, err := scanChannel(rows)
			if err != nil {
				return err
			}
			channels = append(channels, c)
		}
		return rows.Err()
	})
	return channels, normalize(err)
}

// ClaimNotificationChannel leases a due channel for two minutes so that only
// one service instance delivers for it at a time. It reports the channel's
// cursor, or false when another instance holds the lease or it is not due.
func (s *Store) ClaimNotificationChannel(ctx context.Context, id string) (int64, bool, error) {
	var cursor int64
	claimed := true
	err := s.tx(ctx, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, `UPDATE project_notification_channels SET next_attempt_at=now()+interval '2 minutes'
		 WHERE organization_id=jarvis_current_organization() AND id=$1 AND status='active' AND (next_attempt_at IS NULL OR next_attempt_at<=now()) RETURNING cursor_event_id`, id).Scan(&cursor)
		if errors.Is(err, pgx.ErrNoRows) {
			claimed = false
			return nil
		}
		return err
	})
	return cursor, claimed, normalize(err)
}

// channelScanWindow bounds how far past its cursor one pass looks, so a quiet
// project does not rescan the whole log every time.
const channelScanWindow = 20000

// PendingChannelEvents returns up to limit events of the channel's project and
// categories after its cursor. scannedTo is the highest event ID examined: a
// pass that finds nothing still moves the cursor there.
func (s *Store) PendingChannelEvents(ctx context.Context, c NotificationChannel, limit int) ([]ChannelEvent, int64, error) {
	events := []ChannelEvent{}
	scannedTo := c.CursorEventID
	err := s.tx(ctx, func(tx pgx.Tx) error {
		var newest int64
		if err := tx.QueryRow(ctx, "SELECT COALESCE(max(id),0) FROM events WHERE organization_id=jarvis_current_organization()").Scan(&newest); err != nil {
			return err
		}
		scannedTo = min(newest, c.CursorEventID+channelScanWindow)
		if scannedTo <= c.CursorEventID {
			scannedTo = c.CursorEventID
			return nil
		}
		rows, err := tx.Query(ctx, `SELECT e.id,e.type,`+eventCategorySQL+`,e.outcome,e.actor,e.created_at,COALESCE(e.run_id,''),e.record_id,COALESCE(w.ref,''),COALESCE(w.title,''),COALESCE(j.ref,'')
		 FROM events e
		 LEFT JOIN runs r ON r.id=e.run_id AND r.organization_id=e.organization_id
		 LEFT JOIN work_items w ON w.organization_id=e.organization_id AND (w.run_id=r.id OR w.id=e.record_id)
		 LEFT JOIN alien_tasks alien ON alien.organization_id=e.organization_id AND alien.id=e.record_id
		 LEFT JOIN approvals ap ON ap.organization_id=e.organization_id AND ap.id=e.record_id AND e.type LIKE 'approval.%'
		 LEFT JOIN runs ar ON ar.organization_id=e.organization_id AND ap.operation_key LIKE 'jarvis/%' AND ar.id=split_part(ap.operation_key,'/',2)
		 LEFT JOIN jobs j ON j.organization_id=e.organization_id AND e.type LIKE 'job.%' AND j.id=e.record_id
		 WHERE e.organization_id=jarvis_current_organization() AND e.id>$1 AND e.id<=$2
		  AND COALESCE(r.project_id,w.project_id,alien.project_id,ar.project_id,ap.proposal->>'project_id',CASE WHEN e.type LIKE 'project.%' THEN e.record_id END)=$3
		  AND (`+eventCategorySQL+`)=ANY($4) ORDER BY e.id LIMIT $5`, c.CursorEventID, scannedTo, c.ProjectID, c.Categories, limit)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var e ChannelEvent
			if err = rows.Scan(&e.ID, &e.Type, &e.Category, &e.Outcome, &e.Actor, &e.CreatedAt, &e.RunID, &e.RecordID, &e.WorkRef, &e.WorkTitle, &e.JobRef); err != nil {
				return err
			}
			events = append(events, e)
		}
		return rows.Err()
	})
	return events, scannedTo, normalize(err)
}

// RecordChannelScan moves the cursor past events that matched nothing and
// releases the lease.
func (s *Store) RecordChannelScan(ctx context.Context, id string, cursor int64) error {
	return normalize(s.tx(ctx, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, "UPDATE project_notification_channels SET cursor_event_id=GREATEST(cursor_event_id,$2),next_attempt_at=NULL WHERE organization_id=jarvis_current_organization() AND id=$1", id, cursor)
		return err
	}))
}

// RecordChannelDelivery moves the cursor after a delivery and waits out the
// channel's minimum interval. A failure keeps the cursor and backs off
// exponentially, capped at one hour.
func (s *Store) RecordChannelDelivery(ctx context.Context, id string, cursor int64, delivered bool, status string) error {
	return normalize(s.tx(ctx, func(tx pgx.Tx) error {
		if delivered {
			_, err := tx.Exec(ctx, `UPDATE project_notification_channels SET cursor_event_id=GREATEST(cursor_event_id,$2),last_delivery_at=now(),last_status=$3,consecutive_failures=0,
			 next_attempt_at=CASE WHEN min_interval_seconds>0 THEN now()+min_interval_seconds*interval '1 second' ELSE NULL END WHERE organization_id=jarvis_current_organization() AND id=$1`, id, cursor, truncateText(status, 300))
			return err
		}
		_, err := tx.Exec(ctx, `UPDATE project_notification_channels SET last_status=$2,consecutive_failures=consecutive_failures+1,
		 next_attempt_at=now()+LEAST(interval '1 hour', interval '10 seconds'*power(2,LEAST(consecutive_failures,9))) WHERE organization_id=jarvis_current_organization() AND id=$1`, id, truncateText(status, 300))
		return err
	}))
}
