package state

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"paro/internal/science"
	"paro/internal/science/manuscript"
)

// ScienceArticle is a research article draft. Body is omitted from lists.
type ScienceArticle struct {
	ID            string              `json:"id"`
	ProjectID     string              `json:"project_id"`
	Ref           string              `json:"ref"`
	Title         string              `json:"title"`
	Format        string              `json:"format"`
	Status        string              `json:"status"`
	Abstract      string              `json:"abstract"`
	Authors       []manuscript.Author `json:"authors"`
	Keywords      []string            `json:"keywords"`
	Attachments   []string            `json:"attachments"`
	Body          string              `json:"body,omitempty"`
	Engine        string              `json:"engine"`
	StudyID       *string             `json:"study_id"`
	PublicationID *string             `json:"publication_id"`
	Version       int                 `json:"version"`
	Revision      int                 `json:"revision"`
	BodyBytes     int                 `json:"body_bytes"`
	Actor         string              `json:"actor"`
	CreatedAt     time.Time           `json:"created_at"`
	UpdatedAt     time.Time           `json:"updated_at"`
	ArchivedAt    *time.Time          `json:"archived_at"`
}

// ScienceArticleInput replaces an article draft. Version is the draft
// version the author edited; a stale version is a conflict, not a merge.
type ScienceArticleInput struct {
	Version       int                 `json:"version"`
	Title         string              `json:"title"`
	Abstract      string              `json:"abstract"`
	Authors       []manuscript.Author `json:"authors"`
	Keywords      []string            `json:"keywords"`
	Attachments   []string            `json:"attachments"`
	Body          string              `json:"body"`
	Engine        string              `json:"engine"`
	StudyID       string              `json:"study_id"`
	PublicationID string              `json:"publication_id"`
	Key           string              `json:"-"`
}

type ScienceRevisionEntry struct {
	CiteKey string `json:"cite_key"`
	BibTeX  string `json:"bibtex"`
}

type ScienceRevisionFile struct {
	Path    string `json:"path"`
	Version int    `json:"version"`
	SHA256  string `json:"sha256"`
	Bytes   int64  `json:"bytes"`
}

// ScienceArticleRevision is a permanent snapshot of an article and the exact
// bibliography entries and file versions it used. ContentSHA256 covers all of it.
type ScienceArticleRevision struct {
	ID            string                  `json:"id"`
	ArticleID     string                  `json:"article_id"`
	Number        int                     `json:"number"`
	Title         string                  `json:"title"`
	Format        string                  `json:"format"`
	Abstract      string                  `json:"abstract"`
	Authors       []manuscript.Author     `json:"authors"`
	Keywords      []string                `json:"keywords"`
	Attachments   []string                `json:"attachments"`
	Engine        string                  `json:"engine"`
	Body          string                  `json:"body,omitempty"`
	BodySHA256    string                  `json:"body_sha256"`
	Bibliography  []ScienceRevisionEntry  `json:"bibliography"`
	Files         []ScienceRevisionFile   `json:"files"`
	Diagnostics   []manuscript.Diagnostic `json:"diagnostics"`
	ContentSHA256 string                  `json:"content_sha256"`
	Message       string                  `json:"message"`
	Actor         string                  `json:"actor"`
	CreatedAt     time.Time               `json:"created_at"`
}

var ScienceArticleStatuses = []string{"draft", "review", "ready", "submitted", "published", "withdrawn"}

func scienceConflict(message string) error { return &Conflict{Message: message} }
func scienceInvalid(message string) error  { return fmt.Errorf("%w: %s", ErrInvalid, message) }

func articleColumns(body bool) string {
	b := "''"
	if body {
		b = "body"
	}
	return `id::text,project_id,ref,title,format,status,abstract,authors,keywords,attachments,` + b + `,engine,study_id::text,publication_id::text,version,revision,octet_length(body),actor,created_at,updated_at,archived_at`
}

func scanScienceArticle(row pgx.Row) (ScienceArticle, error) {
	var a ScienceArticle
	var authors, keywords, attachments []byte
	err := row.Scan(&a.ID, &a.ProjectID, &a.Ref, &a.Title, &a.Format, &a.Status, &a.Abstract, &authors, &keywords, &attachments, &a.Body, &a.Engine, &a.StudyID, &a.PublicationID, &a.Version, &a.Revision, &a.BodyBytes, &a.Actor, &a.CreatedAt, &a.UpdatedAt, &a.ArchivedAt)
	if err == nil {
		err = errors.Join(json.Unmarshal(authors, &a.Authors), json.Unmarshal(keywords, &a.Keywords), json.Unmarshal(attachments, &a.Attachments))
	}
	return a, normalize(err)
}

func articleGet(ctx context.Context, tx pgx.Tx, project, id string, lock bool) (ScienceArticle, error) {
	if !science.UUID(id) {
		return ScienceArticle{}, ErrNotFound
	}
	q := `SELECT ` + articleColumns(true) + ` FROM science_articles WHERE project_id=$1 AND id=$2`
	if lock {
		q += " FOR UPDATE"
	}
	return scanScienceArticle(tx.QueryRow(ctx, q, project, id))
}

