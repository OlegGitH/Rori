package state

import (
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"github.com/jackc/pgx/v5"
	cg "paro/internal/cyberguard"
	"time"
)

func (s *Store) CyberPeers(ctx context.Context) ([]cg.Peer, error) {
	out := []cg.Peer{}
	err := s.tx(ctx, func(tx pgx.Tx) error {
		rows, e := tx.Query(ctx, "SELECT id,name,public_key,status FROM cg_peers ORDER BY created_at LIMIT 100")
		if e != nil {
			return e
		}
		defer rows.Close()
		for rows.Next() {
			var p cg.Peer
			if e = rows.Scan(&p.ID, &p.Name, &p.PublicKey, &p.Status); e != nil {
				return e
			}
			out = append(out, p)
		}
		return rows.Err()
	})
	return out, err
}
func (s *Store) SaveCyberPeer(ctx context.Context, in cg.Peer) (cg.Peer, error) {
	key, e := base64.RawStdEncoding.DecodeString(in.PublicKey)
	if e != nil || len(key) != ed25519.PublicKeySize || in.Name == "" || len(in.Name) > 120 {
		return in, ErrInvalid
	}
	in.ID = ID()
	in.Status = "active"
	err := s.tx(ctx, func(tx pgx.Tx) error {
		if _, e := tx.Exec(ctx, "INSERT INTO cg_peers(id,name,public_key) VALUES($1,$2,$3)", in.ID, in.Name, in.PublicKey); e != nil {
			return e
		}
		return event(ctx, tx, "", "user", "cyberguard.peer.added", in.ID, map[string]string{"public_key": in.PublicKey})
	})
	return in, err
}
func (s *Store) RevokeCyberPeer(ctx context.Context, id string) error {
	return s.tx(ctx, func(tx pgx.Tx) error {
		tag, e := tx.Exec(ctx, "UPDATE cg_peers SET status='revoked' WHERE id=$1", id)
		if e != nil {
			return e
		}
		if tag.RowsAffected() == 0 {
			return ErrNotFound
		}
		return event(ctx, tx, "", "user", "cyberguard.peer.revoked", id, map[string]any{})
	})
}
func (s *Store) ExportCyberIntelligence(ctx context.Context, patternID string, key ed25519.PrivateKey) (cg.SignedIntelligence, error) {
	var out cg.SignedIntelligence
	err := s.tx(ctx, func(tx pgx.Tx) error {
		p, e := scanPattern(tx.QueryRow(ctx, "SELECT "+patternColumns+" FROM cg_patterns WHERE id=$1 AND status='active'", patternID))
		if e != nil {
			return e
		}
		now := time.Now().UTC().Truncate(time.Microsecond)
		out.Content = cg.Intelligence{Version: 1, ID: ID(), Kind: p.Kind, Threshold: p.Threshold, WindowSeconds: p.WindowSeconds, Severity: p.Severity, IssuedAt: now, ExpiresAt: now.Add(7 * 24 * time.Hour)}
		out.PublicKey = base64.RawStdEncoding.EncodeToString(key.Public().(ed25519.PublicKey))
		out.Signature = base64.RawStdEncoding.EncodeToString(ed25519.Sign(key, []byte(cg.Digest(out.Content))))
		_, e = tx.Exec(ctx, "INSERT INTO cg_packages(id,package_hash,content,signature,status,expires_at) VALUES($1,$2,$3,$4,'accepted',$5)", out.Content.ID, cg.Digest(out.Content), jsonBytes(out), out.Signature, out.Content.ExpiresAt)
		if e != nil {
			return e
		}
		return event(ctx, tx, "", "user", "cyberguard.intelligence.exported", out.Content.ID, map[string]string{"source_pattern": p.ID, "note": "Structural rule only; no observations or identifiers shared"})
	})
	return out, err
}
func (s *Store) ImportCyberIntelligence(ctx context.Context, peer string, in cg.SignedIntelligence) (cg.IntelligenceRecord, error) {
	var out cg.IntelligenceRecord
	err := s.tx(ctx, func(tx pgx.Tx) error {
		var key string
		if e := tx.QueryRow(ctx, "SELECT public_key FROM cg_peers WHERE id=$1 AND status='active'", peer).Scan(&key); e != nil {
			return e
		}
		if !in.Verify(key, time.Now()) {
			return ErrInvalid
		}
		hash := cg.Digest(in.Content)
		id := ID()
		tag, e := tx.Exec(ctx, "INSERT INTO cg_packages(id,peer_id,package_hash,content,signature,expires_at) VALUES($1,$2,$3,$4,$5,$6) ON CONFLICT(organization_id,package_hash) DO NOTHING", id, peer, hash, jsonBytes(in), in.Signature, in.Content.ExpiresAt)
		if e != nil {
			return e
		}
		out, e = scanCyberPackage(tx.QueryRow(ctx, "SELECT id,peer_id,package_hash,content,status,expires_at FROM cg_packages WHERE package_hash=$1", hash))
		if e != nil {
			return e
		}
		if tag.RowsAffected() == 0 {
			return nil
		}
		return event(ctx, tx, "", "user", "cyberguard.intelligence.imported", out.ID, map[string]string{"status": "proposed", "peer_id": peer})
	})
	return out, err
}
func scanCyberPackage(row pgx.Row) (cg.IntelligenceRecord, error) {
	var out cg.IntelligenceRecord
	var raw []byte
	e := row.Scan(&out.ID, &out.PeerID, &out.Hash, &raw, &out.Status, &out.ExpiresAt)
	if e == nil {
		e = json.Unmarshal(raw, &out.Package)
	}
	return out, e
}
func (s *Store) CyberPackages(ctx context.Context) ([]cg.IntelligenceRecord, error) {
	out := []cg.IntelligenceRecord{}
	err := s.tx(ctx, func(tx pgx.Tx) error {
		rows, e := tx.Query(ctx, "SELECT id,peer_id,package_hash,content,status,expires_at FROM cg_packages ORDER BY created_at DESC LIMIT 100")
		if e != nil {
			return e
		}
		defer rows.Close()
		for rows.Next() {
			v, e := scanCyberPackage(rows)
			if e != nil {
				return e
			}
			out = append(out, v)
		}
		return rows.Err()
	})
	return out, err
}

