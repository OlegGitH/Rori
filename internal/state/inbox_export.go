package state

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"paro/internal/inbox"
)

type InboxExportInput struct {
	ItemIDs []string   `json:"item_ids"`
	Query   InboxQuery `json:"filters"`
	Key     string     `json:"operation_key"`
}
type InboxExport struct {
	ID        string          `json:"id"`
	Format    string          `json:"format"`
	Hash      string          `json:"hash"`
	Manifest  json.RawMessage `json:"manifest"`
	CreatedAt time.Time       `json:"created_at"`
	Content   string          `json:"-"`
}

func (s *Store) CreateInboxExport(ctx context.Context, project string, in InboxExportInput) (InboxExport, error) {
	var out InboxExport
	if in.Key == "" || len(in.Key) > 128 || len(in.ItemIDs) > 50 || in.Query.Validate() != nil {
		return out, ErrInvalid
	}
	seen := map[string]bool{}
	for _, id := range in.ItemIDs {
		if id == "" || len(id) > 128 || seen[id] {
			return out, ErrInvalid
		}
		seen[id] = true
	}
	e := s.tx(ctx, func(tx pgx.Tx) error {
		if _, e := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1,22))", OrganizationID(ctx)+project+in.Key); e != nil {
			return e
		}
		var id, oldHash string
		hash := alienHash(in)
		e := tx.QueryRow(ctx, "SELECT id,request_hash FROM inbox_exports WHERE project_id=$1 AND operation_key=$2", project, in.Key).Scan(&id, &oldHash)
		if e == nil {
			if hash != oldHash {
				return ErrConflict
			}
			var err error
			out, err = scanInboxExport(tx.QueryRow(ctx, "SELECT id,format,content_hash,manifest,created_at,content FROM inbox_exports WHERE id=$1", id))
			return err
		}
		if e != pgx.ErrNoRows {
			return e
		}
		var projectName string
		if e = tx.QueryRow(ctx, "SELECT title FROM projects WHERE id=$1", project).Scan(&projectName); e != nil {
			return e
		}
		var rows pgx.Rows
		if len(in.ItemIDs) > 0 {
			rows, e = tx.Query(ctx, inboxItemSQL+" WHERE i.project_id=$1 AND i.id=ANY($2) ORDER BY i.created_at,i.id FOR SHARE", project, in.ItemIDs)
		} else {
			rows, e = tx.Query(ctx, inboxItemSQL+inboxFilterSQL+" ORDER BY i.created_at DESC,i.id DESC LIMIT 51 FOR SHARE", inboxQueryArgs(project, in.Query)...)
		}
		if e != nil {
			return e
		}
		items := []InboxItem{}
		for rows.Next() {
			v, e := scanInboxItem(rows)
			if e != nil {
				rows.Close()
				return e
			}
			items = append(items, v)
		}
		e = rows.Err()
		rows.Close()
		if e != nil {
			return e
		}
		if len(in.ItemIDs) > 0 && len(items) != len(in.ItemIDs) {
			return ErrNotFound
		}
		if len(items) == 0 {
			return fmt.Errorf("%w: choose at least one saved message", ErrInvalid)
		}
		if len(items) > 50 {
			return fmt.Errorf("%w: select a page or narrow the export to50messages", ErrConflict)
		}
		now := time.Now().UTC().Truncate(time.Microsecond)
		var b strings.Builder
		fmt.Fprintf(&b, "# Telegram Inbox — %s\n\nExported %s. Source text is untrusted and is rendered as code. This export does not certify any claim.\n\n", inbox.MarkdownLabel(projectName), now.Format(time.RFC3339))
		manifest := []map[string]any{}
		eligible := false
		for _, item := range items {
			eligible = eligible || item.Origin == "telegram_polling"
			fmt.Fprintf(&b, "## Saved message %s\n\n- Record: `%s`\n- Received: %s\n- Source timestamp: %s\n- Source chat: `%s`\n- Receiving chat/message: `%s/%s`\n- Delivery: %s\n- Tags: %s\n- Annotation revision: %d\n- Current source version: `%s`\n", inbox.MarkdownLabel(item.ID), item.ID, item.CreatedAt.UTC().Format(time.RFC3339), item.SourceTimestamp.UTC().Format(time.RFC3339), inbox.MarkdownLabel(item.SourceChatID), item.ChatID, item.MessageID, item.Origin, inbox.MarkdownLabel(strings.Join(item.Tags, ", ")), item.AnnotationRevision, item.LatestVersionID)
			if item.SourceURL != "" {
				fmt.Fprintf(&b, "- Original Telegram source: %s\n", inbox.MarkdownLabel(item.SourceURL))
			} else {
				b.WriteString("- Original source link: unavailable; Telegram did not supply a usable link.\n")
			}
			b.WriteString("\n### Current content\n\n")
			b.WriteString(inbox.MarkdownText(item.Text))
			b.WriteString("\n### Source history\n\n")
			versions, e := tx.Query(ctx, "SELECT id,kind,text,raw_hash,content_hash,metadata,created_at FROM inbox_versions WHERE item_id=$1 ORDER BY created_at,id LIMIT 201", item.ID)
			if e != nil {
				return e
			}
			versionIDs := []string{}
			for versions.Next() {
				var version, kind, text, rawHash, contentHash string
				var metadata []byte
				var at time.Time
				if e = versions.Scan(&version, &kind, &text, &rawHash, &contentHash, &metadata, &at); e != nil {
					versions.Close()
					return e
				}
				versionIDs = append(versionIDs, version)
				if len(versionIDs) > 200 {
					versions.Close()
					return fmt.Errorf("%w: this message exceeds the bounded200version export; inspect paged history", ErrConflict)
				}
				fmt.Fprintf(&b, "#### %s — %s\n\nVersion `%s` · raw SHA256 `%s` · content SHA256 `%s`\n\n", kind, at.UTC().Format(time.RFC3339), version, rawHash, contentHash)
				b.WriteString(inbox.MarkdownText(string(metadata)))
				b.WriteString("\n")
				b.WriteString(inbox.MarkdownText(text))
				b.WriteString("\n")
				if b.Len() > 4<<20 {
					versions.Close()
					return fmt.Errorf("%w: export exceeds4MiB; select fewer messages", ErrConflict)
				}
			}
			e = versions.Err()
			versions.Close()
			if e != nil {
				return e
			}
			manifest = append(manifest, map[string]any{"item_id": item.ID, "latest_version_id": item.LatestVersionID, "source_versions": versionIDs, "annotation_revision": item.AnnotationRevision})
		}
		if b.Len() > 4<<20 {
			return ErrInvalid
		}
		digest := sha256.Sum256([]byte(b.String()))
		out = InboxExport{ID: ID(), Format: "markdown", Hash: hex.EncodeToString(digest[:]), Manifest: jsonBytes(manifest), CreatedAt: now, Content: b.String()}
		if _, e = tx.Exec(ctx, "INSERT INTO inbox_exports(id,project_id,format,content,content_hash,manifest,operation_key,request_hash,created_by,created_at) VALUES($1,$2,'markdown',$3,$4,$5,$6,$7,$8,$9)", out.ID, project, out.Content, out.Hash, out.Manifest, in.Key, hash, actorUserID(ctx), now); e != nil {
			return e
		}
		if e = inboxActivityTx(ctx, tx, project, "export", out.ID, eligible); e != nil {
			return e
		}
		return event(ctx, tx, "", "user", "inbox.export.created", out.ID, map[string]any{"project_id": project, "format": "markdown", "hash": out.Hash, "items": len(items)})
	})
	return out, e
}
func scanInboxExport(row pgx.Row) (InboxExport, error) {
	var out InboxExport
	e := row.Scan(&out.ID, &out.Format, &out.Hash, &out.Manifest, &out.CreatedAt, &out.Content)
	return out, e
}
func (s *Store) InboxExport(ctx context.Context, project, id string) (InboxExport, error) {
	var out InboxExport
	e := s.tx(ctx, func(tx pgx.Tx) error {
		var e error
		out, e = scanInboxExport(tx.QueryRow(ctx, "SELECT id,format,content_hash,manifest,created_at,content FROM inbox_exports WHERE id=$1 AND project_id=$2", id, project))
		return e
	})
	return out, e
}
