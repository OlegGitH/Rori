package state

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5"
	"net"
	"net/url"
	"regexp"
	"strings"
	"time"
)

type RadarArticleSource struct {
	ID            string `json:"id"`
	Title         string `json:"title"`
	URL           string `json:"url"`
	Publisher     string `json:"publisher"`
	PublishedDate string `json:"published_date"`
	Access        string `json:"access"`
	Kind          string `json:"kind"`
	Note          string `json:"note"`
}
type RadarArticleSection struct {
	ID        string   `json:"id"`
	Title     string   `json:"title"`
	Body      string   `json:"body"`
	Kind      string   `json:"kind"`
	SourceIDs []string `json:"source_ids"`
}
type RadarArticleContent struct {
	Title        string                `json:"title"`
	Summary      string                `json:"summary"`
	Discipline   string                `json:"discipline"`
	Format       string                `json:"format"`
	Maturity     string                `json:"maturity"`
	WhyImportant string                `json:"why_important"`
	Limitations  string                `json:"limitations"`
	WatchNext    string                `json:"watch_next"`
	CheckedAt    time.Time             `json:"checked_at"`
	Sections     []RadarArticleSection `json:"sections"`
	Sources      []RadarArticleSource  `json:"sources"`
}
type RadarArticleInput struct {
	Slug         string              `json:"slug"`
	ProjectID    string              `json:"project_id"`
	OperationKey string              `json:"operation_key"`
	BaseVersion  int                 `json:"base_version"`
	Content      RadarArticleContent `json:"content"`
}
type RadarArticle struct {
	ID              string              `json:"id"`
	Ref             string              `json:"ref"`
	Slug            string              `json:"slug"`
	ProjectID       string              `json:"project_id"`
	Version         int                 `json:"version"`
	VersionID       string              `json:"version_id"`
	CreatedAt       time.Time           `json:"created_at"`
	Content         RadarArticleContent `json:"content"`
	WordCount       int                 `json:"word_count"`
	ReadingMinutes  int                 `json:"reading_minutes"`
	EditorialStatus string              `json:"editorial_status"`
	ContentHash     string              `json:"content_hash"`
}

var radarSlug = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`)
var radarSourceID = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,64}$`)
var radarDisciplines = map[string]bool{"physics": true, "quantum": true, "space": true, "biology": true, "health": true, "neuroscience": true, "materials": true, "chemistry": true, "energy": true, "earth-climate": true, "ai": true}

func validArticleURL(value string) bool {
	u, e := url.Parse(value)
	if e != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil {
		return false
	}
	h := strings.ToLower(u.Hostname())
	return h != "localhost" && !strings.HasSuffix(h, ".local") && net.ParseIP(h) == nil
}
func ValidateRadarArticle(in RadarArticleInput) error {
	if !radarSlug.MatchString(in.Slug) || len(in.Slug) > 120 || in.ProjectID == "" || len(in.ProjectID) > 128 || in.OperationKey == "" || len(in.OperationKey) > 128 || in.BaseVersion < 0 || len(jsonBytes(in)) > 96*1024 {
		return ErrInvalid
	}
	if err := validateRadarArticleMetadata(in.Content); err != nil {
		return err
	}
	sources := map[string]bool{}
	for _, source := range in.Content.Sources {
		if sources[source.ID] {
			return ErrInvalid
		}
		if err := validateRadarArticleSource(source, in.Content.CheckedAt); err != nil {
			return err
		}
		sources[source.ID] = true
	}
	sections := map[string]bool{}
	for _, section := range in.Content.Sections {
		if sections[section.ID] {
			return ErrInvalid
		}
		if err := validateRadarArticleSection(section, sources); err != nil {
			return err
		}
		sections[section.ID] = true
	}
	return nil
}
func validateRadarArticleMetadata(c RadarArticleContent) error {
	if strings.TrimSpace(c.Title) == "" || len(c.Title) > 240 || strings.TrimSpace(c.Summary) == "" || len(c.Summary) > 1600 || !radarDisciplines[c.Discipline] || (c.Format != "feature" && c.Format != "brief") || c.Maturity == "" || len(c.Maturity) > 200 || c.CheckedAt.IsZero() || c.CheckedAt.After(time.Now().Add(time.Minute)) || len(c.Sections) < 1 || len(c.Sections) > 24 || len(c.Sources) < 1 || len(c.Sources) > 30 || strings.TrimSpace(c.WhyImportant) == "" || strings.TrimSpace(c.Limitations) == "" || strings.TrimSpace(c.WatchNext) == "" {
		return ErrInvalid
	}
	return nil
}
func validateRadarArticleSource(s RadarArticleSource, checked time.Time) error {
	if !radarSourceID.MatchString(s.ID) || !validArticleURL(s.URL) || strings.TrimSpace(s.Title) == "" || s.Publisher == "" || len(s.Title) > 500 || len(s.URL) > 2048 || len(s.Note) > 2000 {
		return ErrInvalid
	}
	if s.Access != "full_text" && s.Access != "abstract_only" && s.Access != "announcement_only" && s.Access != "restricted" {
		return ErrInvalid
	}
	if s.Kind != "paper" && s.Kind != "announcement" && s.Kind != "background" {
		return ErrInvalid
	}
	d, e := time.Parse("2006-01-02", s.PublishedDate)
	if s.PublishedDate != "" && (e != nil || d.After(checked)) {
		return ErrInvalid
	}
	return nil
}
func validateRadarArticleSection(s RadarArticleSection, sources map[string]bool) error {
	if !radarSourceID.MatchString(s.ID) || strings.TrimSpace(s.Title) == "" || strings.TrimSpace(s.Body) == "" || len(s.Title) > 200 || len(s.Body) > 16000 || len(s.SourceIDs) > 30 {
		return ErrInvalid
	}
	if s.Kind != "reported" && s.Kind != "background" && s.Kind != "analysis" {
		return ErrInvalid
	}
	if s.Kind != "analysis" && len(s.SourceIDs) == 0 {
		return ErrInvalid
	}
	for _, ref := range s.SourceIDs {
		if !sources[ref] {
			return ErrInvalid
		}
	}
	return nil
}
func articleStats(a *RadarArticle) {
	c := a.Content
	body := c.Title + " " + c.Summary + " " + c.WhyImportant + " " + c.Limitations + " " + c.WatchNext
	for _, s := range c.Sections {
		body += " " + s.Title + " " + s.Body
	}
	a.WordCount = len(strings.Fields(body))
	a.ReadingMinutes = (a.WordCount + 219) / 220
	if a.EditorialStatus == "" {
		a.EditorialStatus = "review_pending"
	}
	a.ContentHash = IncomeHash(a.Content)
}