// articleReplay reports whether key already produced the article's current state.
func articleReplay(ctx context.Context, tx pgx.Tx, project, id, key, hash string) (bool, error) {
	var lastKey, lastHash string
	if err := tx.QueryRow(ctx, `SELECT operation_key,request_hash FROM science_articles WHERE project_id=$1 AND id=$2 FOR UPDATE`, project, id).Scan(&lastKey, &lastHash); err != nil {
		return false, normalize(err)
	}
	if lastKey != key {
		return false, nil
	}
	if lastHash != hash {
		return false, scienceConflict("this operation key was already used for a different change")
	}
	return true, nil
}

func validOperationKey(key string) bool { return key != "" && len(key) <= 128 }

func validArticle(in *ScienceArticleInput) error {
	in.Title = strings.TrimSpace(in.Title)
	if in.Title == "" || utf8.RuneCountInString(in.Title) > 300 {
		return scienceInvalid("title must be 1-300 characters")
	}
	if utf8.RuneCountInString(in.Abstract) > 10000 {
		return scienceInvalid("abstract must be at most 10,000 characters")
	}
	if len(in.Body) > 1<<20 || !utf8.ValidString(in.Body) {
		return scienceInvalid("article text must be valid UTF-8 and at most 1 MiB")
	}
	if in.Engine == "" {
		in.Engine = "pdflatex"
	}
	if in.Engine != "pdflatex" && in.Engine != "xelatex" {
		return scienceInvalid("engine must be pdflatex or xelatex")
	}
	if in.Authors == nil {
		in.Authors = []manuscript.Author{}
	}
	if len(in.Authors) > 50 {
		return scienceInvalid("list at most 50 authors")
	}
	for i := range in.Authors {
		a := &in.Authors[i]
		a.Name, a.Affiliation, a.ORCID = strings.TrimSpace(a.Name), strings.TrimSpace(a.Affiliation), strings.TrimSpace(a.ORCID)
		if a.Name == "" || utf8.RuneCountInString(a.Name) > 200 || utf8.RuneCountInString(a.Affiliation) > 300 {
			return scienceInvalid("each author needs a name (at most 200 characters) and an affiliation of at most 300")
		}
		if a.ORCID != "" && !manuscript.ValidORCID(a.ORCID) {
			return scienceInvalid("ORCID " + a.ORCID + " is not valid; use the form 0000-0002-1825-0097")
		}
	}
	if in.Keywords == nil {
		in.Keywords = []string{}
	}
	if len(in.Keywords) > 20 {
		return scienceInvalid("use at most 20 keywords")
	}
	for i, k := range in.Keywords {
		in.Keywords[i] = strings.TrimSpace(k)
		if in.Keywords[i] == "" || utf8.RuneCountInString(in.Keywords[i]) > 60 {
			return scienceInvalid("keywords must be 1-60 characters")
		}
	}
	if in.Attachments == nil {
		in.Attachments = []string{}
	}
	seen := map[string]bool{}
	if len(in.Attachments) > 50 {
		return scienceInvalid("attach at most 50 files")
	}
	for _, p := range in.Attachments {
		if !manuscript.ValidPath(p) || seen[p] {
			return scienceInvalid("attachments must be distinct project file paths")
		}
		seen[p] = true
	}
	for _, id := range []string{in.StudyID, in.PublicationID} {
		if id != "" && !science.UUID(id) {
			return scienceInvalid("linked records must be research record IDs")
		}
	}
	return nil
}

func (s *Store) ScienceArticles(ctx context.Context, project string, archived bool) ([]ScienceArticle, error) {
	out := []ScienceArticle{}
	err := s.tx(ctx, func(tx pgx.Tx) error {
		if err := scienceProject(ctx, tx, project); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, `SELECT `+articleColumns(false)+` FROM science_articles WHERE project_id=$1 AND (archived_at IS NULL OR $2) ORDER BY updated_at DESC,id LIMIT 200`, project, archived)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			a, err := scanScienceArticle(rows)
			if err != nil {
				return err
			}
			out = append(out, a)
		}
		return rows.Err()
	})
	return out, normalize(err)
}

func (s *Store) ScienceArticle(ctx context.Context, project, id string) (ScienceArticle, error) {
	var out ScienceArticle
	err := s.tx(ctx, func(tx pgx.Tx) error { var e error; out, e = articleGet(ctx, tx, project, id, false); return e })
	return out, normalize(err)
}

