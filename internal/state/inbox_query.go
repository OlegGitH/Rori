package state

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"paro/internal/inbox"
)

type InboxQuery struct {
	Query      string `json:"query"`
	Tag        string `json:"tag"`
	Connection string `json:"source"`
	Kind       string `json:"kind"`
	From       string `json:"from"`
	Before     string `json:"before"`
	Limit      int    `json:"limit"`
}
type InboxPage struct {
	Items      []InboxItem `json:"items"`
	NextCursor string      `json:"next_cursor"`
	Total      int64       `json:"total_matches"`
}

func (q *InboxQuery) Validate() error {
	q.Query = strings.TrimSpace(q.Query)
	if q.Limit == 0 {
		q.Limit = 50
	}
	if len(q.Query) > 256 || q.Limit < 1 || q.Limit > 100 || len(q.Before) > 128 || len(q.Connection) > 128 {
		return ErrInvalid
	}
	if q.Tag != "" {
		t, e := inbox.NormalizeTags([]string{q.Tag})
		if e != nil {
			return ErrInvalid
		}
		q.Tag = t[0]
	}
	if q.Kind != "" && q.Kind != "message" && q.Kind != "edited_message" && q.Kind != "channel_post" && q.Kind != "edited_channel_post" {
		return ErrInvalid
	}
	if q.From != "" {
		if _, e := time.Parse("2006-01-02", q.From); e != nil {
			return ErrInvalid
		}
	}
	return nil
}

const inboxFilterSQL = ` WHERE i.project_id=$1 AND i.status<>'archived' AND ($2='' OR i.search_document@@websearch_to_tsquery('simple',$2) OR i.text ILIKE $3 ESCAPE '\') AND ($4='' OR i.tags ? $4) AND ($5='' OR i.connection_id=$5) AND ($6='' OR i.kind=$6) AND ($7='' OR i.created_at>=NULLIF($7,'')::date AT TIME ZONE 'UTC')`

func inboxQueryArgs(project string, q InboxQuery) []any {
	like := strings.NewReplacer("\\", "\\\\", "%", "\\%", "_", "\\_").Replace(q.Query)
	return []any{project, q.Query, "%" + like + "%", q.Tag, q.Connection, q.Kind, q.From}
}
func (s *Store) InboxItems(ctx context.Context, project string, q InboxQuery) (InboxPage, error) {
	out := InboxPage{Items: []InboxItem{}}
	if e := q.Validate(); e != nil {
		return out, e
	}
	e := s.tx(ctx, func(tx pgx.Tx) error {
		var found string
		if e := tx.QueryRow(ctx, "SELECT id FROM projects WHERE id=$1", project).Scan(&found); e != nil {
			return e
		}
		if q.Before != "" {
			if e := tx.QueryRow(ctx, "SELECT id FROM inbox_items WHERE id=$1 AND project_id=$2", q.Before, project).Scan(&found); e != nil {
				return e
			}
		}
		args := inboxQueryArgs(project, q)
		if e := tx.QueryRow(ctx, "SELECT count(*) FROM inbox_items i"+inboxFilterSQL, args...).Scan(&out.Total); e != nil {
			return e
		}
		args = append(args, q.Before, q.Limit+1)
		rows, e := tx.Query(ctx, inboxItemSQL+inboxFilterSQL+` AND ($8='' OR (i.created_at,i.id)<(SELECT created_at,id FROM inbox_items WHERE id=$8)) ORDER BY i.created_at DESC,i.id DESC LIMIT $9`, args...)
		if e != nil {
			return e
		}
		for rows.Next() {
			v, e := scanInboxItem(rows)
			if e != nil {
				rows.Close()
				return e
			}
			out.Items = append(out.Items, v)
		}
		e = rows.Err()
		rows.Close()
		if e != nil {
			return e
		}
		if len(out.Items) > q.Limit {
			out.Items = out.Items[:q.Limit]
			out.NextCursor = out.Items[len(out.Items)-1].ID
		}
		if q.Query != "" {
			eligible := false
			for _, v := range out.Items {
				eligible = eligible || v.Origin == "telegram_polling"
			}
			return inboxActivityTx(ctx, tx, project, "search", q.Query, eligible)
		}
		return nil
	})
	return out, e
}
func inboxActivityTx(ctx context.Context, tx pgx.Tx, project, operation, key string, eligible bool) error {
	actor := actorUserID(ctx)
	if !strings.HasPrefix(auditActor(ctx, "user"), "user:") {
		return nil
	}
	sum := sha256.Sum256([]byte(time.Now().UTC().Format("2006-01-02") + "/" + actor + "/" + operation + "/" + key))
	_, e := tx.Exec(ctx, "INSERT INTO inbox_activity(id,project_id,user_id,operation,operation_key,eligible) VALUES($1,$2,$3,$4,$5,$6) ON CONFLICT(organization_id,project_id,operation_key) DO NOTHING", ID(), project, actor, operation, hex.EncodeToString(sum[:]), eligible)
	return e
}

type InboxTagInput struct {
	Tags             []string `json:"tags"`
	ExpectedRevision int      `json:"expected_revision"`
	VersionID        string   `json:"version_id"`
	Key              string   `json:"operation_key"`
}

