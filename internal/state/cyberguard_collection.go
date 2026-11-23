package state

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	cg "paro/internal/cyberguard"
)

func cgInvalid(err error) error {
	if err != nil {
		return fmt.Errorf("%w: %v", ErrInvalid, err)
	}
	return nil
}
func cgAssetsTx(ctx context.Context, tx pgx.Tx, ids []string) error {
	seen := map[string]bool{}
	for _, id := range ids {
		if id == "" || seen[id] {
			return ErrInvalid
		}
		seen[id] = true
		var found string
		if err := tx.QueryRow(ctx, "SELECT id FROM protected_assets WHERE id=$1 AND status='active'", id).Scan(&found); err != nil {
			return err
		}
	}
	return nil
}

func cgProjectTx(ctx context.Context, tx pgx.Tx, id string) error {
	var found string
	return tx.QueryRow(ctx, "SELECT id FROM projects WHERE id=$1", id).Scan(&found)
}

const collectorColumns = "id,ref,project_id,asset_id,name,vendor,heartbeat_seconds,status,last_sequence,last_seen,last_event_at,last_error,created_at"

func scanCollector(row pgx.Row) (cg.Collector, error) {
	var c cg.Collector
	err := row.Scan(&c.ID, &c.Ref, &c.ProjectID, &c.AssetID, &c.Name, &c.Vendor, &c.HeartbeatSeconds, &c.Status, &c.LastSequence, &c.LastSeen, &c.LastEventAt, &c.LastError, &c.CreatedAt)
	return c, err
}
func (s *Store) CreateCyberCollector(ctx context.Context, in cg.CollectorInput) (cg.Collector, error) {
	if err := in.Validate(); err != nil {
		return cg.Collector{}, cgInvalid(err)
	}
	var secret [32]byte
	if _, err := rand.Read(secret[:]); err != nil {
		return cg.Collector{}, err
	}
	token := "jv_col_" + base64.RawURLEncoding.EncodeToString(secret[:])
	digest := sha256.Sum256([]byte(token))
	var out cg.Collector
	err := s.tx(ctx, func(tx pgx.Tx) error {
		if err := cgProjectTx(ctx, tx, in.ProjectID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1,16))", OrganizationID(ctx)); err != nil {
			return err
		}
		if err := cgAssetsTx(ctx, tx, []string{in.AssetID}); err != nil {
			return err
		}
		id := ID()
		var count int
		if err := tx.QueryRow(ctx, "SELECT count(*) FROM cg_collectors WHERE status='active'").Scan(&count); err != nil {
			return err
		}
		if count >= 100 {
			return ErrConflict
		}
		if _, err := tx.Exec(ctx, `INSERT INTO cg_collectors(id,project_id,asset_id,name,vendor,heartbeat_seconds,token_hash,created_by) VALUES($1,$2,$3,$4,$5,$6,$7,$8)`, id, in.ProjectID, in.AssetID, in.Name, in.Vendor, in.HeartbeatSeconds, digest[:], auditActor(ctx, "user")); err != nil {
			return err
		}
		var err error
		out, err = scanCollector(tx.QueryRow(ctx, "SELECT "+collectorColumns+" FROM cg_collectors WHERE id=$1", id))
		if err != nil {
			return err
		}
		return event(ctx, tx, "", "user", "cyberguard.collector.created", id, map[string]string{"asset_id": in.AssetID, "vendor": in.Vendor})
	})
	if err == nil && in.Vendor != "native" {
		out.Token = token
	}
	return out, err
}
func (s *Store) CyberCollectors(ctx context.Context, project string) ([]cg.Collector, error) {
	out := []cg.Collector{}
	err := s.tx(ctx, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, "SELECT "+collectorColumns+" FROM cg_collectors WHERE ($1='' OR project_id=$1) ORDER BY created_at DESC,id LIMIT 200", project)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			row, e := scanCollector(rows)
			if e != nil {
				return e
			}
			out = append(out, row)
		}
		return rows.Err()
	})
	return out, err
}
func (s *Store) RevokeCyberCollector(ctx context.Context, id string) error {
	return s.tx(ctx, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, "UPDATE cg_collectors SET status='revoked' WHERE id=$1 AND status='active'", id)
		if err != nil {
			return err
		}
		if tag.RowsAffected() != 1 {
			return ErrNotFound
		}
		return event(ctx, tx, "", "user", "cyberguard.collector.revoked", id, map[string]any{})
	})
}
func (s *Store) AuthenticateCyberCollector(ctx context.Context, token string) (string, string, error) {
	if len(token) < 32 || len(token) > 128 {
		return "", "", ErrNotFound
	}
	hash := sha256.Sum256([]byte(token))
	var org, id string
	err := s.Pool.QueryRow(ctx, "SELECT organization_id,id FROM jarvis_cg_collector_identity($1)", hash[:]).Scan(&org, &id)
	return org, id, normalize(err)
}

