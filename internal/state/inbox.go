package state

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"paro/internal/inbox"
)

type InboxConnectionInput struct {
	Name   string       `json:"name"`
	Policy inbox.Policy `json:"policy"`
	Key    string       `json:"operation_key"`
}

var ErrInboxDenied = errors.New("Telegram source not permitted")

type InboxConnection struct {
	ID              string            `json:"id"`
	ProjectID       string            `json:"project_id"`
	Name            string            `json:"name"`
	Policy          inbox.Policy      `json:"policy"`
	Status          string            `json:"status"`
	TransportStatus string            `json:"transport_status"`
	CreatedAt       time.Time         `json:"created_at"`
	LastReceivedAt  *time.Time        `json:"last_received_at"`
	ReceivedCount   int64             `json:"received_count"`
	Bot             *InboxBotMetadata `json:"bot,omitempty"`
}
type InboxConnectionCreated struct {
	Connection    InboxConnection `json:"connection"`
	WebhookSecret string          `json:"webhook_secret,omitempty"`
}
type InboxItem struct {
	ID                 string    `json:"id"`
	ConnectionID       string    `json:"connection_id"`
	ChatID             string    `json:"chat_id"`
	MessageID          string    `json:"message_id"`
	Text               string    `json:"text"`
	SourceChatID       string    `json:"source_chat_id"`
	SourceURL          string    `json:"source_url"`
	Kind               string    `json:"kind"`
	Origin             string    `json:"origin"`
	Status             string    `json:"status"`
	LatestVersionID    string    `json:"latest_version_id"`
	VersionCount       int       `json:"version_count"`
	Tags               []string  `json:"tags"`
	AnnotationRevision int       `json:"annotation_revision"`
	SenderID           string    `json:"sender_id"`
	SourceTimestamp    time.Time `json:"source_timestamp"`
	CreatedAt          time.Time `json:"created_at"`
	UpdatedAt          time.Time `json:"updated_at"`
}
type InboxBoard struct {
	Connections          []InboxConnection `json:"connections"`
	Items                []InboxItem       `json:"items"`
	PendingCount         int64             `json:"pending_count"`
	ClassificationStatus string            `json:"classification_status"`
	TransportStatus      string            `json:"transport_status"`
}
type InboxReceipt struct {
	ItemID    string `json:"item_id"`
	ReceiptID string `json:"receipt_id"`
	Duplicate bool   `json:"duplicate"`
	Conflict  bool   `json:"conflict"`
	Origin    string `json:"origin"`
}
type InboxVersion struct {
	ID          string          `json:"id"`
	Kind        string          `json:"kind"`
	RawHash     string          `json:"raw_hash"`
	ContentHash string          `json:"content_hash"`
	Text        string          `json:"text"`
	Metadata    json.RawMessage `json:"metadata"`
	CreatedAt   time.Time       `json:"created_at"`
}
type InboxEvent struct {
	ID        string    `json:"id"`
	Operation string    `json:"operation"`
	Actor     string    `json:"actor"`
	Outcome   string    `json:"outcome"`
	CreatedAt time.Time `json:"created_at"`
}
type InboxDetail struct {
	Item     InboxItem      `json:"item"`
	Versions []InboxVersion `json:"versions"`
	Events   []InboxEvent   `json:"events"`
}

const inboxConnectionSQL = `SELECT id,project_id,name,policy,status,created_at,last_received_at,received_count,COALESCE((SELECT jsonb_build_object('bot_id',b.bot_id,'username',b.username,'enabled',b.enabled,'verified_at',b.verified_at,'last_poll_at',b.last_poll_at,'last_delivery_at',b.last_delivery_at,'last_error',b.last_error,'error_code',b.error_code,'revision',b.revision) FROM inbox_bot_transports b WHERE b.connection_id=inbox_connections.id),'null') FROM inbox_connections`

