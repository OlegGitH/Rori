package state

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	cg "paro/internal/cyberguard"
)

const caseColumns = "id,ref,project_id,title,asset_ids,observation_ids,summary,status,COALESCE(evidence_id,''),operation_key,created_at,updated_at"

func scanCyberCase(row pgx.Row) (cg.Case, error) {
	var c cg.Case
	err := row.Scan(&c.ID, &c.Ref, &c.ProjectID, &c.Title, &c.AssetIDs, &c.ObservationIDs, &c.Summary, &c.Status, &c.EvidenceID, &c.Key, &c.CreatedAt, &c.UpdatedAt)
	return c, err
}
func (s *Store) CreateCyberCase(ctx context.Context, in cg.CaseInput) (cg.Case, error) {
	if err := in.Validate(); err != nil {
		return cg.Case{}, cgInvalid(err)
	}
	var out cg.Case
	err := s.tx(ctx, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1,11))", OrganizationID(ctx)+in.Key); err != nil {
			return err
		}
		hash := cg.Digest(in)
		var oldHash, id string
		err := tx.QueryRow(ctx, "SELECT id,request_hash FROM cg_cases WHERE operation_key=$1", in.Key).Scan(&id, &oldHash)
		if err == nil {
			if oldHash != hash {
				return ErrConflict
			}
			out, err = scanCyberCase(tx.QueryRow(ctx, "SELECT "+caseColumns+" FROM cg_cases WHERE id=$1", id))
			return err
		}
		if err != pgx.ErrNoRows {
			return err
		}
		if err = cgProjectTx(ctx, tx, in.ProjectID); err != nil {
			return err
		}
		if err = cgAssetsTx(ctx, tx, in.AssetIDs); err != nil {
			return err
		}
		id = ID()
		if _, err = tx.Exec(ctx, `INSERT INTO cg_cases(id,project_id,title,asset_ids,observation_ids,summary,operation_key,request_hash,created_by) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9)`, id, in.ProjectID, in.Title, in.AssetIDs, in.ObservationIDs, in.Summary, in.Key, hash, auditActor(ctx, "user")); err != nil {
			return err
		}
		manifest, err := cgCaseManifestTx(ctx, tx, id, in.ProjectID, in.AssetIDs, in.ObservationIDs)
		if err != nil {
			return err
		}
		if _, err = tx.Exec(ctx, "UPDATE cg_cases SET evidence_id=$2 WHERE id=$1", id, manifest.ID); err != nil {
			return err
		}
		out, err = scanCyberCase(tx.QueryRow(ctx, "SELECT "+caseColumns+" FROM cg_cases WHERE id=$1", id))
		if err != nil {
			return err
		}
		return event(ctx, tx, "", "user", "cyberguard.case.created", id, map[string]string{"evidence_id": manifest.ID, "project_id": in.ProjectID})
	})
	return out, err
}
func cgCaseManifestTx(ctx context.Context, tx pgx.Tx, caseID, project string, assets, observations []string) (cg.EvidenceManifest, error) {
	assetRows := []map[string]any{}
	for _, id := range assets {
		var raw []byte
		if err := tx.QueryRow(ctx, "SELECT to_jsonb(a) FROM protected_assets a WHERE id=$1", id).Scan(&raw); err != nil {
			return cg.EvidenceManifest{}, err
		}
		var row map[string]any
		if err := json.Unmarshal(raw, &row); err != nil {
			return cg.EvidenceManifest{}, err
		}
		delete(row, "organization_id")
		row["source_digest"] = cg.Digest(row)
		for k, v := range row {
			if text, ok := v.(string); ok {
				row[k] = cg.Redact(text)
			}
		}
		assetRows = append(assetRows, row)
	}
	events := []cg.Observation{}
	seen := map[string]bool{}
	for _, id := range observations {
		if seen[id] {
			return cg.EvidenceManifest{}, ErrInvalid
		}
		seen[id] = true
		o, err := scanObservation(tx.QueryRow(ctx, "SELECT "+observationColumns+" FROM cg_observations WHERE id=$1 AND project_id=$2 AND asset_id=ANY($3)", id, project, assets))
		if err != nil {
			return cg.EvidenceManifest{}, err
		}
		events = append(events, o)
	}
	content := jsonBytes(map[string]any{"schema_version": 1, "untrusted_content": true, "assets": assetRows, "observations": events, "as_of": time.Now().UTC()})
	return cgEvidenceTx(ctx, tx, project, caseID, content)
}
func cgEvidenceTx(ctx context.Context, tx pgx.Tx, project, caseID string, content []byte) (cg.EvidenceManifest, error) {
	if len(content) > 256<<10 || !json.Valid(content) {
		return cg.EvidenceManifest{}, ErrInvalid
	}
	id := ID()
	hash := cg.Digest(json.RawMessage(content))
	var out cg.EvidenceManifest
	err := tx.QueryRow(ctx, "INSERT INTO cg_evidence(id,project_id,case_id,content,content_hash,actor) VALUES($1,$2,$3,$4,$5,$6) RETURNING id,ref,project_id,COALESCE(case_id,''),content_hash,content,created_at", id, project, nullable(caseID), content, hash, auditActor(ctx, "user")).Scan(&out.ID, &out.Ref, &out.ProjectID, &out.CaseID, &out.Digest, &out.Content, &out.CreatedAt)
	return out, err
}
func (s *Store) FreezeCyberEvidence(ctx context.Context, project string, content []byte) (cg.EvidenceManifest, error) {
	var out cg.EvidenceManifest
	err := s.tx(ctx, func(tx pgx.Tx) error {
		var e error
		out, e = cgEvidenceTx(ctx, tx, project, "", content)
		if e != nil {
			return e
		}
		return event(ctx, tx, "", "user", "cyberguard.evidence.frozen", out.ID, map[string]string{"digest": out.Digest})
	})
	return out, err
}
func (s *Store) CyberEvidence(ctx context.Context, id string) (cg.EvidenceManifest, error) {
	var out cg.EvidenceManifest
	err := s.tx(ctx, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, "SELECT id,ref,project_id,COALESCE(case_id,''),content_hash,content,created_at FROM cg_evidence WHERE id=$1 OR ref=$1", id).Scan(&out.ID, &out.Ref, &out.ProjectID, &out.CaseID, &out.Digest, &out.Content, &out.CreatedAt)
	})
	return out, err
}
func (s *Store) CyberCases(ctx context.Context, project string) ([]cg.Case, error) {
	out := []cg.Case{}
	err := s.tx(ctx, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, "SELECT "+caseColumns+" FROM cg_cases WHERE ($1='' OR project_id=$1) ORDER BY updated_at DESC,id LIMIT 100", project)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			row, e := scanCyberCase(rows)
			if e != nil {
				return e
			}
			out = append(out, row)
		}
		return rows.Err()
	})
	return out, err
}
func (s *Store) CyberCase(ctx context.Context, id string) (cg.Case, error) {
	var out cg.Case
	err := s.tx(ctx, func(tx pgx.Tx) error {
		var e error
		out, e = scanCyberCase(tx.QueryRow(ctx, "SELECT "+caseColumns+" FROM cg_cases WHERE id=$1 OR ref=$1", id))
		return e
	})
	return out, err
}
func (s *Store) UpdateCyberCase(ctx context.Context, id, status string, observations []string) (cg.Case, error) {
	if !cg.Has([]string{"open", "investigating", "awaiting_review", "closed"}, status) || len(observations) > 64 {
		return cg.Case{}, ErrInvalid
	}
	var out cg.Case
	err := s.tx(ctx, func(tx pgx.Tx) error {
		c, err := scanCyberCase(tx.QueryRow(ctx, "SELECT "+caseColumns+" FROM cg_cases WHERE id=$1 FOR UPDATE", id))
		if err != nil {
			return err
		}
		manifestID := c.EvidenceID
		if observations != nil {
			manifest, err := cgCaseManifestTx(ctx, tx, id, c.ProjectID, c.AssetIDs, observations)
			if err != nil {
				return err
			}
			manifestID = manifest.ID
		} else {
			observations = c.ObservationIDs
		}
		if _, err = tx.Exec(ctx, "UPDATE cg_cases SET status=$2,evidence_id=$3,observation_ids=$4,updated_at=now() WHERE id=$1", id, status, manifestID, observations); err != nil {
			return err
		}
		out, err = scanCyberCase(tx.QueryRow(ctx, "SELECT "+caseColumns+" FROM cg_cases WHERE id=$1", id))
		if err != nil {
			return err
		}
		return event(ctx, tx, "", "user", "cyberguard.case.updated", id, map[string]string{"status": status, "evidence_id": manifestID})
	})
	return out, err
}

