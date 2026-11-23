package state

import (
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/netip"
	"time"

	"github.com/jackc/pgx/v5"
	cg "paro/internal/cyberguard"
)

const responseFrom = " FROM cg_responses r JOIN approvals a ON a.organization_id=r.organization_id AND a.id=r.approval_id "
const responseColumns = "r.id,r.ref,r.project_id,r.case_id,r.asset_id,r.evidence_id,r.action,host(r.address),r.duration_seconds,r.limit_per_minute,r.reason,r.operation_key,r.proposal_hash,r.approval_id,CASE WHEN r.status='pending' THEN CASE a.status WHEN 'approved' THEN 'approved' WHEN 'denied' THEN 'denied' ELSE r.status END ELSE r.status END,r.created_at,r.expires_at,COALESCE(a.decided_by,''),r.active_until,r.last_error,r.synthetic"

func scanResponse(row pgx.Row) (cg.Proposal, error) {
	var p cg.Proposal
	err := row.Scan(&p.ID, &p.Ref, &p.ProjectID, &p.CaseID, &p.AssetID, &p.EvidenceID, &p.Action, &p.Address, &p.DurationSeconds, &p.LimitPerMinute, &p.Reason, &p.Key, &p.Hash, &p.ApprovalID, &p.Status, &p.CreatedAt, &p.ExpiresAt, &p.ApprovedBy, &p.ActiveUntil, &p.LastError, &p.Synthetic)
	return p, err
}
func (s *Store) CreateCyberResponse(ctx context.Context, in cg.ProposalInput) (cg.Proposal, error) {
	if err := in.Validate(); err != nil {
		return cg.Proposal{}, cgInvalid(err)
	}
	address, _ := netip.ParseAddr(in.Address)
	if address.IsLoopback() || address.IsLinkLocalUnicast() {
		return cg.Proposal{}, fmt.Errorf("%w: operator/management addresses cannot be restricted", ErrInvalid)
	}
	var out cg.Proposal
	err := s.tx(ctx, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1,14))", OrganizationID(ctx)+in.Key); err != nil {
			return err
		}
		hash := cg.Digest(in)
		if _, e := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1,17))", OrganizationID(ctx)); e != nil {
			return e
		}
		id := ID()
		var oldHash string
		err := tx.QueryRow(ctx, "SELECT id,request_hash FROM cg_responses WHERE operation_key=$1", in.Key).Scan(&id, &oldHash)
		if err == nil {
			if hash != oldHash {
				return ErrConflict
			}
			out, err = scanResponse(tx.QueryRow(ctx, "SELECT "+responseColumns+responseFrom+" WHERE r.id=$1", id))
			return err
		}
		if err != pgx.ErrNoRows {
			return err
		}
		var total, scoped int
		if e := tx.QueryRow(ctx, "SELECT count(*),count(*) FILTER(WHERE asset_id=$1) FROM cg_responses WHERE status IN ('pending','active','verified','unknown','rollback_pending')", in.AssetID).Scan(&total, &scoped); e != nil {
			return e
		}
		if total >= 50 || scoped >= 10 {
			return fmt.Errorf("%w: response concurrency budget reached", ErrConflict)
		}
		c, err := scanCyberCase(tx.QueryRow(ctx, "SELECT "+caseColumns+" FROM cg_cases WHERE id=$1 AND project_id=$2", in.CaseID, in.ProjectID))
		if err != nil {
			return err
		}
		if c.Status == "closed" || c.EvidenceID != in.EvidenceID || !cg.Has(c.AssetIDs, in.AssetID) || len(c.ObservationIDs) == 0 {
			return fmt.Errorf("%w: current case evidence is required", ErrConflict)
		}
		if err = cgAssetsTx(ctx, tx, []string{in.AssetID}); err != nil {
			return err
		}
		var gateways int
		if err = tx.QueryRow(ctx, "SELECT count(*) FROM cg_collectors WHERE asset_id=$1 AND vendor='gateway' AND status='active'", in.AssetID).Scan(&gateways); err != nil {
			return err
		}
		if gateways != 1 {
			return fmt.Errorf("%w: enroll an explicit gateway before proposing a response", ErrConflict)
		}
		var synthetic bool
		if err = tx.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM cg_observations WHERE id=ANY($1) AND synthetic)", c.ObservationIDs).Scan(&synthetic); err != nil {
			return err
		}
		approval := ID()
		proposal := jsonBytes(in)
		if _, err = tx.Exec(ctx, `INSERT INTO approvals(id,requested_by,action,resource_type,resource_id,proposal,proposal_hash,operation_key,policy,risk_score,blast_radius,justification) VALUES($1,$2,$3,'cyberguard_response',$4,$5,$6,$7,'CYBERGUARD-HUMAN-01',70,$8,$9)`, approval, actorUserID(ctx), in.Action, in.AssetID, proposal, hash, "cyberguard-response/"+in.Key, "One enrolled asset / one address / fixed TTL", in.Reason); err != nil {
			return err
		}
		if _, err = tx.Exec(ctx, `INSERT INTO cg_responses(id,project_id,case_id,asset_id,evidence_id,action,address,duration_seconds,limit_per_minute,reason,proposal_hash,approval_id,operation_key,request_hash,created_by,synthetic) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16)`, id, in.ProjectID, in.CaseID, in.AssetID, in.EvidenceID, in.Action, in.Address, in.DurationSeconds, in.LimitPerMinute, in.Reason, hash, approval, in.Key, hash, auditActor(ctx, "user"), synthetic); err != nil {
			return err
		}
		out, err = scanResponse(tx.QueryRow(ctx, "SELECT "+responseColumns+responseFrom+" WHERE r.id=$1", id))
		if err != nil {
			return err
		}
		return event(ctx, tx, "", "user", "approval.requested", approval, map[string]string{"response_id": id, "proposal_hash": hash, "project_id": in.ProjectID})
	})
	return out, err
}
func validateCyberApprovalTx(ctx context.Context, tx pgx.Tx, approval string) error {
	var evidence, currentEvidence, caseStatus, assetStatus string
	var expires time.Time
	if err := tx.QueryRow(ctx, `SELECT r.evidence_id,c.evidence_id,c.status,a.status,r.expires_at FROM cg_responses r JOIN cg_cases c ON c.organization_id=r.organization_id AND c.id=r.case_id JOIN protected_assets a ON a.organization_id=r.organization_id AND a.id=r.asset_id WHERE r.approval_id=$1`, approval).Scan(&evidence, &currentEvidence, &caseStatus, &assetStatus, &expires); err != nil {
		return err
	}
	if !time.Now().Before(expires) || evidence != currentEvidence || caseStatus == "closed" || assetStatus != "active" {
		return fmt.Errorf("%w: response approval expired or its evidence/asset changed", ErrConflict)
	}
	return nil
}
func (s *Store) CyberResponses(ctx context.Context, project string) ([]cg.Proposal, error) {
	out := []cg.Proposal{}
	err := s.tx(ctx, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, "SELECT "+responseColumns+responseFrom+" WHERE ($1='' OR r.project_id=$1) ORDER BY r.created_at DESC,r.id LIMIT 100", project)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			p, e := scanResponse(rows)
			if e != nil {
				return e
			}
			out = append(out, p)
		}
		return rows.Err()
	})
	return out, err
}
func (s *Store) CyberResponse(ctx context.Context, id string) (cg.Proposal, error) {
	var out cg.Proposal
	err := s.tx(ctx, func(tx pgx.Tx) error {
		var e error
		out, e = scanResponse(tx.QueryRow(ctx, "SELECT "+responseColumns+responseFrom+" WHERE r.id=$1 OR r.ref=$1", id))
		return e
	})
	return out, err
}
func (s *Store) RollbackCyberResponse(ctx context.Context, id string) error {
	return s.tx(ctx, func(tx pgx.Tx) error {
		var status string
		if err := tx.QueryRow(ctx, "SELECT status FROM cg_responses WHERE id=$1 FOR UPDATE", id).Scan(&status); err != nil {
			return err
		}
		if cg.Has([]string{"rolled_back", "rollback_pending", "expired"}, status) {
			return nil
		}
		if _, err := tx.Exec(ctx, "UPDATE cg_responses SET status='rollback_pending',last_error='Operator requested restoration; awaiting gateway acknowledgement' WHERE id=$1", id); err != nil {
			return err
		}
		return event(ctx, tx, "", "user", "cyberguard.response.rollback_requested", id, map[string]any{})
	})
}

