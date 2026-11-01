package state

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/jackc/pgx/v5"
	"strings"
	"time"
)

type RadarSourceCheck struct {
	SourceID   string    `json:"source_id"`
	Verdict    string    `json:"verdict"`
	Note       string    `json:"note"`
	CheckedAt  time.Time `json:"checked_at"`
	HTTPStatus int       `json:"http_status,omitempty"`
	BodySHA256 string    `json:"body_sha256,omitempty"`
}
type RadarEditorialInput struct {
	VersionID   string             `json:"version_id"`
	ContentHash string             `json:"content_hash"`
	Action      string             `json:"action"`
	Checks      []RadarSourceCheck `json:"source_checks"`
	Note        string             `json:"note"`
	Key         string             `json:"-"`
}
type RadarEditorialReview struct {
	ID          string             `json:"id"`
	VersionID   string             `json:"version_id"`
	Action      string             `json:"action"`
	ContentHash string             `json:"content_hash"`
	Checks      []RadarSourceCheck `json:"source_checks"`
	Note        string             `json:"note"`
	Actor       string             `json:"actor"`
	CreatedAt   time.Time          `json:"created_at"`
}

func ValidateRadarEditorial(a RadarArticle, in RadarEditorialInput) error {
	if in.VersionID != a.VersionID || in.ContentHash != IncomeHash(a.Content) {
		return ErrConflict
	}
	if in.Key == "" || len(in.Key) > 128 || strings.TrimSpace(in.Note) == "" || len(in.Note) > 4000 {
		return ErrInvalid
	}
	switch in.Action {
	case "source_check", "verify", "reject", "publish", "withdraw":
	default:
		return ErrInvalid
	}
	if len(in.Checks) > 30 {
		return ErrInvalid
	}
	sources := map[string]bool{}
	for _, s := range a.Content.Sources {
		sources[s.ID] = true
	}
	seen := map[string]bool{}
	for _, c := range in.Checks {
		if !sources[c.SourceID] || seen[c.SourceID] || strings.TrimSpace(c.Note) == "" || len(c.Note) > 1000 || c.CheckedAt.IsZero() || c.CheckedAt.After(time.Now().Add(time.Minute)) {
			return ErrInvalid
		}
		seen[c.SourceID] = true
		if in.Action == "verify" && (c.Verdict != "supported" && c.Verdict != "limited") {
			return fmt.Errorf("%w: resolve contradictory or unchecked sources before verification", ErrConflict)
		}
	}
	if in.Action == "verify" && len(seen) != len(sources) {
		return fmt.Errorf("%w: record a source review for every citation", ErrConflict)
	}
	if (in.Action == "publish" || in.Action == "withdraw") && len(in.Checks) > 0 {
		return ErrInvalid
	}
	return nil
}
func (s *Store) ReviewRadarArticle(ctx context.Context, slug string, in RadarEditorialInput) (RadarEditorialReview, error) {
	var out RadarEditorialReview
	e := s.tx(ctx, func(tx pgx.Tx) error {
		if _, e := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, "radar-articles/"+OrganizationID(ctx)); e != nil {
			return e
		}
		a, e := scanArticle(tx.QueryRow(ctx, articleSelect+` WHERE a.slug=$1`, slug))
		if e != nil {
			return e
		}
		if e = ValidateRadarEditorial(a, in); e != nil {
			return e
		}
		hash := IncomeHash(in)
		var old string
		var raw []byte
		e = tx.QueryRow(ctx, `SELECT request_hash,to_jsonb(r) FROM radar_editorial_reviews r WHERE operation_key=$1`, in.Key).Scan(&old, &raw)
		if e == nil {
			if old != hash {
				return ErrConflict
			}
			return json.Unmarshal(raw, &out)
		}
		if e != pgx.ErrNoRows {
			return e
		}
		if in.Action == "publish" && a.EditorialStatus != "verified" {
			return fmt.Errorf("%w: verify this exact revision before publishing", ErrConflict)
		}
		if in.Action == "withdraw" && a.EditorialStatus != "published" {
			return ErrConflict
		}
		if in.Action == "verify" && a.EditorialStatus == "published" {
			return ErrConflict
		}
		id := ID()
		_, e = tx.Exec(ctx, `INSERT INTO radar_editorial_reviews(id,article_id,version_id,action,content_hash,source_checks,note,actor,operation_key,request_hash) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)`, id, a.ID, a.VersionID, in.Action, in.ContentHash, jsonBytes(in.Checks), in.Note, auditActor(ctx, "user"), in.Key, hash)
		if e != nil {
			return e
		}
		if e = event(ctx, tx, "", "user", "radar.article."+in.Action, a.ID, map[string]any{"version_id": a.VersionID, "content_hash": in.ContentHash, "review_id": id, "note": in.Note}); e != nil {
			return e
		}
		e = tx.QueryRow(ctx, `SELECT to_jsonb(r) FROM radar_editorial_reviews r WHERE id=$1`, id).Scan(&raw)
		if e == nil {
			e = json.Unmarshal(raw, &out)
		}
		return e
	})
	return out, normalize(e)
}
func (s *Store) RadarEditorialHistory(ctx context.Context, slug string) ([]RadarEditorialReview, error) {
	out := []RadarEditorialReview{}
	e := s.tx(ctx, func(tx pgx.Tx) error {
		var id string
		if e := tx.QueryRow(ctx, `SELECT id FROM radar_articles WHERE slug=$1`, slug).Scan(&id); e != nil {
			return e
		}
		rows, e := tx.Query(ctx, `SELECT to_jsonb(r) FROM radar_editorial_reviews r WHERE article_id=$1 ORDER BY created_at DESC,id DESC LIMIT 200`, id)
		if e != nil {
			return e
		}
		defer rows.Close()
		for rows.Next() {
			var raw []byte
			if e = rows.Scan(&raw); e != nil {
				return e
			}
			var r RadarEditorialReview
			if e = json.Unmarshal(raw, &r); e != nil {
				return e
			}
			out = append(out, r)
		}
		return rows.Err()
	})
	return out, normalize(e)
}

func (s *Store) RadarEditorialByKey(ctx context.Context, key string) (RadarEditorialReview, error) {
	var out RadarEditorialReview
	e := s.tx(ctx, func(tx pgx.Tx) error {
		var raw []byte
		e := tx.QueryRow(ctx, `SELECT to_jsonb(r) FROM radar_editorial_reviews r WHERE operation_key=$1`, key).Scan(&raw)
		if e == nil {
			e = json.Unmarshal(raw, &out)
		}
		return e
	})
	return out, normalize(e)
}