const patternColumns = "id,ref,project_id,name,event_kind,threshold,window_seconds,severity,technique,rationale,operation_key,revision,status,created_at"

func scanPattern(row pgx.Row) (cg.Pattern, error) {
	var p cg.Pattern
	err := row.Scan(&p.ID, &p.Ref, &p.ProjectID, &p.Name, &p.Kind, &p.Threshold, &p.WindowSeconds, &p.Severity, &p.Technique, &p.Rationale, &p.Key, &p.Revision, &p.Status, &p.CreatedAt)
	return p, err
}
func (s *Store) CreateCyberPattern(ctx context.Context, in cg.PatternInput) (cg.Pattern, error) {
	if err := in.Validate(); err != nil {
		return cg.Pattern{}, cgInvalid(err)
	}
	var out cg.Pattern
	err := s.tx(ctx, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1,12))", OrganizationID(ctx)+in.Key); err != nil {
			return err
		}
		if err := cgProjectTx(ctx, tx, in.ProjectID); err != nil {
			return err
		}
		id := ID()
		hash := cg.Digest(in)
		var old string
		err := tx.QueryRow(ctx, "SELECT id,request_hash FROM cg_patterns WHERE operation_key=$1", in.Key).Scan(&id, &old)
		if err == nil {
			if old != hash {
				return ErrConflict
			}
			out, err = scanPattern(tx.QueryRow(ctx, "SELECT "+patternColumns+" FROM cg_patterns WHERE id=$1", id))
			return err
		}
		if err != pgx.ErrNoRows {
			return err
		}
		if _, err = tx.Exec(ctx, `INSERT INTO cg_patterns(id,project_id,name,event_kind,threshold,window_seconds,severity,technique,rationale,operation_key,request_hash,created_by) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12)`, id, in.ProjectID, in.Name, in.Kind, in.Threshold, in.WindowSeconds, in.Severity, in.Technique, in.Rationale, in.Key, hash, auditActor(ctx, "user")); err != nil {
			return err
		}
		out, err = scanPattern(tx.QueryRow(ctx, "SELECT "+patternColumns+" FROM cg_patterns WHERE id=$1", id))
		if err != nil {
			return err
		}
		if _, err = tx.Exec(ctx, "INSERT INTO cg_pattern_versions(pattern_id,revision,snapshot) VALUES($1,$2,$3)", id, out.Revision, jsonBytes(out)); err != nil {
			return err
		}
		return event(ctx, tx, "", "user", "cyberguard.pattern.proposed", id, in)
	})
	return out, err
}
func (s *Store) CyberPatterns(ctx context.Context, project string) ([]cg.Pattern, error) {
	out := []cg.Pattern{}
	err := s.tx(ctx, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, "SELECT "+patternColumns+" FROM cg_patterns WHERE ($1='' OR project_id=$1) ORDER BY created_at DESC,id LIMIT 100", project)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			p, e := scanPattern(rows)
			if e != nil {
				return e
			}
			out = append(out, p)
		}
		return rows.Err()
	})
	return out, err
}
func (s *Store) ReviewCyberPattern(ctx context.Context, id, status string) (cg.Pattern, error) {
	if !cg.Has([]string{"active", "retired"}, status) {
		return cg.Pattern{}, ErrInvalid
	}
	var out cg.Pattern
	err := s.tx(ctx, func(tx pgx.Tx) error {
		var err error
		out, err = scanPattern(tx.QueryRow(ctx, "SELECT "+patternColumns+" FROM cg_patterns WHERE id=$1 FOR UPDATE", id))
		if err != nil {
			return err
		}
		if out.Status == status {
			return nil
		}
		if _, err = tx.Exec(ctx, "UPDATE cg_patterns SET status=$2,revision=revision+1,reviewed_by=$3 WHERE id=$1", id, status, auditActor(ctx, "user")); err != nil {
			return err
		}
		out.Status = status
		out.Revision++
		if _, err = tx.Exec(ctx, "INSERT INTO cg_pattern_versions(pattern_id,revision,snapshot) VALUES($1,$2,$3)", id, out.Revision, jsonBytes(out)); err != nil {
			return err
		}
		return event(ctx, tx, "", "user", "cyberguard.pattern.reviewed", id, map[string]string{"status": status})
	})
	return out, err
}