func scanInboxConnection(row pgx.Row) (InboxConnection, error) {
	var c InboxConnection
	var raw, bot []byte
	err := row.Scan(&c.ID, &c.ProjectID, &c.Name, &raw, &c.Status, &c.CreatedAt, &c.LastReceivedAt, &c.ReceivedCount, &bot)
	if err == nil {
		err = json.Unmarshal(raw, &c.Policy)
	}
	if err == nil {
		err = json.Unmarshal(bot, &c.Bot)
	}
	c.TransportStatus = "unverified"
	if c.Bot != nil {
		c.TransportStatus = "verified_disabled"
		if c.Bot.Enabled {
			c.TransportStatus = "waiting_poll"
			if c.Bot.LastPollAt != nil && time.Since(*c.Bot.LastPollAt) < time.Minute && c.Bot.LastError == "" {
				c.TransportStatus = "polling"
			}
			if c.Bot.LastError != "" {
				c.TransportStatus = "needs_attention"
			}
		}
	}
	return c, err
}
func (s *Store) CreateInboxConnection(ctx context.Context, project string, in InboxConnectionInput) (InboxConnectionCreated, error) {
	var out InboxConnectionCreated
	if project == "" || strings.TrimSpace(in.Name) == "" || len(in.Name) > 120 || in.Key == "" || len(in.Key) > 128 || inbox.ValidatePolicy(in.Policy) != nil {
		return out, ErrInvalid
	}
	hash := alienHash(in)
	err := s.tx(ctx, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1,0))", "inbox-connection/"+OrganizationID(ctx)+"/"+in.Key); err != nil {
			return err
		}
		var id, oldHash string
		err := tx.QueryRow(ctx, "SELECT id,request_hash FROM inbox_connections WHERE operation_key=$1", in.Key).Scan(&id, &oldHash)
		if err == nil {
			out.Connection, err = scanInboxConnection(tx.QueryRow(ctx, inboxConnectionSQL+" WHERE id=$1 AND project_id=$2", id, project))
			if err != nil {
				return err
			}
			if oldHash != hash {
				return ErrConflict
			}
			return nil
		}
		if err != pgx.ErrNoRows {
			return err
		}
		if err = tx.QueryRow(ctx, "SELECT id FROM projects WHERE id=$1 AND status<>'archived'", project).Scan(&id); err != nil {
			return err
		}
		secret := make([]byte, 32)
		if _, err = rand.Read(secret); err != nil {
			return err
		}
		out.WebhookSecret = base64.RawURLEncoding.EncodeToString(secret)
		digest := sha256.Sum256([]byte(out.WebhookSecret))
		id = ID()
		_, err = tx.Exec(ctx, `INSERT INTO inbox_connections(id,project_id,name,policy,secret_hash,operation_key,request_hash) VALUES($1,$2,$3,$4,$5,$6,$7)`, id, project, strings.TrimSpace(in.Name), jsonBytes(in.Policy), digest[:], in.Key, hash)
		if err != nil {
			return err
		}
		out.Connection, err = scanInboxConnection(tx.QueryRow(ctx, inboxConnectionSQL+" WHERE id=$1", id))
		if err != nil {
			return err
		}
		return event(ctx, tx, "", "user", "inbox.connection.created", id, map[string]string{"project_id": project, "transport_status": "unverified"})
	})
	return out, err
}
func (s *Store) SetInboxConnectionStatus(ctx context.Context, project, id, status string) error {
	if status != "enabled" && status != "disabled" {
		return ErrInvalid
	}
	return s.tx(ctx, func(tx pgx.Tx) error {
		// Match polling's lock order: transport, then source connection.
		var locked string
		e := tx.QueryRow(ctx, "SELECT connection_id FROM inbox_bot_transports WHERE connection_id=$1 AND project_id=$2 FOR UPDATE", id, project).Scan(&locked)
		if e != nil && e != pgx.ErrNoRows {
			return e
		}

		tag, err := tx.Exec(ctx, "UPDATE inbox_connections SET status=$1 WHERE id=$2 AND project_id=$3 AND status<>$1", status, id, project)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			var exists bool
			if err = tx.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM inbox_connections WHERE id=$1 AND project_id=$2)", id, project).Scan(&exists); err != nil {
				return err
			}
			if !exists {
				return ErrNotFound
			}
			return nil
		}
		if status == "disabled" {
			if _, e := tx.Exec(ctx, "UPDATE inbox_bot_transports SET enabled=false,revision=revision+1,lease_key=NULL,lease_until=NULL WHERE connection_id=$1", id); e != nil {
				return e
			}
		}
		return event(ctx, tx, "", "user", "inbox.connection."+status, id, map[string]string{"project_id": project})
	})
}