type CyberSigningKey struct {
	ID, PublicKey     string
	Ciphertext, Nonce []byte
}

func (s *Store) CyberSigningKey(ctx context.Context) (CyberSigningKey, error) {
	var out CyberSigningKey
	err := s.tx(ctx, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, "SELECT id,public_key,ciphertext,nonce FROM cg_signing_keys LIMIT 1").Scan(&out.ID, &out.PublicKey, &out.Ciphertext, &out.Nonce)
	})
	return out, err
}
func (s *Store) SaveCyberSigningKey(ctx context.Context, in CyberSigningKey) (CyberSigningKey, error) {
	err := s.tx(ctx, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, "INSERT INTO cg_signing_keys(id,public_key,ciphertext,nonce) VALUES($1,$2,$3,$4) ON CONFLICT(organization_id) DO NOTHING", in.ID, in.PublicKey, in.Ciphertext, in.Nonce)
		return err
	})
	if err != nil {
		return CyberSigningKey{}, err
	}
	return s.CyberSigningKey(ctx)
}
func (s *Store) CyberEnforcement(ctx context.Context, collector string) (cg.EnforcementSnapshot, error) {
	out := cg.EnforcementSnapshot{Policies: []cg.EnforcementPolicy{}}
	err := s.tx(ctx, func(tx pgx.Tx) error {
		c, err := scanCollector(tx.QueryRow(ctx, "SELECT "+collectorColumns+" FROM cg_collectors WHERE id=$1 AND status='active' AND vendor='gateway' FOR UPDATE", collector))
		if err != nil {
			return err
		}
		out.AssetID = c.AssetID
		if err = cgAssetsTx(ctx, tx, []string{c.AssetID}); err != nil {
			return err
		}
		// Activation is possible only after the immutable human approval, while the
		// exact evidence and asset remain current. TTL is never extended on retries.
		if _, err = tx.Exec(ctx, `UPDATE cg_responses r SET status='active',active_until=clock_timestamp()+make_interval(secs=>r.duration_seconds),approved_by=a.decided_by FROM approvals a,cg_cases c WHERE a.organization_id=r.organization_id AND a.id=r.approval_id AND a.status='approved' AND c.organization_id=r.organization_id AND c.id=r.case_id AND c.evidence_id=r.evidence_id AND c.status<>'closed' AND r.asset_id=$1 AND r.status='pending' AND r.expires_at>now()`, c.AssetID); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, `SELECT r.id,r.asset_id,r.proposal_hash,r.action,host(r.address),r.limit_per_minute,r.active_until FROM cg_responses r JOIN approvals a ON a.organization_id=r.organization_id AND a.id=r.approval_id JOIN cg_cases c ON c.organization_id=r.organization_id AND c.id=r.case_id AND c.evidence_id=r.evidence_id AND c.status<>'closed' WHERE r.asset_id=$1 AND a.status='approved' AND r.status IN ('active','verified') AND r.active_until>now() ORDER BY r.id`, c.AssetID)
		if err != nil {
			return err
		}
		for rows.Next() {
			var p cg.EnforcementPolicy
			if err = rows.Scan(&p.ID, &p.AssetID, &p.Hash, &p.Action, &p.Address, &p.LimitPerMinute, &p.Until); err != nil {
				rows.Close()
				return err
			}
			out.Policies = append(out.Policies, p)
		}
		e := rows.Err()
		rows.Close()
		if e != nil {
			return e
		}
		out.Generation = cg.Digest(out.Policies)
		out.IssuedAt = time.Now().UTC().Truncate(time.Microsecond)
		out.ValidUntil = out.IssuedAt.Add(time.Minute)
		_, err = tx.Exec(ctx, "UPDATE cg_collectors SET last_seen=clock_timestamp() WHERE id=$1", collector)
		return err
	})
	return out, err
}
func appendCyberReceiptTx(ctx context.Context, tx pgx.Tx, proposal, operation string, evidence json.RawMessage, key ed25519.PrivateKey) (cg.Receipt, error) {
	if len(key) != ed25519.PrivateKeySize {
		return cg.Receipt{}, ErrInvalid
	}
	if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1,15))", OrganizationID(ctx)); err != nil {
		return cg.Receipt{}, err
	}
	var existing cg.Receipt
	err := tx.QueryRow(ctx, "SELECT id,ref,proposal_id,operation,previous_hash,content_hash,public_key,signature,evidence,created_at FROM cg_receipts WHERE proposal_id=$1 AND operation=$2", proposal, operation).Scan(&existing.ID, &existing.Ref, &existing.ProposalID, &existing.Operation, &existing.PreviousHash, &existing.Hash, &existing.PublicKey, &existing.Signature, &existing.Evidence, &existing.CreatedAt)
	if err == nil {
		if cg.Digest(existing.Evidence) != cg.Digest(evidence) {
			return existing, ErrConflict
		}
		return existing, nil
	}
	if err != pgx.ErrNoRows {
		return existing, err
	}
	previous := ""
	err = tx.QueryRow(ctx, "SELECT content_hash FROM cg_receipts ORDER BY number DESC LIMIT 1").Scan(&previous)
	if err != nil && err != pgx.ErrNoRows {
		return cg.Receipt{}, err
	}
	content := cg.ReceiptContent{ProposalID: proposal, Operation: operation, PreviousHash: previous, Evidence: evidence, CreatedAt: time.Now().UTC().Truncate(time.Microsecond)}
	hash := cg.Digest(content)
	public := base64.RawStdEncoding.EncodeToString(key.Public().(ed25519.PublicKey))
	signature := base64.RawStdEncoding.EncodeToString(ed25519.Sign(key, []byte(hash)))
	var out cg.Receipt
	err = tx.QueryRow(ctx, `INSERT INTO cg_receipts(id,proposal_id,operation,previous_hash,content_hash,public_key,signature,evidence,created_at) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9) RETURNING id,ref,proposal_id,operation,previous_hash,content_hash,public_key,signature,evidence,created_at`, ID(), proposal, operation, previous, hash, public, signature, evidence, content.CreatedAt).Scan(&out.ID, &out.Ref, &out.ProposalID, &out.Operation, &out.PreviousHash, &out.Hash, &out.PublicKey, &out.Signature, &out.Evidence, &out.CreatedAt)
	return out, err
}
func (s *Store) RecordCyberEnforcement(ctx context.Context, collector string, in cg.EnforcementReport, key ed25519.PrivateKey) (cg.Receipt, error) {
	if in.ObservedAt.IsZero() || in.ObservedAt.Before(time.Now().Add(-5*time.Minute)) || in.ObservedAt.After(time.Now().Add(time.Minute)) || in.RequestID == "" || len(in.RequestID) > 160 {
		return cg.Receipt{}, ErrInvalid
	}
	var out cg.Receipt
	err := s.tx(ctx, func(tx pgx.Tx) error {
		c, err := scanCollector(tx.QueryRow(ctx, "SELECT "+collectorColumns+" FROM cg_collectors WHERE id=$1 AND status='active' FOR UPDATE", collector))
		if err != nil {
			return err
		}
		p, err := scanResponse(tx.QueryRow(ctx, "SELECT "+responseColumns+responseFrom+" WHERE r.id=$1 AND r.asset_id=$2 FOR UPDATE OF r", in.ProposalID, c.AssetID))
		if err != nil {
			return err
		}
		if p.Hash != in.Hash {
			return ErrConflict
		}
		if (c.Vendor == "gateway" && !cg.Has([]string{"loaded", "removed", "expired"}, in.Operation)) || (c.Vendor == "verifier" && !cg.Has([]string{"verify", "verify_restored"}, in.Operation)) || !cg.Has([]string{"gateway", "verifier"}, c.Vendor) {
			return ErrConflict
		}
		in.Synthetic = in.Synthetic || p.Synthetic
		operationName := map[string]string{"loaded": "loaded", "removed": "rolled_back", "expired": "expired", "verify": "verified", "verify_restored": "restored"}[in.Operation]
		if operationName != "" {
			var saved cg.Receipt
			e := tx.QueryRow(ctx, "SELECT id,ref,proposal_id,operation,previous_hash,content_hash,public_key,signature,evidence,created_at FROM cg_receipts WHERE proposal_id=$1 AND operation=$2", p.ID, operationName).Scan(&saved.ID, &saved.Ref, &saved.ProposalID, &saved.Operation, &saved.PreviousHash, &saved.Hash, &saved.PublicKey, &saved.Signature, &saved.Evidence, &saved.CreatedAt)
			if e == nil {
				if cg.Digest(saved.Evidence) != cg.Digest(in) {
					return ErrConflict
				}
				out = saved
				return nil
			}
			if e != pgx.ErrNoRows {
				return e
			}
		}
		operation := ""
		newStatus := p.Status
		switch {
		case c.Vendor == "gateway" && in.Operation == "loaded" && cg.Has([]string{"active", "verified"}, p.Status):
			operation = "loaded"
		case c.Vendor == "gateway" && in.Operation == "removed" && cg.Has([]string{"rollback_pending", "active", "verified", "unknown"}, p.Status):
			operation = "rolled_back"
			newStatus = "rolled_back"
		case c.Vendor == "gateway" && in.Operation == "expired" && p.ActiveUntil != nil && !time.Now().Before(*p.ActiveUntil):
			operation = "expired"
			newStatus = "expired"
		case c.Vendor == "verifier" && in.Operation == "verify_restored" && cg.Has([]string{"rolled_back", "expired"}, p.Status):
			var origin string
			if e := tx.QueryRow(ctx, "SELECT url FROM protected_assets WHERE id=$1", p.AssetID).Scan(&origin); e != nil {
				return e
			}
			if in.TargetOrigin != origin || in.ResponseStatus != 204 || in.Outcome != "allowed" || in.ClientAddress != p.Address {
				return ErrInvalid
			}
			operation = "restored"
		case c.Vendor == "verifier" && in.Operation == "verify" && cg.Has([]string{"active", "verified"}, p.Status):
			if p.ActiveUntil == nil || !in.ObservedAt.Before(*p.ActiveUntil) || in.ClientAddress != p.Address || in.Outcome != "restricted" || in.TargetOrigin == "" {
				return fmt.Errorf("%w: actual scoped restriction evidence required", ErrInvalid)
			}
			if (p.Action == "block_ip" && in.ResponseStatus != 403) || (p.Action == "rate_limit" && in.ResponseStatus != 429) {
				return ErrInvalid
			}
			var origin string
			if err = tx.QueryRow(ctx, "SELECT url FROM protected_assets WHERE id=$1", p.AssetID).Scan(&origin); err != nil {
				return err
			}
			if origin != in.TargetOrigin {
				return ErrConflict
			}
			var loaded bool
			if err = tx.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM cg_receipts WHERE proposal_id=$1 AND operation='loaded')", p.ID).Scan(&loaded); err != nil {
				return err
			}
			if !loaded {
				return ErrConflict
			}
			operation = "verified"
			newStatus = "verified"
		default:
			return fmt.Errorf("%w: collector cannot attest this transition", ErrConflict)
		}
		out, err = appendCyberReceiptTx(ctx, tx, p.ID, operation, jsonBytes(in), key)
		if err != nil {
			return err
		}
		if _, err = tx.Exec(ctx, "UPDATE cg_responses SET status=$2,last_error='' WHERE id=$1", p.ID, newStatus); err != nil {
			return err
		}
		return event(ctx, tx, "", "system", "cyberguard.response."+operation, p.ID, map[string]string{"receipt_id": out.ID, "collector_id": c.ID})
	})
	return out, err
}
func (s *Store) CyberReceipts(ctx context.Context, proposal string) ([]cg.Receipt, error) {
	out := []cg.Receipt{}
	err := s.tx(ctx, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, "SELECT id,ref,proposal_id,operation,previous_hash,content_hash,public_key,signature,evidence,created_at FROM cg_receipts WHERE ($1='' OR proposal_id=$1) ORDER BY number LIMIT 500", proposal)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var r cg.Receipt
			if err = rows.Scan(&r.ID, &r.Ref, &r.ProposalID, &r.Operation, &r.PreviousHash, &r.Hash, &r.PublicKey, &r.Signature, &r.Evidence, &r.CreatedAt); err != nil {
				return err
			}
			out = append(out, r)
		}
		return rows.Err()
	})
	return out, err
}