// EvaluateCyberPatterns correlates only observations of one enrolled asset and
// one reviewed pattern. Synthetic evidence remains marked in the finding.
func (s *Store) EvaluateCyberPatterns(ctx context.Context) error {
	patterns, err := s.CyberPatterns(ctx, "")
	if err != nil {
		return err
	}
	for _, p := range patterns {
		if p.Status != "active" {
			continue
		}
		err = s.tx(ctx, func(tx pgx.Tx) error {
			rows, err := tx.Query(ctx, `SELECT asset_id,synthetic,count(*),array_agg(id ORDER BY occurred_at) FILTER(WHERE sample_rank<=64),max(received_at) FROM (SELECT *,row_number() OVER(PARTITION BY asset_id,synthetic ORDER BY occurred_at DESC,id DESC) AS sample_rank FROM cg_observations WHERE project_id=$1 AND kind=$2 AND received_at>now()-make_interval(secs=>$3)) sample GROUP BY asset_id,synthetic HAVING count(*)>=$4 LIMIT 100`, p.ProjectID, p.Kind, p.WindowSeconds, p.Threshold)
			if err != nil {
				return err
			}
			type match struct {
				asset     string
				synthetic bool
				count     int
				ids       []string
				at        time.Time
			}
			matches := []match{}
			for rows.Next() {
				var m match
				if err = rows.Scan(&m.asset, &m.synthetic, &m.count, &m.ids, &m.at); err != nil {
					rows.Close()
					return err
				}
				matches = append(matches, m)
			}
			e := rows.Err()
			rows.Close()
			if e != nil {
				return e
			}
			for _, m := range matches {
				fingerprint := fmt.Sprintf("cyberguard:%s:%d:%s:%t:%d", p.ID, p.Revision, m.asset, m.synthetic, m.at.Unix()/int64(p.WindowSeconds))
				title := p.Name
				if m.synthetic {
					title = "[synthetic] " + title
				}
				id := ID()
				if len(m.ids) > 64 {
					m.ids = m.ids[len(m.ids)-64:]
				}
				evidence := map[string]any{"pattern_id": p.ID, "pattern_revision": p.Revision, "asset_id": m.asset, "observation_ids": m.ids, "count": m.count, "evidence_sampled": m.count > 64, "synthetic": m.synthetic, "technique": p.Technique}
				tag, err := tx.Exec(ctx, `INSERT INTO security_findings(id,kind,rule,severity,title,detail,subject_type,subject_id,evidence,fingerprint) VALUES($1,'threat','cyberguard-pattern',$2,$3,$4,'asset',$5,$6,$7) ON CONFLICT(organization_id,fingerprint) DO NOTHING`, id, p.Severity, title, p.Rationale, m.asset, jsonBytes(evidence), fingerprint)
				if err != nil {
					return err
				}
				if tag.RowsAffected() == 1 {
					if err = event(ctx, tx, "", "system", "security.finding", id, evidence); err != nil {
						return err
					}
				}
			}
			return nil
		})
		if err != nil {
			return err
		}
	}
	return nil
}