// CreateScienceArticle starts an article from the format's starter text.
func (s *Store) CreateScienceArticle(ctx context.Context, project, title, format, key string) (ScienceArticle, error) {
	var out ScienceArticle
	title = strings.TrimSpace(title)
	if !validOperationKey(key) || title == "" || utf8.RuneCountInString(title) > 300 || (format != "markdown" && format != "latex") {
		return out, scienceInvalid("choose a title of 1-300 characters and the markdown or latex format")
	}
	err := s.tx(ctx, func(tx pgx.Tx) error {
		if err := scienceProject(ctx, tx, project); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1,0))", OrganizationID(ctx)+":"+project+":article:"+key); err != nil {
			return err
		}
		var existing string
		err := tx.QueryRow(ctx, `SELECT id::text FROM science_articles WHERE project_id=$1 AND create_key=$2`, project, key).Scan(&existing)
		if err == nil {
			out, err = articleGet(ctx, tx, project, existing, false)
			if err == nil && (out.Format != format) {
				return scienceConflict("this operation key already created a different article")
			}
			return err
		}
		if err != pgx.ErrNoRows {
			return err
		}
		id := uuid.NewString()
		if _, err = tx.Exec(ctx, `INSERT INTO science_articles(id,project_id,title,format,body,create_key,operation_key,request_hash,actor) VALUES($1,$2,$3,$4,$5,$6,$6,$7,$8)`,
			id, project, title, format, manuscript.Starter(format), key, alienHash([]string{title, format}), auditActor(ctx, "user")); err != nil {
			return err
		}
		if out, err = articleGet(ctx, tx, project, id, false); err != nil {
			return err
		}
		return event(ctx, tx, "", "user", "science.article.created", id, map[string]string{"project_id": project, "ref": out.Ref, "format": format})
	})
	return out, normalize(err)
}

// SaveScienceArticle replaces the draft. Drafts autosave often, so saves are
// not journaled; revisions are the permanent history.
func (s *Store) SaveScienceArticle(ctx context.Context, project, id string, in ScienceArticleInput) (ScienceArticle, error) {
	var out ScienceArticle
	if !validOperationKey(in.Key) || in.Version < 1 {
		return out, ErrInvalid
	}
	if err := validArticle(&in); err != nil {
		return out, err
	}
	hash := alienHash(struct {
		ID string
		In ScienceArticleInput
	}{id, in})
	err := s.tx(ctx, func(tx pgx.Tx) error {
		if !science.UUID(id) {
			return ErrNotFound
		}
		replay, err := articleReplay(ctx, tx, project, id, in.Key, hash)
		if err != nil {
			return err
		}
		current, err := articleGet(ctx, tx, project, id, false)
		if err != nil || replay {
			out = current
			return err
		}
		if current.ArchivedAt != nil {
			return scienceConflict("restore the article before editing it")
		}
		if current.Version != in.Version {
			return scienceConflict(fmt.Sprintf("the article changed elsewhere (now version %d); reload to continue", current.Version))
		}
		// Check links only when they change, so archiving a linked record
		// later never blocks saving the article.
		refs := []science.Reference{}
		if in.StudyID != "" && (current.StudyID == nil || *current.StudyID != in.StudyID) {
			refs = append(refs, science.Reference{ID: in.StudyID, Kinds: []string{"study"}})
		}
		if in.PublicationID != "" && (current.PublicationID == nil || *current.PublicationID != in.PublicationID) {
			refs = append(refs, science.Reference{ID: in.PublicationID, Kinds: []string{"publication"}})
		}
		if err = scienceReferences(ctx, tx, project, refs); err != nil {
			return err
		}
		if _, err = tx.Exec(ctx, `UPDATE science_articles SET title=$3,abstract=$4,authors=$5,keywords=$6,attachments=$7,body=$8,engine=$9,study_id=NULLIF($10,'')::uuid,publication_id=NULLIF($11,'')::uuid,version=version+1,operation_key=$12,request_hash=$13,actor=$14,updated_at=now() WHERE project_id=$1 AND id=$2`,
			project, id, in.Title, in.Abstract, jsonBytes(in.Authors), jsonBytes(in.Keywords), jsonBytes(in.Attachments), in.Body, in.Engine, in.StudyID, in.PublicationID, in.Key, hash, auditActor(ctx, "user")); err != nil {
			return err
		}
		out, err = articleGet(ctx, tx, project, id, false)
		return err
	})
	return out, normalize(err)
}

// ---- the article's view of the project library ----

type scienceFileHead struct {
	ID        string
	Version   int
	SHA256    string
	Bytes     int64
	MediaType string
}

type scienceLibrary struct {
	entries map[string]manuscript.Entry
	files   map[string]scienceFileHead
}

func (l scienceLibrary) known() manuscript.Known {
	keys, files := map[string]bool{}, map[string]bool{}
	for k := range l.entries {
		keys[k] = true
	}
	for p := range l.files {
		files[p] = true
	}
	return manuscript.Known{Keys: keys, Files: files}
}