// WebhookOrganization exposes only the organization after constant-time secret comparison.
func (s *Store) InboxWebhookOrganization(ctx context.Context, id, secret string) (string, error) {
	if len(id) != 32 || len(secret) < 32 || len(secret) > 256 {
		return "", ErrNotFound
	}
	var org string
	var expected []byte
	err := s.Pool.QueryRow(ctx, "SELECT organization_id,secret_hash FROM jarvis_inbox_webhook_identity($1)", id).Scan(&org, &expected)
	if err != nil && err != pgx.ErrNoRows {
		return "", err
	}
	if len(expected) != 32 {
		expected = make([]byte, 32)
	}
	digest := sha256.Sum256([]byte(secret))
	valid := subtle.ConstantTimeCompare(expected, digest[:])
	if err == pgx.ErrNoRows || valid != 1 || org == "" {
		return "", ErrNotFound
	}
	return org, nil
}
func canonicalInboxHash(raw []byte) (string, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var value any
	if err := dec.Decode(&value); err != nil {
		return "", ErrInvalid
	}
	normalized, err := json.Marshal(value)
	if err != nil {
		return "", ErrInvalid
	}
	hash := sha256.Sum256(normalized)
	return hex.EncodeToString(hash[:]), nil
}

// ReceiveInboxUpdate commits the source version, receipt, pending command and audit together.
// The command deliberately waits for the future classifier; no model result is invented.
func (s *Store) ReceiveInboxUpdate(ctx context.Context, project, connection string, raw []byte, origin string) (InboxReceipt, error) {
	out := InboxReceipt{Origin: origin}
	if len(raw) > 1<<20 || len(raw) == 0 || (origin != "manual_import" && origin != "telegram_webhook" && origin != "telegram_polling") {
		return out, ErrInvalid
	}
	requestHash, err := canonicalInboxHash(raw)
	if err != nil {
		return out, err
	}
	err = s.tx(ctx, func(tx pgx.Tx) error {
		return receiveInboxUpdateTx(ctx, tx, project, connection, raw, origin, requestHash, &out)
	})
	return out, err
}
func receiveInboxUpdateTx(ctx context.Context, tx pgx.Tx, project, connection string, raw []byte, origin, requestHash string, out *InboxReceipt) error {
	c, err := scanInboxConnection(tx.QueryRow(ctx, inboxConnectionSQL+" WHERE id=$1 AND ($2='' OR project_id=$2) FOR UPDATE", connection, project))
	if err != nil {
		return err
	}
	if c.Status != "enabled" {
		return ErrConflict
	}
	m, err := inbox.Normalize(raw, c.Policy)
	if errors.Is(err, inbox.ErrDenied) {
		return ErrInboxDenied
	}
	if err != nil {
		return ErrInvalid
	}
	var oldHash string
	err = tx.QueryRow(ctx, "SELECT id,item_id,request_hash,origin FROM inbox_deliveries WHERE connection_id=$1 AND update_id=$2", connection, m.UpdateID).Scan(&out.ReceiptID, &out.ItemID, &oldHash, &out.Origin)
	if err == nil {
		out.Duplicate = true
		out.Conflict = oldHash != requestHash
		if !out.Conflict {
			return nil
		}
		// One durable conflict event per conflicting body; preserve the original source.
		return appendInboxEvent(ctx, tx, out.ItemID, "delivery.conflict", "conflict/"+out.ReceiptID+"/"+requestHash, "conflict")
	}
	if err != pgx.ErrNoRows {
		return err
	}
	id, version := ID(), ID()
	timestamp := m.SentAt
	if m.EditedAt != nil {
		timestamp = *m.EditedAt
	}
	err = tx.QueryRow(ctx, "SELECT id FROM inbox_items WHERE connection_id=$1 AND chat_id=$2 AND message_id=$3", connection, m.ChatID, m.MessageID).Scan(&id)
	if err == pgx.ErrNoRows {
		id = ID()
		_, err = tx.Exec(ctx, `INSERT INTO inbox_items(id,project_id,connection_id,chat_id,message_id,text,source_chat_id,source_url,kind,origin,latest_version_id,source_timestamp) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12)`, id, c.ProjectID, connection, m.ChatID, m.MessageID, m.Text, m.SourceChatID, m.SourceURL, m.Kind, origin, version, timestamp)
	}
	if err != nil {
		return err
	}
	rawDigest := sha256.Sum256(raw)
	_, err = tx.Exec(ctx, `INSERT INTO inbox_versions(id,item_id,update_id,kind,text,raw_payload,raw_hash,content_hash,request_hash,source_timestamp,metadata) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)`, version, id, m.UpdateID, m.Kind, m.Text, raw, hex.EncodeToString(rawDigest[:]), m.ContentHash, requestHash, timestamp, jsonBytes(map[string]any{"source_url": m.SourceURL, "source_chat_id": m.SourceChatID, "sender_id": m.SenderID, "sent_at": m.SentAt, "edited_at": m.EditedAt}))
	if err != nil {
		return err
	}
	// A delayed old edit remains in history but cannot replace a newer source timestamp.
	_, err = tx.Exec(ctx, `UPDATE inbox_items SET text=$2,source_chat_id=$3,source_url=$4,kind=$5,latest_version_id=$6,source_timestamp=$7,updated_at=now(),sender_id=$9 WHERE id=$1 AND (source_timestamp<$7 OR (source_timestamp=$7 AND (SELECT update_id FROM inbox_versions v WHERE v.id=inbox_items.latest_version_id)<=$8))`, id, m.Text, m.SourceChatID, m.SourceURL, m.Kind, version, timestamp, m.UpdateID, m.SenderID)
	if err != nil {
		return err
	}
	out.ItemID = id
	out.ReceiptID = ID()
	_, err = tx.Exec(ctx, `INSERT INTO inbox_deliveries(id,connection_id,update_id,item_id,version_id,request_hash,origin) VALUES($1,$2,$3,$4,$5,$6,$7)`, out.ReceiptID, connection, m.UpdateID, id, version, requestHash, origin)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, "UPDATE inbox_connections SET last_received_at=now(),received_count=received_count+1 WHERE id=$1", connection)
	if err != nil {
		return err
	}
	if err = appendInboxEvent(ctx, tx, id, "source.received", "received/"+out.ReceiptID, "saved"); err != nil {
		return err
	}
	return event(ctx, tx, "", "user", "inbox.source.received", id, map[string]string{"project_id": c.ProjectID, "connection_id": connection, "receipt_id": out.ReceiptID, "origin": origin, "status": "saved"})
}