func (s *Store) TagInboxItem(ctx context.Context, project, id string, in InboxTagInput) (InboxItem, error) {
	var out InboxItem
	tags, e := inbox.NormalizeTags(in.Tags)
	if e != nil || in.Key == "" || len(in.Key) > 128 || in.ExpectedRevision < 0 || in.VersionID == "" {
		return out, ErrInvalid
	}
	e = s.tx(ctx, func(tx pgx.Tx) error {
		current, e := scanInboxItem(tx.QueryRow(ctx, inboxItemSQL+" WHERE i.id=$1 AND i.project_id=$2 FOR UPDATE", id, project))
		if e != nil {
			return e
		}
		operation := "tags/" + id + "/" + in.Key
		var saved string
		e = tx.QueryRow(ctx, "SELECT outcome FROM inbox_events WHERE operation_key=$1", operation).Scan(&saved)
		hash := alienHash(in)
		if e == nil {
			if saved != hash {
				return ErrConflict
			}
			out = current
			return nil
		}
		if e != pgx.ErrNoRows {
			return e
		}
		if current.AnnotationRevision != in.ExpectedRevision || current.LatestVersionID != in.VersionID {
			return fmt.Errorf("%w: source or tags changed; reload before saving", ErrConflict)
		}
		status := "saved"
		if len(tags) > 0 {
			status = "tagged"
		}
		if _, e = tx.Exec(ctx, "UPDATE inbox_items SET tags=$2,annotation_revision=annotation_revision+1,status=$3,updated_at=now() WHERE id=$1", id, jsonBytes(tags), status); e != nil {
			return e
		}
		if e = appendInboxEvent(ctx, tx, id, "tags.updated", operation, hash); e != nil {
			return e
		}
		if e = event(ctx, tx, "", "user", "inbox.tags.updated", id, map[string]any{"project_id": project, "tags": tags, "source_version": current.LatestVersionID}); e != nil {
			return e
		}
		if e = inboxActivityTx(ctx, tx, project, "tag", id, current.Origin == "telegram_polling"); e != nil {
			return e
		}
		out, e = scanInboxItem(tx.QueryRow(ctx, inboxItemSQL+" WHERE i.id=$1", id))
		return e
	})
	return out, e
}

// History pages are independently cursorable so edits remain inspectable beyond
// the original100-record display limit.
type InboxHistoryPage struct {
	Versions      []InboxVersion `json:"versions"`
	Events        []InboxEvent   `json:"events"`
	VersionCursor string         `json:"version_cursor"`
	EventCursor   string         `json:"event_cursor"`
}

func (s *Store) InboxHistory(ctx context.Context, project, id, versionCursor, eventCursor string) (InboxHistoryPage, error) {
	out := InboxHistoryPage{Versions: []InboxVersion{}, Events: []InboxEvent{}}
	if len(versionCursor) > 128 || len(eventCursor) > 128 {
		return out, ErrInvalid
	}
	e := s.tx(ctx, func(tx pgx.Tx) error {
		var found string
		if e := tx.QueryRow(ctx, "SELECT id FROM inbox_items WHERE id=$1 AND project_id=$2", id, project).Scan(&found); e != nil {
			return e
		}
		for _, p := range []struct{ table, cursor string }{{"inbox_versions", versionCursor}, {"inbox_events", eventCursor}} {
			if p.cursor != "" {
				query := "SELECT id FROM inbox_versions WHERE id=$1 AND item_id=$2"
				if p.table == "inbox_events" {
					query = "SELECT id FROM inbox_events WHERE id=$1 AND item_id=$2"
				}
				if e := tx.QueryRow(ctx, query, p.cursor, id).Scan(&found); e != nil {
					return e
				}
			}
		}
		rows, e := tx.Query(ctx, `SELECT id,kind,raw_hash,content_hash,text,created_at,metadata FROM inbox_versions WHERE item_id=$1 AND ($2='' OR (created_at,id)>(SELECT created_at,id FROM inbox_versions WHERE id=$2)) ORDER BY created_at,id LIMIT 51`, id, versionCursor)
		if e != nil {
			return e
		}
		for rows.Next() {
			var v InboxVersion
			if e = rows.Scan(&v.ID, &v.Kind, &v.RawHash, &v.ContentHash, &v.Text, &v.CreatedAt, &v.Metadata); e != nil {
				rows.Close()
				return e
			}
			out.Versions = append(out.Versions, v)
		}
		e = rows.Err()
		rows.Close()
		if e != nil {
			return e
		}
		if len(out.Versions) > 50 {
			out.Versions = out.Versions[:50]
			out.VersionCursor = out.Versions[49].ID
		}
		rows, e = tx.Query(ctx, `SELECT id,operation,actor,outcome,created_at FROM inbox_events WHERE item_id=$1 AND ($2='' OR (created_at,id)>(SELECT created_at,id FROM inbox_events WHERE id=$2)) ORDER BY created_at,id LIMIT 51`, id, eventCursor)
		if e != nil {
			return e
		}
		defer rows.Close()
		for rows.Next() {
			var v InboxEvent
			if e = rows.Scan(&v.ID, &v.Operation, &v.Actor, &v.Outcome, &v.CreatedAt); e != nil {
				return e
			}
			out.Events = append(out.Events, v)
		}
		if len(out.Events) > 50 {
			out.Events = out.Events[:50]
			out.EventCursor = out.Events[49].ID
		}
		return rows.Err()
	})
	return out, e
}