const editorialStatusSQL = `COALESCE((SELECT CASE r.action WHEN 'verify' THEN 'verified' WHEN 'reject' THEN 'rejected' WHEN 'publish' THEN 'published' WHEN 'withdraw' THEN 'withdrawn' END FROM radar_editorial_reviews r WHERE r.version_id=v.id AND r.organization_id=a.organization_id AND r.action<>'source_check' ORDER BY r.ordinal DESC LIMIT 1),'review_pending')`
const articleSelect = `SELECT a.id,a.ref,a.slug,a.project_id,v.version,v.id,v.created_at,v.content,` + editorialStatusSQL + ` FROM radar_articles a JOIN LATERAL (SELECT * FROM radar_article_versions WHERE article_id=a.id ORDER BY version DESC LIMIT 1) v ON true`

func scanArticle(row pgx.Row) (RadarArticle, error) {
	var a RadarArticle
	var raw []byte
	e := row.Scan(&a.ID, &a.Ref, &a.Slug, &a.ProjectID, &a.Version, &a.VersionID, &a.CreatedAt, &raw, &a.EditorialStatus)
	if e != nil {
		return a, e
	}
	e = json.Unmarshal(raw, &a.Content)
	articleStats(&a)
	return a, e
}
func (s *Store) RadarArticle(ctx context.Context, slug string) (RadarArticle, error) {
	var out RadarArticle
	if !radarSlug.MatchString(slug) || len(slug) > 120 {
		return out, ErrNotFound
	}
	err := s.tx(ctx, func(tx pgx.Tx) error {
		var e error
		out, e = scanArticle(tx.QueryRow(ctx, articleSelect+` WHERE a.slug=$1`, slug))
		return e
	})
	return out, err
}
func (s *Store) RadarArticles(ctx context.Context, discipline, query string, limit int) ([]RadarArticle, error) {
	out := []RadarArticle{}
	if limit < 1 || limit > 100 || len(query) > 200 || (discipline != "" && !radarDisciplines[discipline]) {
		return out, ErrInvalid
	}
	err := s.tx(ctx, func(tx pgx.Tx) error {
		rows, e := tx.Query(ctx, articleSelect+` WHERE ($1='' OR v.content->>'discipline'=$1) AND ($2='' OR position(lower($2) in lower((v.content->>'title')||' '||(v.content->>'summary')))>0) ORDER BY (v.content->>'checked_at')::timestamptz DESC,a.slug LIMIT $3`, discipline, query, limit)
		if e != nil {
			return e
		}
		defer rows.Close()
		for rows.Next() {
			a, e := scanArticle(rows)
			if e != nil {
				return e
			}
			out = append(out, a)
		}
		return rows.Err()
	})
	return out, err
}
func (s *Store) SaveRadarArticle(ctx context.Context, in RadarArticleInput) (RadarArticle, error) {
	in.Content.CheckedAt = in.Content.CheckedAt.UTC()
	var out RadarArticle
	if e := ValidateRadarArticle(in); e != nil {
		return out, e
	}
	sum := sha256.Sum256(jsonBytes(in))
	hash := hex.EncodeToString(sum[:])
	err := s.tx(ctx, func(tx pgx.Tx) error {
		if _, e := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, "radar-articles/"+OrganizationID(ctx)); e != nil {
			return e
		}
		var priorHash, articleID string
		e := tx.QueryRow(ctx, `SELECT request_hash,article_id FROM radar_article_versions WHERE operation_key=$1`, in.OperationKey).Scan(&priorHash, &articleID)
		if e == nil {
			if priorHash != hash {
				return ErrConflict
			}
			var raw []byte
			e = tx.QueryRow(ctx, `SELECT a.id,a.ref,a.slug,a.project_id,v.version,v.id,v.created_at,v.content,`+editorialStatusSQL+` FROM radar_articles a JOIN radar_article_versions v ON v.article_id=a.id WHERE v.operation_key=$1`, in.OperationKey).Scan(&out.ID, &out.Ref, &out.Slug, &out.ProjectID, &out.Version, &out.VersionID, &out.CreatedAt, &raw, &out.EditorialStatus)
			if e != nil {
				return e
			}
			e = json.Unmarshal(raw, &out.Content)
			articleStats(&out)
			return e
		}
		if !errors.Is(e, pgx.ErrNoRows) {
			return e
		}
		var found string
		if e = tx.QueryRow(ctx, `SELECT id FROM projects WHERE id=$1`, in.ProjectID).Scan(&found); e != nil {
			return e
		}
		var version int
		var project string
		e = tx.QueryRow(ctx, `SELECT a.id,a.project_id,COALESCE((SELECT max(version) FROM radar_article_versions WHERE article_id=a.id),0) FROM radar_articles a WHERE slug=$1`, in.Slug).Scan(&articleID, &project, &version)
		if errors.Is(e, pgx.ErrNoRows) {
			if in.BaseVersion != 0 {
				return ErrConflict
			}
			articleID = ID()
			_, e = tx.Exec(ctx, `INSERT INTO radar_articles(id,project_id,slug) VALUES($1,$2,$3)`, articleID, in.ProjectID, in.Slug)
		} else if e == nil && (version != in.BaseVersion || project != in.ProjectID) {
			return ErrConflict
		}
		if e != nil {
			return e
		}
		versionID := ID()
		if _, e = tx.Exec(ctx, `INSERT INTO radar_article_versions(id,article_id,version,operation_key,request_hash,content,actor) VALUES($1,$2,$3,$4,$5,$6,$7)`, versionID, articleID, version+1, in.OperationKey, hash, jsonBytes(in.Content), auditActor(ctx, "user")); e != nil {
			return e
		}
		if e = event(ctx, tx, "", "user", "radar.article.saved", articleID, map[string]any{"version": version + 1, "version_id": versionID, "operation_key": in.OperationKey, "editorial_status": "review_pending"}); e != nil {
			return e
		}
		out, e = scanArticle(tx.QueryRow(ctx, articleSelect+` WHERE a.id=$1`, articleID))
		return e
	})
	return out, err
}

func (s *Store) RadarArticleHistory(ctx context.Context, slug string) ([]RadarArticle, error) {
	out := []RadarArticle{}
	if !radarSlug.MatchString(slug) || len(slug) > 120 {
		return out, ErrNotFound
	}
	err := s.tx(ctx, func(tx pgx.Tx) error {
		var id string
		if e := tx.QueryRow(ctx, `SELECT id FROM radar_articles WHERE slug=$1`, slug).Scan(&id); e != nil {
			return e
		}
		rows, e := tx.Query(ctx, `SELECT a.id,a.ref,a.slug,a.project_id,v.version,v.id,v.created_at,v.content,`+editorialStatusSQL+` FROM radar_articles a JOIN radar_article_versions v ON v.article_id=a.id WHERE a.id=$1 ORDER BY v.version DESC LIMIT 100`, id)
		if e != nil {
			return e
		}
		defer rows.Close()
		for rows.Next() {
			a, e := scanArticle(rows)
			if e != nil {
				return e
			}
			out = append(out, a)
		}
		return rows.Err()
	})
	return out, err
}