func (s *Store) ReconcileCyberResponses(ctx context.Context) error {
	return s.tx(ctx, func(tx pgx.Tx) error {
		rows, e := tx.Query(ctx, `UPDATE cg_responses r SET status=CASE WHEN r.status='pending' OR r.active_until<=now() THEN 'expired' ELSE 'unknown' END,last_error=CASE WHEN r.status='pending' THEN 'Proposal expired before activation' WHEN r.active_until<=now() THEN 'Authority TTL expired; inspect the gateway expiry and independent restoration receipts' ELSE 'Gateway heartbeat unavailable; enforcement is unconfirmed' END WHERE (r.status='pending' AND r.expires_at<=now()) OR (r.status IN ('active','verified') AND (r.active_until<=now() OR NOT EXISTS(SELECT 1 FROM cg_collectors c WHERE c.organization_id=r.organization_id AND c.asset_id=r.asset_id AND c.vendor='gateway' AND c.status='active' AND c.last_seen>now()-interval '2 minutes'))) RETURNING id,status`)
		if e != nil {
			return e
		}
		type changed struct{ id, status string }
		items := []changed{}
		for rows.Next() {
			var c changed
			if e = rows.Scan(&c.id, &c.status); e != nil {
				rows.Close()
				return e
			}
			items = append(items, c)
		}
		e = rows.Err()
		rows.Close()
		if e != nil {
			return e
		}
		for _, c := range items {
			if e = event(ctx, tx, "", "system", "cyberguard.response."+c.status, c.id, map[string]any{}); e != nil {
				return e
			}
		}
		return nil
	})
}