const observationColumns = "id,ref,project_id,asset_id,COALESCE(collector_id,''),source_id,kind,severity,summary,attributes,synthetic,content_hash,occurred_at,received_at"

func scanObservation(row pgx.Row) (cg.Observation, error) {
	var o cg.Observation
	var raw []byte
	err := row.Scan(&o.ID, &o.Ref, &o.ProjectID, &o.AssetID, &o.CollectorID, &o.SourceID, &o.Kind, &o.Severity, &o.Summary, &raw, &o.Synthetic, &o.Hash, &o.OccurredAt, &o.ReceivedAt)
	if err == nil {
		err = json.Unmarshal(raw, &o.Attributes)
	}
	return o, err
}
func (s *Store) IngestCyberBatch(ctx context.Context, collector string, b cg.Batch) (cg.Acknowledgement, error) {
	if err := b.Validate(time.Now().UTC()); err != nil {
		return cg.Acknowledgement{}, cgInvalid(err)
	}
	out := cg.Acknowledgement{CollectorID: collector, Sequence: b.Sequence, EventIDs: []string{}}
	hash := cg.Digest(b)
	err := s.tx(ctx, func(tx pgx.Tx) error {
		c, err := scanCollector(tx.QueryRow(ctx, "SELECT "+collectorColumns+" FROM cg_collectors WHERE id=$1 AND status='active' FOR UPDATE", collector))
		if err != nil {
			return err
		}
		if err = cgAssetsTx(ctx, tx, []string{c.AssetID}); err != nil {
			return err
		}
		var previousHash string
		var previousSequence int64
		err = tx.QueryRow(ctx, "SELECT request_hash,sequence,event_ids FROM cg_batches WHERE collector_id=$1 AND operation_key=$2", collector, b.Key).Scan(&previousHash, &previousSequence, &out.EventIDs)
		if err == nil {
			if previousHash != hash || previousSequence != b.Sequence {
				return ErrConflict
			}
			out.Duplicate = true
			return nil
		}
		if err != pgx.ErrNoRows {
			return err
		}
		if b.Sequence <= c.LastSequence {
			return fmt.Errorf("%w: sequence must advance", ErrConflict)
		}
		for _, input := range b.Events {
			input = cg.Sanitize(input)
			id := ID()
			digest := cg.Digest(input)
			var priorID, priorHash string
			err = tx.QueryRow(ctx, "SELECT id,content_hash FROM cg_observations WHERE collector_id=$1 AND source_id=$2", collector, input.SourceID).Scan(&priorID, &priorHash)
			if err == nil {
				if priorHash != digest {
					return fmt.Errorf("%w: source event changed", ErrConflict)
				}
				out.EventIDs = append(out.EventIDs, priorID)
				continue
			}
			if err != pgx.ErrNoRows {
				return err
			}
			if _, err = tx.Exec(ctx, `INSERT INTO cg_observations(id,project_id,asset_id,collector_id,source_id,kind,severity,summary,attributes,synthetic,content_hash,occurred_at) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12)`, id, c.ProjectID, c.AssetID, c.ID, input.SourceID, input.Kind, input.Severity, input.Summary, jsonBytes(input.Attributes), input.Synthetic, digest, input.OccurredAt); err != nil {
				return err
			}
			out.EventIDs = append(out.EventIDs, id)
		}
		if _, err = tx.Exec(ctx, "INSERT INTO cg_batches(collector_id,operation_key,sequence,request_hash,event_ids) VALUES($1,$2,$3,$4,$5)", collector, b.Key, b.Sequence, hash, out.EventIDs); err != nil {
			return err
		}
		if _, err = tx.Exec(ctx, "UPDATE cg_collectors SET last_sequence=$2,last_seen=clock_timestamp(),last_event_at=CASE WHEN $3 THEN clock_timestamp() ELSE last_event_at END,last_error='' WHERE id=$1", collector, b.Sequence, len(b.Events) > 0); err != nil {
			return err
		}
		return event(ctx, tx, "", "system", "cyberguard.telemetry.accepted", collector, map[string]any{"sequence": b.Sequence, "count": len(b.Events), "project_id": c.ProjectID, "asset_id": c.AssetID})
	})
	return out, err
}
func (s *Store) CyberObservations(ctx context.Context, project, asset, after string) ([]cg.Observation, error) {
	out := []cg.Observation{}
	err := s.tx(ctx, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, "SELECT "+observationColumns+" FROM cg_observations WHERE ($1='' OR project_id=$1) AND ($2='' OR asset_id=$2) AND ($3='' OR (received_at,id)<(SELECT received_at,id FROM cg_observations WHERE id=$3)) ORDER BY received_at DESC,id DESC LIMIT 100", project, asset, after)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			o, e := scanObservation(rows)
			if e != nil {
				return e
			}
			out = append(out, o)
		}
		return rows.Err()
	})
	return out, err
}

