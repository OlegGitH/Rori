package state

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

type RadarRefresh struct {
	ID          string     `json:"id"`
	Ref         string     `json:"ref"`
	ProjectID   *string    `json:"project_id"`
	Status      string     `json:"status"`
	Provider    string     `json:"provider"`
	JarvisRunID *string    `json:"jarvis_run_id"`
	ItemCount   int        `json:"item_count"`
	Summary     string     `json:"summary"`
	Error       string     `json:"error"`
	StartedAt   time.Time  `json:"started_at"`
	CompletedAt *time.Time `json:"completed_at"`
}

type RadarNewsItem struct {
	ID               string    `json:"id"`
	URL              string    `json:"url"`
	Title            string    `json:"title"`
	Summary          string    `json:"summary"`
	Publisher        string    `json:"publisher"`
	Domain           string    `json:"domain"`
	Language         string    `json:"language"`
	PublishedAt      time.Time `json:"published_at"`
	ImageURL         string    `json:"image_url"`
	ImageAlt         string    `json:"image_alt"`
	ImageAttribution string    `json:"image_attribution"`
	ImageSourceURL   string    `json:"image_source_url"`
	ImageLicense     string    `json:"image_license"`
	ImageValidated   bool      `json:"image_validated"`
}

func (s *Store) StartRadarRefresh(ctx context.Context, provider string) (RadarRefresh, error) {
	var out RadarRefresh
	provider = strings.TrimSpace(provider)
	if provider == "" || len(provider) > 128 {
		return out, ErrInvalid
	}
	out.ID = ID()
	err := s.tx(ctx, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtextextended('radar-refresh',0))"); err != nil {
			return err
		}
		// Search has a 25-second budget. A two-minute grace period also
		// covers shutdowns and failed cleanup without resetting active work.
		rows, err := tx.Query(ctx, `UPDATE radar_refresh_runs
			SET status='failed',error='Radar refresh interrupted; retry the source check',completed_at=now(),updated_at=now()
			WHERE status='running' AND started_at < now()-interval '2 minutes' RETURNING id`)
		if err != nil {
			return err
		}
		var expired []string
		for rows.Next() {
			var id string
			if err := rows.Scan(&id); err != nil {
				rows.Close()
				return err
			}
			expired = append(expired, id)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
		for _, id := range expired {
			if err := event(ctx, tx, "", "radar-search-agent", "radar.refresh.failed", id, map[string]string{"error": "Radar refresh interrupted; retry the source check"}); err != nil {
				return err
			}
		}
		var active string
		err = tx.QueryRow(ctx, "SELECT id FROM radar_refresh_runs WHERE status='running' ORDER BY started_at DESC LIMIT 1").Scan(&active)
		if err == nil {
			return &Conflict{ActiveRunID: active, Message: "a Radar refresh is already running"}
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		if err = tx.QueryRow(ctx, `INSERT INTO radar_refresh_runs(id,project_id,requested_by,provider,status)
			VALUES($1,(SELECT id FROM projects WHERE title='World Future Radar' AND status='active' ORDER BY created_at LIMIT 1),$2,$3,'running')
			RETURNING id,ref,project_id,status,provider,jarvis_run_id,item_count,summary,error,started_at,completed_at`, out.ID, actorUserID(ctx), provider).
			Scan(&out.ID, &out.Ref, &out.ProjectID, &out.Status, &out.Provider, &out.JarvisRunID, &out.ItemCount, &out.Summary, &out.Error, &out.StartedAt, &out.CompletedAt); err != nil {
			return err
		}
		return event(ctx, tx, "", "user", "radar.refresh.started", out.ID, map[string]string{"provider": provider})
	})
	return out, err
}