func loadScienceLibrary(ctx context.Context, tx pgx.Tx, project string) (scienceLibrary, error) {
	lib := scienceLibrary{entries: map[string]manuscript.Entry{}, files: map[string]scienceFileHead{}}
	rows, err := tx.Query(ctx, `SELECT cite_key,entry_type,fields FROM science_bibliography WHERE project_id=$1 AND archived_at IS NULL`, project)
	if err != nil {
		return lib, err
	}
	for rows.Next() {
		var e manuscript.Entry
		var raw []byte
		if err = rows.Scan(&e.Key, &e.Type, &raw); err != nil {
			rows.Close()
			return lib, err
		}
		if err = json.Unmarshal(raw, &e.Fields); err != nil {
			rows.Close()
			return lib, err
		}
		lib.entries[e.Key] = e
	}
	rows.Close()
	if err = rows.Err(); err != nil {
		return lib, err
	}
	rows, err = tx.Query(ctx, `SELECT f.path,f.id::text,v.number,v.sha256,v.bytes,v.media_type FROM science_files f JOIN science_file_versions v ON v.file_id=f.id AND v.number=f.version AND v.organization_id=f.organization_id WHERE f.project_id=$1 AND f.archived_at IS NULL`, project)
	if err != nil {
		return lib, err
	}
	defer rows.Close()
	for rows.Next() {
		var path string
		var h scienceFileHead
		if err = rows.Scan(&path, &h.ID, &h.Version, &h.SHA256, &h.Bytes, &h.MediaType); err != nil {
			return lib, err
		}
		lib.files[path] = h
	}
	return lib, rows.Err()
}

// AnalyzeScienceArticle parses Markdown or scans LaTeX.
func AnalyzeScienceArticle(format, body string, known manuscript.Known) *manuscript.Document {
	if format == "latex" {
		return manuscript.ScanLaTeX(body, known)
	}
	return manuscript.ParseMarkdown(body, known)
}

// ScienceKnown returns the citation keys and file paths articles may use.
func (s *Store) ScienceKnown(ctx context.Context, project string) (manuscript.Known, error) {
	var out manuscript.Known
	err := s.tx(ctx, func(tx pgx.Tx) error {
		if err := scienceProject(ctx, tx, project); err != nil {
			return err
		}
		lib, err := loadScienceLibrary(ctx, tx, project)
		out = lib.known()
		return err
	})
	return out, normalize(err)
}

type scienceContent struct {
	Format       string                 `json:"format"`
	Title        string                 `json:"title"`
	Abstract     string                 `json:"abstract"`
	Authors      []manuscript.Author    `json:"authors"`
	Keywords     []string               `json:"keywords"`
	Attachments  []string               `json:"attachments"`
	Engine       string                 `json:"engine"`
	BodySHA256   string                 `json:"body_sha256"`
	Bibliography []ScienceRevisionEntry `json:"bibliography"`
	Files        []ScienceRevisionFile  `json:"files"`
}

// articleContent pins the draft to the library entries and file versions it
// uses. Equal content always hashes equally.
func articleContent(a ScienceArticle, lib scienceLibrary) (scienceContent, *manuscript.Document, string) {
	doc := AnalyzeScienceArticle(a.Format, a.Body, lib.known())
	c := scienceContent{Format: a.Format, Title: a.Title, Abstract: a.Abstract, Authors: a.Authors, Keywords: a.Keywords, Attachments: a.Attachments, Engine: a.Engine,
		BodySHA256: manuscript.SHA256([]byte(a.Body)), Bibliography: []ScienceRevisionEntry{}, Files: []ScienceRevisionFile{}}
	for _, key := range doc.Citations {
		if e, ok := lib.entries[key]; ok {
			c.Bibliography = append(c.Bibliography, ScienceRevisionEntry{CiteKey: key, BibTeX: e.BibTeX()})
		}
	}
	sort.Slice(c.Bibliography, func(i, j int) bool { return c.Bibliography[i].CiteKey < c.Bibliography[j].CiteKey })
	paths := map[string]bool{}
	for _, p := range append(append([]string{}, doc.Files...), a.Attachments...) {
		if h, ok := lib.files[p]; ok && !paths[p] {
			paths[p] = true
			c.Files = append(c.Files, ScienceRevisionFile{Path: p, Version: h.Version, SHA256: h.SHA256, Bytes: h.Bytes})
		}
	}
	sort.Slice(c.Files, func(i, j int) bool { return c.Files[i].Path < c.Files[j].Path })
	for _, p := range a.Attachments {
		if !paths[p] {
			doc.Diagnostics = append(doc.Diagnostics, manuscript.Diagnostic{Line: 0, Severity: "error", Message: "Attached file " + p + " is not in the project files."})
		}
	}
	return c, doc, manuscript.SHA256(jsonBytes(c))
}

func hasErrors(diags []manuscript.Diagnostic) bool {
	for _, d := range diags {
		if d.Severity == "error" {
			return true
		}
	}
	return false
}

const revisionColumns = `id::text,article_id::text,number,title,format,abstract,authors,keywords,attachments,engine,%s,body_sha256,bibliography,files,diagnostics,content_sha256,message,actor,created_at`

