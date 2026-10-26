package state

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5"
	"paro/internal/broker"
	"strings"
	"time"
)

const brokerConnectionSource = "investment-market-broker-connection/v1"
const brokerSyncReuseSource = "investment-market-broker-sync-reuse/v1"
const brokerSyncSource = "investment-market-broker-sync/v1"
const brokerDisconnectSource = "investment-market-broker-disconnect/v1"

type BrokerConnection struct {
	ID  string `json:"id"`
	Ref string `json:"ref"`
	broker.Spec
	Label               string      `json:"label"`
	CredentialID        string      `json:"credential_id"`
	CredentialStatus    string      `json:"credential_status"`
	CredentialUpdatedAt time.Time   `json:"credential_updated_at"`
	CreatedAt           time.Time   `json:"created_at"`
	Disconnected        bool        `json:"disconnected"`
	Latest              *BrokerSync `json:"latest"`
	LastGood            *BrokerSync `json:"last_good"`
}
type BrokerSync struct {
	ID           string            `json:"id"`
	Ref          string            `json:"ref"`
	ConnectionID string            `json:"connection_id"`
	CheckedAt    time.Time         `json:"checked_at"`
	Status       string            `json:"status"`
	RetryAfter   int               `json:"retry_after"`
	Portfolio    *broker.Portfolio `json:"portfolio"`
}