func appendInboxEvent(ctx context.Context, tx pgx.Tx, item, operation, key, outcome string) error {
	_, err := tx.Exec(ctx, `INSERT INTO inbox_events(id,item_id,operation,operation_key,actor,outcome) VALUES($1,$2,$3,$4,$5,$6) ON CONFLICT(organization_id,operation_key) DO NOTHING`, ID(), item, operation, key, auditActor(ctx, "user"), outcome)
	return err
}

const inboxItemSQL = `SELECT i.id,i.connection_id,i.chat_id,i.message_id::text,i.text,i.source_chat_id,i.source_url,i.kind,i.origin,i.status,i.latest_version_id,(SELECT count(*) FROM inbox_versions v WHERE v.item_id=i.id)::int,i.created_at,i.updated_at,i.tags,i.annotation_revision,i.sender_id,i.source_timestamp FROM inbox_items i`

func scanInboxItem(row pgx.Row) (InboxItem, error) {
	var i InboxItem
	var tags []byte
	err := row.Scan(&i.ID, &i.ConnectionID, &i.ChatID, &i.MessageID, &i.Text, &i.SourceChatID, &i.SourceURL, &i.Kind, &i.Origin, &i.Status, &i.LatestVersionID, &i.VersionCount, &i.CreatedAt, &i.UpdatedAt, &tags, &i.AnnotationRevision, &i.SenderID, &i.SourceTimestamp)
	if err == nil {
		err = json.Unmarshal(tags, &i.Tags)
	}
	return i, err
}
func (s *Store) Inbox(ctx context.Context, project string) (InboxBoard, error) {
	out := InboxBoard{Connections: []InboxConnection{}, Items: []InboxItem{}, ClassificationStatus: "not_implemented", TransportStatus: "unverified"}
	err := s.tx(ctx, func(tx pgx.Tx) error {
		var id string
		if err := tx.QueryRow(ctx, "SELECT id FROM projects WHERE id=$1", project).Scan(&id); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, inboxConnectionSQL+" WHERE project_id=$1 ORDER BY created_at DESC LIMIT 100", project)
		if err != nil {
			return err
		}
		for rows.Next() {
			c, e := scanInboxConnection(rows)
			if e != nil {
				rows.Close()
				return e
			}
			out.Connections = append(out.Connections, c)
			if c.TransportStatus == "polling" {
				out.TransportStatus = "polling"
			} else if out.TransportStatus == "unverified" && c.Bot != nil {
				out.TransportStatus = c.TransportStatus
			}
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return err
		}
		rows, err = tx.Query(ctx, inboxItemSQL+" WHERE i.project_id=$1 ORDER BY i.created_at DESC,i.id DESC LIMIT 100", project)
		if err != nil {
			return err
		}
		for rows.Next() {
			i, e := scanInboxItem(rows)
			if e != nil {
				rows.Close()
				return e
			}
			out.Items = append(out.Items, i)
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return err
		}
		return tx.QueryRow(ctx, "SELECT count(*) FROM inbox_items WHERE project_id=$1 AND status='pending_classification'", project).Scan(&out.PendingCount)
	})
	return out, err
}
func (s *Store) InboxItem(ctx context.Context, project, id string) (InboxDetail, error) {
	out := InboxDetail{Versions: []InboxVersion{}, Events: []InboxEvent{}}
	err := s.tx(ctx, func(tx pgx.Tx) error {
		var err error
		out.Item, err = scanInboxItem(tx.QueryRow(ctx, inboxItemSQL+" WHERE i.project_id=$1 AND i.id=$2", project, id))
		if err != nil {
			return err
		}
		rows, err := tx.Query(ctx, "SELECT id,kind,raw_hash,content_hash,text,created_at,metadata FROM inbox_versions WHERE item_id=$1 ORDER BY created_at,id LIMIT 100", id)
		if err != nil {
			return err
		}
		for rows.Next() {
			var v InboxVersion
			if err = rows.Scan(&v.ID, &v.Kind, &v.RawHash, &v.ContentHash, &v.Text, &v.CreatedAt, &v.Metadata); err != nil {
				rows.Close()
				return err
			}
			out.Versions = append(out.Versions, v)
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return err
		}
		rows, err = tx.Query(ctx, "SELECT id,operation,actor,outcome,created_at FROM inbox_events WHERE item_id=$1 ORDER BY created_at,id LIMIT 100", id)
		if err != nil {
			return err
		}
		for rows.Next() {
			var e InboxEvent
			if err = rows.Scan(&e.ID, &e.Operation, &e.Actor, &e.Outcome, &e.CreatedAt); err != nil {
				rows.Close()
				return err
			}
			out.Events = append(out.Events, e)
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return err
		}
		return inboxActivityTx(ctx, tx, project, "view", id, out.Item.Origin == "telegram_polling")
	})
	return out, err
}