func scanRevision(row pgx.Row) (ScienceArticleRevision, error) {
	var r ScienceArticleRevision
	var authors, keywords, attachments, bib, files, diags []byte
	err := row.Scan(&r.ID, &r.ArticleID, &r.Number, &r.Title, &r.Format, &r.Abstract, &authors, &keywords, &attachments, &r.Engine, &r.Body, &r.BodySHA256, &bib, &files, &diags, &r.ContentSHA256, &r.Message, &r.Actor, &r.CreatedAt)
	if err == nil {
		err = errors.Join(json.Unmarshal(authors, &r.Authors), json.Unmarshal(keywords, &r.Keywords), json.Unmarshal(attachments, &r.Attachments), json.Unmarshal(bib, &r.Bibliography), json.Unmarshal(files, &r.Files), json.Unmarshal(diags, &r.Diagnostics))
	}
	return r, normalize(err)
}

func revisionGet(ctx context.Context, tx pgx.Tx, project, article string, number int, body bool) (ScienceArticleRevision, error) {
	b := "''"
	if body {
		b = "body"
	}
	return scanRevision(tx.QueryRow(ctx, `SELECT `+fmt.Sprintf(revisionColumns, b)+` FROM science_article_revisions WHERE project_id=$1 AND article_id=$2 AND number=$3`, project, article, number))
}

// CreateScienceArticleRevision freezes the draft at version into the next
// revision, unless nothing changed since the last one.
func (s *Store) CreateScienceArticleRevision(ctx context.Context, project, id string, version int, message, key string) (ScienceArticleRevision, error) {
	var out ScienceArticleRevision
	message = strings.TrimSpace(message)
	if !validOperationKey(key) || version < 1 || utf8.RuneCountInString(message) > 500 {
		return out, scienceInvalid("a revision needs the draft version and a message of at most 500 characters")
	}
	err := s.tx(ctx, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1,0))", OrganizationID(ctx)+":"+project+":revision:"+key); err != nil {
			return err
		}
		var number int
		err := tx.QueryRow(ctx, `SELECT number FROM science_article_revisions WHERE project_id=$1 AND operation_key=$2 AND article_id::text=$3`, project, key, id).Scan(&number)
		if err == nil {
			out, err = revisionGet(ctx, tx, project, id, number, false)
			return err
		}
		if err != pgx.ErrNoRows {
			return err
		}
		a, err := articleGet(ctx, tx, project, id, true)
		if err != nil {
			return err
		}
		if a.ArchivedAt != nil {
			return scienceConflict("restore the article before saving a revision")
		}
		if a.Version != version {
			return scienceConflict(fmt.Sprintf("the article changed elsewhere (now version %d); reload before saving a revision", a.Version))
		}
		lib, err := loadScienceLibrary(ctx, tx, project)
		if err != nil {
			return err
		}
		content, doc, hash := articleContent(a, lib)
		if a.Revision > 0 {
			var previous string
			if err = tx.QueryRow(ctx, `SELECT content_sha256 FROM science_article_revisions WHERE project_id=$1 AND article_id=$2 AND number=$3`, project, id, a.Revision).Scan(&previous); err != nil {
				return err
			}
			if previous == hash {
				return scienceConflict(fmt.Sprintf("nothing changed since revision %d", a.Revision))
			}
		}
		if _, err = tx.Exec(ctx, `INSERT INTO science_article_revisions(id,project_id,article_id,number,title,format,abstract,authors,keywords,attachments,engine,body,body_sha256,bibliography,files,diagnostics,content_sha256,message,operation_key,actor) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,$20)`,
			uuid.NewString(), project, id, a.Revision+1, a.Title, a.Format, a.Abstract, jsonBytes(content.Authors), jsonBytes(content.Keywords), jsonBytes(content.Attachments), a.Engine, a.Body, content.BodySHA256,
			jsonBytes(content.Bibliography), jsonBytes(content.Files), jsonBytes(doc.Diagnostics), hash, message, key, auditActor(ctx, "user")); err != nil {
			return err
		}
		if _, err = tx.Exec(ctx, `UPDATE science_articles SET revision=revision+1,updated_at=now() WHERE project_id=$1 AND id=$2`, project, id); err != nil {
			return err
		}
		if out, err = revisionGet(ctx, tx, project, id, a.Revision+1, false); err != nil {
			return err
		}
		return event(ctx, tx, "", "user", "science.article.revised", id, map[string]any{"project_id": project, "revision": out.Number, "content_sha256": hash})
	})
	return out, normalize(err)
}

func (s *Store) ScienceArticleRevisions(ctx context.Context, project, id string) ([]ScienceArticleRevision, error) {
	out := []ScienceArticleRevision{}
	err := s.tx(ctx, func(tx pgx.Tx) error {
		if _, err := articleGet(ctx, tx, project, id, false); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, `SELECT `+fmt.Sprintf(revisionColumns, "''")+` FROM science_article_revisions WHERE project_id=$1 AND article_id=$2 ORDER BY number DESC LIMIT 200`, project, id)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			r, err := scanRevision(rows)
			if err != nil {
				return err
			}
			out = append(out, r)
		}
		return rows.Err()
	})
	return out, normalize(err)
}