// Accepting a peer package creates only a proposed local rule. A separate human
// rule activation is still necessary, and no peer package can grant protection.
func (s *Store) ReviewCyberPackage(ctx context.Context, id, project, action string) error {
	if action != "accept" && action != "reject" {
		return ErrInvalid
	}
	return s.tx(ctx, func(tx pgx.Tx) error {
		p, e := scanCyberPackage(tx.QueryRow(ctx, "SELECT id,peer_id,package_hash,content,status,expires_at FROM cg_packages WHERE id=$1 FOR UPDATE", id))
		if e != nil {
			return e
		}
		if p.PeerID == nil {
			return ErrInvalid
		}
		target := "rejected"
		if action == "accept" {
			target = "accepted"
		}
		if p.Status == target {
			return nil
		}
		if p.Status != "proposed" || !time.Now().Before(p.ExpiresAt) {
			return ErrConflict
		}
		if action == "accept" {
			var active bool
			if e = tx.QueryRow(ctx, "SELECT status='active' FROM cg_peers WHERE id=$1", *p.PeerID).Scan(&active); e != nil {
				return e
			}
			if !active {
				return ErrConflict
			}
			c := p.Package.Content
			patternID := ID()
			in := cg.PatternInput{ProjectID: project, Name: "Shared rule · " + c.Kind, Kind: c.Kind, Threshold: c.Threshold, WindowSeconds: c.WindowSeconds, Severity: c.Severity, Rationale: "Imported structural rule; validate against local evidence before activation", Key: "peer-package/" + id}
			if in.Validate() != nil {
				return ErrInvalid
			}
			if _, e = tx.Exec(ctx, `INSERT INTO cg_patterns(id,project_id,name,event_kind,threshold,window_seconds,severity,technique,rationale,operation_key,request_hash,created_by) VALUES($1,$2,$3,$4,$5,$6,$7,'',$8,$9,$10,$11)`, patternID, project, in.Name, in.Kind, in.Threshold, in.WindowSeconds, in.Severity, in.Rationale, in.Key, cg.Digest(in), auditActor(ctx, "user")); e != nil {
				return e
			}
			if _, e = tx.Exec(ctx, "INSERT INTO cg_pattern_versions(pattern_id,revision,snapshot) SELECT id,revision,to_jsonb(p) FROM cg_patterns p WHERE id=$1", patternID); e != nil {
				return e
			}
		}
		if _, e = tx.Exec(ctx, "UPDATE cg_packages SET status=$2 WHERE id=$1", id, target); e != nil {
			return e
		}
		return event(ctx, tx, "", "user", "cyberguard.intelligence."+target, id, map[string]string{"project_id": project})
	})
}