// SyncCyberNative copies only already-attributed refused sign-ins. This is a
// native Rori pipeline; tokens cannot impersonate it through ingestion APIs.
func (s *Store) SyncCyberNative(ctx context.Context) error {
	collectors, e := s.CyberCollectors(ctx, "")
	if e != nil {
		return e
	}
	var native *cg.Collector
	for i := range collectors {
		if collectors[i].Vendor == "native" && collectors[i].Status == "active" {
			native = &collectors[i]
			break
		}
	}
	if native == nil {
		return nil
	}
	failures, e := s.AuthFailures(ctx, 24, 500)
	if e != nil {
		return e
	}
	return s.tx(ctx, func(tx pgx.Tx) error {
		if e := cgAssetsTx(ctx, tx, []string{native.AssetID}); e != nil {
			return e
		}
		count := 0
		for _, f := range failures {
			o := cg.Sanitize(cg.ObservationInput{SourceID: fmt.Sprintf("rori-auth/%d", f.ID), Kind: "auth.failed", OccurredAt: f.CreatedAt, Severity: "medium", Summary: "Rori refused authentication", Attributes: map[string]string{"address": f.RemoteIP, "method": f.Method, "path": f.Path, "reason": f.Reason}})
			tag, e := tx.Exec(ctx, `INSERT INTO cg_observations(id,project_id,asset_id,collector_id,source_id,kind,severity,summary,attributes,content_hash,occurred_at) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11) ON CONFLICT(organization_id,collector_id,source_id) DO NOTHING`, ID(), native.ProjectID, native.AssetID, native.ID, o.SourceID, o.Kind, o.Severity, o.Summary, jsonBytes(o.Attributes), cg.Digest(o), o.OccurredAt)
			if e != nil {
				return e
			}
			count += int(tag.RowsAffected())
		}
		if _, e := tx.Exec(ctx, "UPDATE cg_collectors SET last_seen=clock_timestamp(),last_event_at=CASE WHEN $2>0 THEN clock_timestamp() ELSE last_event_at END WHERE id=$1 AND status='active'", native.ID, count); e != nil {
			return e
		}
		if count > 0 {
			return event(ctx, tx, "", "system", "cyberguard.native.collected", native.ID, map[string]int{"count": count, "max_window_records": 500})
		}
		return nil
	})
}