func (s *Store) ScienceArticleRevision(ctx context.Context, project, id string, number int) (ScienceArticleRevision, error) {
	var out ScienceArticleRevision
	err := s.tx(ctx, func(tx pgx.Tx) error {
		if !science.UUID(id) || number < 1 {
			return ErrNotFound
		}
		var e error
		out, e = revisionGet(ctx, tx, project, id, number, true)
		return e
	})
	return out, normalize(err)
}

// ChangeScienceArticle archives, restores or moves an article through its
// statuses. Ready and later require a clean revision equal to the draft.
func (s *Store) ChangeScienceArticle(ctx context.Context, project, id, key, action, status string, version int) (ScienceArticle, error) {
	var out ScienceArticle
	valid := map[string]bool{"archive": true, "restore": true, "status": true}
	if !validOperationKey(key) || version < 1 || !valid[action] || (action == "status" && !slices.Contains(ScienceArticleStatuses, status)) {
		return out, scienceInvalid("choose archive, restore or a valid status")
	}
	hash := alienHash([]any{id, action, status, version})
	err := s.tx(ctx, func(tx pgx.Tx) error {
		if !science.UUID(id) {
			return ErrNotFound
		}
		replay, err := articleReplay(ctx, tx, project, id, key, hash)
		if err != nil {
			return err
		}
		a, err := articleGet(ctx, tx, project, id, false)
		if err != nil || replay {
			out = a
			return err
		}
		if a.Version != version {
			return scienceConflict(fmt.Sprintf("the article changed elsewhere (now version %d); reload to continue", a.Version))
		}
		switch action {
		case "archive":
			_, err = tx.Exec(ctx, `UPDATE science_articles SET archived_at=now(),version=version+1,operation_key=$3,request_hash=$4,actor=$5,updated_at=now() WHERE project_id=$1 AND id=$2`, project, id, key, hash, auditActor(ctx, "user"))
		case "restore":
			_, err = tx.Exec(ctx, `UPDATE science_articles SET archived_at=NULL,version=version+1,operation_key=$3,request_hash=$4,actor=$5,updated_at=now() WHERE project_id=$1 AND id=$2`, project, id, key, hash, auditActor(ctx, "user"))
		case "status":
			if err = articleStatusAllowed(ctx, tx, project, a, status); err != nil {
				return err
			}
			_, err = tx.Exec(ctx, `UPDATE science_articles SET status=$3,version=version+1,operation_key=$4,request_hash=$5,actor=$6,updated_at=now() WHERE project_id=$1 AND id=$2`, project, id, status, key, hash, auditActor(ctx, "user"))
		}
		if err != nil {
			return err
		}
		if out, err = articleGet(ctx, tx, project, id, false); err != nil {
			return err
		}
		return event(ctx, tx, "", "user", "science.article."+action, id, map[string]any{"project_id": project, "status": out.Status, "revision": out.Revision})
	})
	return out, normalize(err)
}

func articleStatusAllowed(ctx context.Context, tx pgx.Tx, project string, a ScienceArticle, status string) error {
	if a.ArchivedAt != nil {
		return scienceConflict("restore the article before changing its status")
	}
	if status == "draft" || status == "withdrawn" {
		return nil
	}
	if a.Revision == 0 {
		return scienceConflict("save a revision before moving the article out of draft")
	}
	if status == "review" {
		return nil
	}
	lib, err := loadScienceLibrary(ctx, tx, project)
	if err != nil {
		return err
	}
	_, _, hash := articleContent(a, lib)
	latest, err := revisionGet(ctx, tx, project, a.ID, a.Revision, false)
	if err != nil {
		return err
	}
	if latest.ContentSHA256 != hash {
		return scienceConflict(fmt.Sprintf("the draft has changes after revision %d; save a revision first", a.Revision))
	}
	if hasErrors(latest.Diagnostics) {
		return scienceConflict(fmt.Sprintf("revision %d has unresolved problems such as unknown citations or missing files", a.Revision))
	}
	if status == "published" && a.PublicationID == nil {
		return scienceConflict("link the research output that records the DOI or URL before marking the article published")
	}
	return nil
}

// ---- sources for export and PDF builds ----

type ScienceSourceFile struct {
	Path      string
	Version   int
	SHA256    string
	MediaType string
	Data      []byte
}

// ScienceArticleSource is everything needed to export or build one state of
// an article: the draft (Revision 0) or a saved revision.
type ScienceArticleSource struct {
	Article       ScienceArticle
	Revision      int
	ContentSHA256 string
	Document      *manuscript.Document
	Entries       []manuscript.Entry
	Files         []ScienceSourceFile
	At            time.Time
}

const maxScienceSourceBytes = 200 << 20