func (s *Store) CreateBrokerConnection(ctx context.Context, project, key string, c BrokerConnection) (BrokerConnection, error) {
	if !c.Spec.Valid() || strings.TrimSpace(c.Label) == "" || len(c.Label) > 100 || c.CredentialID == "" || c.CredentialStatus != "" || !c.CredentialUpdatedAt.IsZero() || c.ID != "" || c.Ref != "" || c.Disconnected || c.Latest != nil || c.LastGood != nil || !c.CreatedAt.IsZero() {
		return c, ErrInvalid
	}

	// Resolve committed submissions before consulting mutable credential status.
	prior, _, raw, err := s.marketDelivery(ctx, project, brokerConnectionSource, key)
	if err == nil {
		var saved BrokerConnection
		if json.Unmarshal(raw, &saved) != nil {
			return c, ErrInvalid
		}
		if saved.Spec != c.Spec || saved.Label != c.Label || saved.CredentialID != c.CredentialID {
			return c, ErrConflict
		}
		return s.BrokerConnection(ctx, project, prior)
	}
	if !errors.Is(err, ErrNotFound) {
		return c, err
	}
	provider, _, _, _, err := s.CredentialIdentity(ctx, c.CredentialID)
	if err != nil {
		return c, err
	}
	if provider != c.Spec.CredentialProvider() {
		return c, ErrInvalid
	}
	id, _, err := s.saveMarketInput(ctx, project, brokerConnectionSource, "Broker connection · "+c.Label, key, c)
	if err != nil {
		return c, err
	}
	return s.BrokerConnection(ctx, project, id)
}
func (s *Store) BrokerConnections(ctx context.Context, project string) ([]BrokerConnection, error) {
	if _, err := s.Project(ctx, project); err != nil {
		return nil, err
	}
	out := []BrokerConnection{}
	err := s.tx(ctx, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT id,ref,created_at,brief->>'content' FROM work_items WHERE project_id=$1 AND kind='input' AND brief->>'source'=$2 ORDER BY created_at DESC,id DESC LIMIT 100`, project, brokerConnectionSource)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var c BrokerConnection
			var raw []byte
			if err = rows.Scan(&c.ID, &c.Ref, &c.CreatedAt, &raw); err != nil {
				return err
			}
			var saved BrokerConnection
			if json.Unmarshal(raw, &saved) != nil {
				return ErrInvalid
			}
			saved.ID = c.ID
			saved.Ref = c.Ref
			saved.CreatedAt = c.CreatedAt
			out = append(out, saved)
		}
		return rows.Err()
	})
	if err != nil {
		return nil, err
	}
	for i := range out {
		if err = s.brokerState(ctx, project, &out[i]); err != nil {
			return nil, err
		}
	}
	return out, nil
}
func (s *Store) BrokerConnection(ctx context.Context, project, id string) (BrokerConnection, error) {
	_, ref, created, raw, err := s.marketInputByID(ctx, project, brokerConnectionSource, id)
	var c BrokerConnection
	if err != nil {
		return c, err
	}
	if json.Unmarshal(raw, &c) != nil {
		return c, ErrInvalid
	}
	c.ID = id
	c.Ref = ref
	c.CreatedAt = created
	err = s.brokerState(ctx, project, &c)
	return c, err
}
func (s *Store) brokerState(ctx context.Context, project string, c *BrokerConnection) error {
	raw, err := s.CredentialMetadata(ctx, c.CredentialID)
	if err != nil && !errors.Is(err, ErrNotFound) {
		return err
	}
	c.CredentialStatus = "revoked"
	if err == nil {
		var v struct {
			Status    string    `json:"status"`
			UpdatedAt time.Time `json:"updated_at"`
		}
		if json.Unmarshal(raw, &v) != nil {
			return ErrInvalid
		}
		c.CredentialStatus = v.Status
		c.CredentialUpdatedAt = v.UpdatedAt
	}
	return s.tx(ctx, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM work_items WHERE project_id=$1 AND brief->>'source'=$2 AND (brief->>'content')::jsonb->>'connection_id'=$3)`, project, brokerDisconnectSource, c.ID).Scan(&c.Disconnected); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, `SELECT id,ref,brief->>'content' FROM work_items WHERE project_id=$1 AND brief->>'source'=$2 AND (brief->>'content')::jsonb->>'connection_id'=$3 AND id IN (SELECT DISTINCT ON ((brief->>'content')::jsonb->>'status') id FROM work_items WHERE project_id=$1 AND brief->>'source'=$2 AND (brief->>'content')::jsonb->>'connection_id'=$3 ORDER BY (brief->>'content')::jsonb->>'status', created_at DESC,id DESC) ORDER BY created_at DESC,id DESC`, project, brokerSyncSource, c.ID)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var v BrokerSync
			var id, ref string
			var raw []byte
			if err = rows.Scan(&id, &ref, &raw); err != nil {
				return err
			}
			if json.Unmarshal(raw, &v) != nil {
				return ErrInvalid
			}
			v.ID = id
			v.Ref = ref
			if c.Latest == nil {
				c.Latest = &v
			}
			if v.Status == "connected" && c.LastGood == nil {
				c.LastGood = &v
			}
		}
		return rows.Err()
	})
}
func (s *Store) BrokerSyncDelivery(ctx context.Context, project, id, key string) (*BrokerSync, error) {
	record, ref, raw, err := s.marketDelivery(ctx, project, brokerSyncSource, key)
	if errors.Is(err, ErrConflict) {
		_, _, alias, e := s.marketDelivery(ctx, project, brokerSyncReuseSource, key)
		if e != nil {
			return nil, e
		}
		var link struct {
			ConnectionID string `json:"connection_id"`
			SyncID       string `json:"sync_id"`
		}
		if json.Unmarshal(alias, &link) != nil {
			return nil, ErrInvalid
		}
		if link.ConnectionID != id {
			return nil, ErrConflict
		}
		record, ref, _, raw, err = s.marketInputByID(ctx, project, brokerSyncSource, link.SyncID)
	}

	if errors.Is(err, ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var v BrokerSync
	if json.Unmarshal(raw, &v) != nil {
		return nil, ErrInvalid
	}
	if v.ConnectionID != id {
		return nil, ErrConflict
	}
	v.ID = record
	v.Ref = ref
	return &v, nil
}

// Record a cache-delivery reference, not another financial snapshot. Retries
// of this operation key keep returning the original observation after expiry.
func (s *Store) ReuseBrokerSync(ctx context.Context, project, key string, v *BrokerSync) error {
	if v == nil || v.ID == "" || v.ConnectionID == "" {
		return ErrInvalid
	}
	_, _, _, raw, err := s.marketInputByID(ctx, project, brokerSyncSource, v.ID)
	if err != nil {
		return err
	}
	var saved BrokerSync
	if json.Unmarshal(raw, &saved) != nil {
		return ErrInvalid
	}
	if saved.ConnectionID != v.ConnectionID {
		return ErrConflict
	}
	_, _, err = s.saveMarketInput(ctx, project, brokerSyncReuseSource, "Broker saved snapshot delivered", key, map[string]string{"connection_id": v.ConnectionID, "sync_id": v.ID})
	return err
}
func (s *Store) SaveBrokerSync(ctx context.Context, project, key string, v BrokerSync) (*BrokerSync, error) {
	c, err := s.BrokerConnection(ctx, project, v.ConnectionID)
	if err != nil {
		return nil, err
	}
	if c.Disconnected {
		return nil, ErrConflict
	}
	if v.ID != "" || v.Ref != "" || v.CheckedAt.IsZero() || v.RetryAfter < 0 || v.RetryAfter > 3600 {
		return nil, ErrInvalid
	}
	switch v.Status {
	case "connected":
		if v.Portfolio == nil || !v.Portfolio.Valid() {
			return nil, ErrInvalid
		}
	case "authentication_failed", "permission_denied", "rate_limited", "unavailable", "timeout", "invalid_response", "redirect_blocked", "credential_revoked", "policy_blocked", "vault_unavailable", "credential_changed":
		if v.Portfolio != nil {
			return nil, ErrInvalid
		}
	default:
		return nil, ErrInvalid
	}
	id, ref, err := s.saveMarketInput(ctx, project, brokerSyncSource, "Broker sync · "+c.Label, key, v)
	if err != nil {
		return nil, err
	}
	v.ID = id
	v.Ref = ref
	return &v, nil
}
func (s *Store) DisconnectBroker(ctx context.Context, project, id, key string) (BrokerConnection, error) {
	c, err := s.BrokerConnection(ctx, project, id)
	if err != nil {
		return c, err
	}
	_, _, err = s.saveMarketInput(ctx, project, brokerDisconnectSource, "Broker disconnected · "+c.Label, key, map[string]string{"connection_id": id})
	if err != nil {
		return c, err
	}
	return s.BrokerConnection(ctx, project, id)
}

// Serialize sync and disconnect across API replicas. A dedicated session is
// removed from the shared pool, so network I/O cannot exhaust repository slots.
// Competing operations fail promptly; closing the session releases its lock.
func (s *Store) WithBrokerLock(ctx context.Context, id string, fn func() error) error {
	borrowed, err := s.Pool.Acquire(ctx)
	if err != nil {
		return err
	}
	conn := borrowed.Hijack()
	defer func() {
		cleanup, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_ = conn.Close(cleanup)
	}()
	key := "broker:" + OrganizationID(ctx) + ":" + id
	var locked bool
	if err = conn.QueryRow(ctx, "SELECT pg_try_advisory_lock(hashtextextended($1,0))", key).Scan(&locked); err != nil {
		return err
	}
	if !locked {
		return &Conflict{Message: "A broker sync or disconnect is already in progress. Reload saved status before retrying."}
	}
	return fn()
}
