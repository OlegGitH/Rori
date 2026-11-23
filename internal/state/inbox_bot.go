package state

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"paro/internal/inbox"
)

type InboxBotMetadata struct {
	BotID          string     `json:"bot_id"`
	Username       string     `json:"username"`
	Enabled        bool       `json:"enabled"`
	Revision       int        `json:"revision"`
	VerifiedAt     time.Time  `json:"verified_at"`
	LastPollAt     *time.Time `json:"last_poll_at"`
	LastDeliveryAt *time.Time `json:"last_delivery_at"`
	LastError      string     `json:"last_error"`
	ErrorCode      string     `json:"error_code"`
}
type InboxBotSecret struct {
	ConnectionID, ProjectID, BotID, Username string
	Ciphertext, Nonce                        []byte
	KeyVersion, Revision                     int
}
type InboxPollClaim struct {
	InboxBotSecret
	Lease  string
	Offset int64
	Policy inbox.Policy
}

func (s *Store) SaveInboxBot(ctx context.Context, project, connection, token string, bot inbox.BotInfo, cipher, nonce []byte, keyVersion int) (InboxConnection, error) {
	if !inbox.ValidBotToken(token) || bot.ID == "" || bot.Username == "" || len(cipher) == 0 || len(nonce) == 0 {
		return InboxConnection{}, ErrInvalid
	}
	hash := sha256.Sum256([]byte(token))
	e := s.tx(ctx, func(tx pgx.Tx) error {
		var locked string
		e := tx.QueryRow(ctx, "SELECT connection_id FROM inbox_bot_transports WHERE connection_id=$1 AND project_id=$2 FOR UPDATE", connection, project).Scan(&locked)
		if e != nil && e != pgx.ErrNoRows {
			return e
		}
		var found string
		if e := tx.QueryRow(ctx, "SELECT id FROM inbox_connections WHERE id=$1 AND project_id=$2 FOR UPDATE", connection, project).Scan(&found); e != nil {
			return e
		}
		var id string
		var oldHash []byte
		e = tx.QueryRow(ctx, "SELECT bot_id,token_hash FROM inbox_bot_transports WHERE connection_id=$1 FOR UPDATE", connection).Scan(&id, &oldHash)
		if e == nil {
			if id != bot.ID {
				return fmt.Errorf("%w: use a new connection for a different bot", ErrConflict)
			}
			if string(oldHash) == string(hash[:]) {
				return nil
			}
			_, e = tx.Exec(ctx, "UPDATE inbox_bot_transports SET username=$2,ciphertext=$3,nonce=$4,key_version=$5,token_hash=$6,enabled=false,revision=revision+1,lease_key=NULL,lease_until=NULL,last_error='',error_code='',verified_at=now(),updated_at=now() WHERE connection_id=$1", connection, bot.Username, cipher, nonce, keyVersion, hash[:])
		} else if errors.Is(e, pgx.ErrNoRows) {
			_, e = tx.Exec(ctx, "INSERT INTO inbox_bot_transports(connection_id,project_id,bot_id,username,ciphertext,nonce,key_version,token_hash,created_by) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9)", connection, project, bot.ID, bot.Username, cipher, nonce, keyVersion, hash[:], actorUserID(ctx))
		}
		if e != nil {
			return e
		}
		return event(ctx, tx, "", "user", "inbox.bot.verified", connection, map[string]string{"project_id": project, "bot_id": bot.ID, "username": bot.Username, "status": "verified_disabled"})
	})
	if e != nil {
		return InboxConnection{}, e
	}
	return s.InboxConnection(ctx, project, connection)
}
func (s *Store) InboxConnection(ctx context.Context, project, id string) (InboxConnection, error) {
	var out InboxConnection
	e := s.tx(ctx, func(tx pgx.Tx) error {
		var e error
		out, e = scanInboxConnection(tx.QueryRow(ctx, inboxConnectionSQL+" WHERE id=$1 AND project_id=$2", id, project))
		return e
	})
	return out, e
}
func (s *Store) InboxBotSecret(ctx context.Context, project, connection string) (InboxBotSecret, error) {
	var out InboxBotSecret
	e := s.tx(ctx, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, "SELECT b.connection_id,b.project_id,b.bot_id,b.username,b.ciphertext,b.nonce,b.key_version,b.revision FROM inbox_bot_transports b JOIN inbox_connections c ON c.organization_id=b.organization_id AND c.id=b.connection_id WHERE b.connection_id=$1 AND b.project_id=$2", connection, project).Scan(&out.ConnectionID, &out.ProjectID, &out.BotID, &out.Username, &out.Ciphertext, &out.Nonce, &out.KeyVersion, &out.Revision)
	})
	return out, e
}
func (s *Store) SetInboxBotEnabled(ctx context.Context, project, id string, enabled bool, revision int) (InboxConnection, error) {
	if revision < 1 {
		return InboxConnection{}, ErrInvalid
	}
	e := s.tx(ctx, func(tx pgx.Tx) error {
		var r int
		var current bool
		if e := tx.QueryRow(ctx, "SELECT b.revision,b.enabled FROM inbox_bot_transports b JOIN inbox_connections c ON c.organization_id=b.organization_id AND c.id=b.connection_id WHERE b.connection_id=$1 AND b.project_id=$2 AND c.status='enabled' FOR UPDATE OF b", id, project).Scan(&r, &current); e != nil {
			return e
		}
		if r != revision {
			return ErrConflict
		}
		if current == enabled {
			return nil
		}
		if _, e := tx.Exec(ctx, "UPDATE inbox_bot_transports SET enabled=$2,revision=revision+1,lease_key=NULL,lease_until=NULL,next_poll_at=now(),last_error='',error_code='',updated_at=now() WHERE connection_id=$1", id, enabled); e != nil {
			return e
		}
		return event(ctx, tx, "", "user", "inbox.bot.polling_changed", id, map[string]any{"project_id": project, "enabled": enabled})
	})
	if e != nil {
		return InboxConnection{}, e
	}
	return s.InboxConnection(ctx, project, id)
}
func (s *Store) ClaimInboxPoll(ctx context.Context) (*InboxPollClaim, error) {
	var out InboxPollClaim
	empty := false
	e := s.tx(ctx, func(tx pgx.Tx) error {
		out.Lease = ID()
		var policy []byte
		e := tx.QueryRow(ctx, `SELECT b.connection_id,b.project_id,b.bot_id,b.username,b.ciphertext,b.nonce,b.key_version,b.revision,b.next_offset,c.policy FROM inbox_bot_transports b JOIN inbox_connections c ON c.organization_id=b.organization_id AND c.id=b.connection_id JOIN projects p ON p.organization_id=b.organization_id AND p.id=b.project_id JOIN organizations o ON o.id=b.organization_id WHERE b.enabled AND c.status='enabled' AND p.status<>'archived' AND o.status='active' AND b.next_poll_at<=now() AND (b.lease_until IS NULL OR b.lease_until<=now()) ORDER BY b.next_poll_at,b.connection_id LIMIT 1 FOR UPDATE OF b SKIP LOCKED`).Scan(&out.ConnectionID, &out.ProjectID, &out.BotID, &out.Username, &out.Ciphertext, &out.Nonce, &out.KeyVersion, &out.Revision, &out.Offset, &policy)
		if e == pgx.ErrNoRows {
			empty = true
			return nil
		}
		if e != nil {
			return e
		}
		if e = json.Unmarshal(policy, &out.Policy); e != nil {
			return e
		}
		_, e = tx.Exec(ctx, "UPDATE inbox_bot_transports SET lease_key=$2,lease_until=now()+interval '30 seconds' WHERE connection_id=$1", out.ConnectionID, out.Lease)
		return e
	})
	if empty {
		return nil, e
	}
	return &out, e
}
func validateInboxPoll(ctx context.Context, tx pgx.Tx, claim InboxPollClaim) error {
	var valid bool
	e := tx.QueryRow(ctx, "SELECT enabled AND lease_key=$2 AND lease_until>now() AND revision=$3 FROM inbox_bot_transports WHERE connection_id=$1 FOR UPDATE", claim.ConnectionID, claim.Lease, claim.Revision).Scan(&valid)
	if e != nil {
		return e
	}
	if !valid {
		return ErrConflict
	}
	return nil
}
func (s *Store) ReceiveInboxPollUpdate(ctx context.Context, claim InboxPollClaim, raw []byte) (InboxReceipt, error) {
	out := InboxReceipt{Origin: "telegram_polling"}
	id, e := inbox.UpdateID(raw)
	if e != nil {
		return out, ErrInvalid
	}
	hash, e := canonicalInboxHash(raw)
	if e != nil {
		return out, e
	}
	e = s.tx(ctx, func(tx pgx.Tx) error {
		if e := validateInboxPoll(ctx, tx, claim); e != nil {
			return e
		}
		var status string
		if e := tx.QueryRow(ctx, "SELECT status FROM inbox_connections WHERE id=$1 AND project_id=$2 FOR UPDATE", claim.ConnectionID, claim.ProjectID).Scan(&status); e != nil {
			return e
		}
		if status != "enabled" {
			return ErrConflict
		}
		m, normalization := inbox.Normalize(raw, claim.Policy)
		reason := ""
		switch {
		case errors.Is(normalization, inbox.ErrDenied):
			reason = "source_denied"
		case errors.Is(normalization, inbox.ErrUnsupported):
			reason = "unsupported_update"
		case normalization != nil:
			reason = "invalid_update"
		default:
			command := strings.Fields(m.Text)
			if len(command) > 0 && slices.Contains([]string{"/start", "/help", "/privacy"}, strings.Split(command[0], "@")[0]) {
				reason = "ignored_command"
			}
		}
		if reason != "" {
			tag, e := tx.Exec(ctx, "INSERT INTO inbox_rejections(id,connection_id,update_id,request_hash,reason) VALUES($1,$2,$3,$4,$5) ON CONFLICT(organization_id,connection_id,update_id,request_hash) DO NOTHING", ID(), claim.ConnectionID, id, hash, reason)
			if e != nil {
				return e
			}
			if tag.RowsAffected() > 0 {
				if e = event(ctx, tx, "", "system", "inbox.delivery.skipped", claim.ConnectionID, map[string]any{"update_id": fmt.Sprint(id), "reason": reason}); e != nil {
					return e
				}
			}
		} else {
			if e := receiveInboxUpdateTx(ctx, tx, claim.ProjectID, claim.ConnectionID, raw, "telegram_polling", hash, &out); e != nil {
				return e
			}
		}
		_, e := tx.Exec(ctx, "UPDATE inbox_bot_transports SET next_offset=GREATEST(next_offset,$2),last_delivery_at=CASE WHEN $3 THEN clock_timestamp() ELSE last_delivery_at END WHERE connection_id=$1", claim.ConnectionID, id+1, out.ItemID != "")
		return e
	})
	return out, e
}
func (s *Store) FinishInboxPoll(ctx context.Context, claim InboxPollClaim, code string, delay time.Duration, terminal bool) error {
	if delay < 15*time.Second {
		delay = 15 * time.Second
	}
	if delay > 24*time.Hour {
		delay = 24 * time.Hour
	}
	return s.tx(ctx, func(tx pgx.Tx) error {
		if e := validateInboxPoll(ctx, tx, claim); e != nil {
			return e
		}
		message := ""
		if code != "" {
			message = "Telegram polling unavailable; inspect connection status and reconnect if required"
		}
		_, e := tx.Exec(ctx, "UPDATE inbox_bot_transports SET lease_key=NULL,lease_until=NULL,last_poll_at=CASE WHEN $2='' THEN clock_timestamp() ELSE last_poll_at END,last_error=$3,error_code=$2,enabled=CASE WHEN $4 THEN false ELSE enabled END,next_poll_at=clock_timestamp()+make_interval(secs=>$5),updated_at=now() WHERE connection_id=$1", claim.ConnectionID, code, message, terminal, int(delay.Seconds()))
		if e != nil {
			return e
		}
		if code != "" {
			return event(ctx, tx, "", "system", "inbox.bot.waiting", claim.ConnectionID, map[string]any{"code": code, "terminal": terminal})
		}
		return nil
	})
}
func SortInboxUpdates(updates []json.RawMessage) error {
	ids := map[string]int64{}
	for _, raw := range updates {
		id, e := inbox.UpdateID(raw)
		if e != nil {
			return e
		}
		ids[string(raw)] = id
	}
	sort.SliceStable(updates, func(i, j int) bool { return ids[string(updates[i])] < ids[string(updates[j])] })
	return nil
}