func (s *Store) ScienceArticleSource(ctx context.Context, project, id string, revision int) (ScienceArticleSource, error) {
	var out ScienceArticleSource
	err := s.tx(ctx, func(tx pgx.Tx) error {
		a, err := articleGet(ctx, tx, project, id, false)
		if err != nil {
			return err
		}
		lib, err := loadScienceLibrary(ctx, tx, project)
		if err != nil {
			return err
		}
		out.Article, out.Revision = a, revision
		var refs []ScienceRevisionFile
		var bib []ScienceRevisionEntry
		if revision == 0 {
			var content scienceContent
			content, out.Document, out.ContentSHA256 = articleContent(a, lib)
			refs, bib, out.At = content.Files, content.Bibliography, a.UpdatedAt
		} else {
			r, err := revisionGet(ctx, tx, project, id, revision, true)
			if err != nil {
				return err
			}
			a.Title, a.Abstract, a.Authors, a.Keywords, a.Attachments, a.Engine, a.Body = r.Title, r.Abstract, r.Authors, r.Keywords, r.Attachments, r.Engine, r.Body
			out.Article, out.ContentSHA256, out.At = a, r.ContentSHA256, r.CreatedAt
			refs, bib = r.Files, r.Bibliography
			known := manuscript.Known{Keys: map[string]bool{}, Files: map[string]bool{}}
			for _, e := range bib {
				known.Keys[e.CiteKey] = true
			}
			for _, f := range refs {
				known.Files[f.Path] = true
			}
			out.Document = AnalyzeScienceArticle(a.Format, a.Body, known)
		}
		for _, e := range bib {
			entries, _ := manuscript.ParseBibTeX(e.BibTeX)
			out.Entries = append(out.Entries, entries...)
		}
		total := 0
		for _, f := range refs {
			var file ScienceSourceFile
			err := tx.QueryRow(ctx, `SELECT f.path,v.number,v.sha256,v.media_type,v.content FROM science_files f JOIN science_file_versions v ON v.file_id=f.id AND v.organization_id=f.organization_id WHERE f.project_id=$1 AND f.path=$2 AND v.number=$3`, project, f.Path, f.Version).Scan(&file.Path, &file.Version, &file.SHA256, &file.MediaType, &file.Data)
			if err != nil {
				return err
			}
			if total += len(file.Data); total > maxScienceSourceBytes {
				return scienceInvalid("the article's files exceed 200 MiB")
			}
			out.Files = append(out.Files, file)
		}
		return nil
	})
	return out, normalize(err)
}

// ScienceArticleBuild records one PDF build. A draft build keeps its PDF
// only while it is among the article's three newest previews.
type ScienceArticleBuild struct {
	ID           string    `json:"id"`
	ArticleID    string    `json:"article_id"`
	Revision     *int      `json:"revision"`
	Status       string    `json:"status"`
	Builder      string    `json:"builder"`
	Engine       string    `json:"engine"`
	SourceSHA256 string    `json:"source_sha256"`
	PDFSHA256    *string   `json:"pdf_sha256"`
	PDFBytes     *int      `json:"pdf_bytes"`
	HasPDF       bool      `json:"has_pdf"`
	Log          string    `json:"log"`
	DurationMS   int       `json:"duration_ms"`
	Actor        string    `json:"actor"`
	CreatedAt    time.Time `json:"created_at"`
}

type ScienceBuildInput struct {
	Revision     int
	Status       string
	Builder      string
	Engine       string
	SourceSHA256 string
	PDF          []byte
	Log          string
	Duration     time.Duration
}

const buildColumns = `id::text,article_id::text,revision,status,builder,engine,source_sha256,pdf_sha256,pdf_bytes,pdf IS NOT NULL,log,duration_ms,actor,created_at`

func scanBuild(row pgx.Row) (ScienceArticleBuild, error) {
	var b ScienceArticleBuild
	err := row.Scan(&b.ID, &b.ArticleID, &b.Revision, &b.Status, &b.Builder, &b.Engine, &b.SourceSHA256, &b.PDFSHA256, &b.PDFBytes, &b.HasPDF, &b.Log, &b.DurationMS, &b.Actor, &b.CreatedAt)
	return b, normalize(err)
}

const scienceDraftPreviews = 3