func (s *Store) CompleteRadarRefresh(ctx context.Context, refreshID, runID, summary string, items []RadarNewsItem) error {
	if refreshID == "" || runID == "" || len(items) > 100 || len(summary) > 4000 {
		return ErrInvalid
	}
	return s.tx(ctx, func(tx pgx.Tx) error {
		for _, item := range items {
			if item.ID == "" {
				item.ID = ID()
			}
			if strings.TrimSpace(item.URL) == "" || strings.TrimSpace(item.Title) == "" || strings.TrimSpace(item.Publisher) == "" || item.PublishedAt.IsZero() {
				return ErrInvalid
			}
			_, err := tx.Exec(ctx, `INSERT INTO radar_live_news(id,refresh_id,url,title,summary,publisher,domain,language,published_at,image_url,image_alt,image_attribution,image_source_url,image_license,image_validated)
				VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15)
				ON CONFLICT(organization_id,url) DO UPDATE SET refresh_id=excluded.refresh_id,title=excluded.title,summary=excluded.summary,publisher=excluded.publisher,
				domain=excluded.domain,language=excluded.language,published_at=excluded.published_at,retrieved_at=now(),image_url=excluded.image_url,
				image_alt=excluded.image_alt,image_attribution=excluded.image_attribution,image_source_url=excluded.image_source_url,
				image_license=excluded.image_license,image_validated=excluded.image_validated`, item.ID, refreshID, item.URL, item.Title, item.Summary,
				item.Publisher, item.Domain, item.Language, item.PublishedAt, item.ImageURL, item.ImageAlt, item.ImageAttribution,
				item.ImageSourceURL, item.ImageLicense, item.ImageValidated)
			if err != nil {
				return err
			}
		}
		tag, err := tx.Exec(ctx, `UPDATE radar_refresh_runs SET status='completed',jarvis_run_id=$2,item_count=$3,summary=$4,error='',completed_at=now(),updated_at=now()
			WHERE id=$1 AND status='running'`, refreshID, runID, len(items), summary)
		if err != nil {
			return err
		}
		if tag.RowsAffected() != 1 {
			return ErrConflict
		}
		return event(ctx, tx, runID, "radar-search-agent", "radar.refresh.completed", refreshID, map[string]any{"items": len(items), "provider": "approved-rss"})
	})
}

func (s *Store) FailRadarRefresh(ctx context.Context, refreshID, reason string) error {
	if len(reason) > 2000 {
		reason = reason[:2000]
	}
	return s.tx(ctx, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `UPDATE radar_refresh_runs SET status='failed',error=$2,completed_at=now(),updated_at=now() WHERE id=$1 AND status='running'`, refreshID, reason)
		if err != nil {
			return err
		}
		if tag.RowsAffected() != 1 {
			return ErrConflict
		}
		return event(ctx, tx, "", "radar-search-agent", "radar.refresh.failed", refreshID, map[string]string{"error": reason})
	})
}

func (s *Store) RadarRefreshStatus(ctx context.Context) (json.RawMessage, error) {
	return s.radarJSON(ctx, `SELECT jsonb_build_object(
		'generated_at',now(),
		'latest_refresh',(SELECT jsonb_build_object('id',rr.id,'ref',rr.ref,'status',rr.status,'provider',rr.provider,'jarvis_run_id',rr.jarvis_run_id,
			'jarvis_run_status',r.status,'jarvis_review',r.answer,'item_count',rr.item_count,'summary',rr.summary,'error',rr.error,'started_at',rr.started_at,'completed_at',rr.completed_at)
			FROM radar_refresh_runs rr LEFT JOIN runs r ON r.id=rr.jarvis_run_id ORDER BY rr.started_at DESC LIMIT 1),
		'last_successful_check',(SELECT completed_at FROM radar_refresh_runs WHERE status='completed' ORDER BY completed_at DESC LIMIT 1),
		'news',COALESCE((SELECT jsonb_agg(to_jsonb(n) ORDER BY n.published_at DESC) FROM (
			SELECT id,url,title,summary,publisher,domain,language,published_at,retrieved_at,image_url,image_alt,image_attribution,image_source_url,image_license,image_validated
			FROM (SELECT *,row_number() OVER (PARTITION BY domain ORDER BY published_at DESC,id) AS domain_rank FROM radar_live_news) balanced ORDER BY domain_rank,published_at DESC LIMIT 24
		) n),'[]'::jsonb)
	)`)
}