func (s *Store) RecordScienceArticleBuild(ctx context.Context, project, id string, in ScienceBuildInput) (ScienceArticleBuild, error) {
	var out ScienceArticleBuild
	if len(in.Log) > 40000 {
		in.Log = in.Log[len(in.Log)-40000:]
		for !utf8.ValidString(in.Log) && len(in.Log) > 0 {
			in.Log = in.Log[1:]
		}
	}
	in.Log = strings.ToValidUTF8(strings.ReplaceAll(in.Log, "\x00", ""), "?")
	err := s.tx(ctx, func(tx pgx.Tx) error {
		if _, err := articleGet(ctx, tx, project, id, false); err != nil {
			return err
		}
		var pdf any
		var pdfHash *string
		var pdfBytes *int
		if in.Status == "succeeded" {
			h, n := manuscript.SHA256(in.PDF), len(in.PDF)
			pdf, pdfHash, pdfBytes = in.PDF, &h, &n
		}
		var revision *int
		if in.Revision > 0 {
			revision = &in.Revision
		}
		buildID := uuid.NewString()
		if _, err := tx.Exec(ctx, `INSERT INTO science_article_builds(id,project_id,article_id,revision,status,builder,engine,source_sha256,pdf,pdf_sha256,pdf_bytes,log,duration_ms,actor) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14)`,
			buildID, project, id, revision, in.Status, in.Builder, in.Engine, in.SourceSHA256, pdf, pdfHash, pdfBytes, in.Log, in.Duration.Milliseconds(), auditActor(ctx, "user")); err != nil {
			return err
		}
		if in.Revision == 0 {
			if _, err := tx.Exec(ctx, `UPDATE science_article_builds SET pdf=NULL WHERE project_id=$1 AND article_id=$2 AND revision IS NULL AND pdf IS NOT NULL AND id NOT IN (SELECT id FROM science_article_builds WHERE project_id=$1 AND article_id=$2 AND revision IS NULL AND pdf IS NOT NULL ORDER BY created_at DESC,id DESC LIMIT $3)`, project, id, scienceDraftPreviews); err != nil {
				return err
			}
		}
		var err error
		if out, err = scanBuild(tx.QueryRow(ctx, `SELECT `+buildColumns+` FROM science_article_builds WHERE project_id=$1 AND id=$2`, project, buildID)); err != nil {
			return err
		}
		return event(ctx, tx, "", "user", "science.article.built", id, map[string]any{"project_id": project, "build_id": buildID, "revision": in.Revision, "status": in.Status, "pdf_sha256": pdfHash, "source_sha256": in.SourceSHA256})
	})
	return out, normalize(err)
}

// ScienceRevisionBuild returns an earlier successful build of exactly this
// revision source, so a revision PDF is built once.
func (s *Store) ScienceRevisionBuild(ctx context.Context, project, id string, revision int, source, builder, engine string) (*ScienceArticleBuild, error) {
	var out *ScienceArticleBuild
	err := s.tx(ctx, func(tx pgx.Tx) error {
		b, err := scanBuild(tx.QueryRow(ctx, `SELECT `+buildColumns+` FROM science_article_builds WHERE project_id=$1 AND article_id::text=$2 AND revision=$3 AND source_sha256=$4 AND builder=$5 AND engine=$6 AND status='succeeded' ORDER BY created_at LIMIT 1`, project, id, revision, source, builder, engine))
		if errors.Is(err, ErrNotFound) {
			return nil
		}
		out = &b
		return err
	})
	return out, normalize(err)
}

// ScienceRevisionPDF returns the newest successful build of a permanent
// revision that still holds its PDF, or nil when there is none. Revision PDFs
// are never pruned, so this finds one however many builds came after it.
func (s *Store) ScienceRevisionPDF(ctx context.Context, project, id string, revision int) (*ScienceArticleBuild, []byte, error) {
	var out *ScienceArticleBuild
	var pdf []byte
	err := s.tx(ctx, func(tx pgx.Tx) error {
		if !science.UUID(id) || revision < 1 {
			return nil
		}
		b, err := scanBuild(tx.QueryRow(ctx, `SELECT `+buildColumns+` FROM science_article_builds WHERE project_id=$1 AND article_id=$2 AND revision=$3 AND status='succeeded' AND pdf IS NOT NULL ORDER BY created_at DESC,id DESC LIMIT 1`, project, id, revision))
		if errors.Is(err, ErrNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
		if err = tx.QueryRow(ctx, `SELECT pdf FROM science_article_builds WHERE project_id=$1 AND id=$2`, project, b.ID).Scan(&pdf); err != nil {
			return err
		}
		out = &b
		return nil
	})
	return out, pdf, normalize(err)
}

func (s *Store) ScienceArticleBuilds(ctx context.Context, project, id string) ([]ScienceArticleBuild, error) {
	out := []ScienceArticleBuild{}
	err := s.tx(ctx, func(tx pgx.Tx) error {
		if _, err := articleGet(ctx, tx, project, id, false); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, `SELECT `+buildColumns+` FROM science_article_builds WHERE project_id=$1 AND article_id=$2 ORDER BY created_at DESC,id DESC LIMIT 20`, project, id)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			b, err := scanBuild(rows)
			if err != nil {
				return err
			}
			out = append(out, b)
		}
		return rows.Err()
	})
	return out, normalize(err)
}

func (s *Store) ScienceArticleBuildPDF(ctx context.Context, project, id, build string) (ScienceArticleBuild, []byte, error) {
	var out ScienceArticleBuild
	var pdf []byte
	err := s.tx(ctx, func(tx pgx.Tx) error {
		if !science.UUID(id) || !science.UUID(build) {
			return ErrNotFound
		}
		var err error
		if out, err = scanBuild(tx.QueryRow(ctx, `SELECT `+buildColumns+` FROM science_article_builds WHERE project_id=$1 AND article_id=$2 AND id=$3`, project, id, build)); err != nil {
			return err
		}
		if !out.HasPDF {
			return ErrNotFound
		}
		return tx.QueryRow(ctx, `SELECT pdf FROM science_article_builds WHERE project_id=$1 AND id=$2`, project, build).Scan(&pdf)
	})
	return out, pdf, normalize(err)
}
