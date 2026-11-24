package state

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"paro/internal/science"
	"paro/internal/science/manuscript"
)

const (
	ScienceFileMaxBytes = 25 << 20
	ScienceProjectQuota = 1 << 30
)

// ScienceFile is a project file and its newest version.
type ScienceFile struct {
	ID          string     `json:"id"`
	ProjectID   string     `json:"project_id"`
	Path        string     `json:"path"`
	Description string     `json:"description"`
	Version     int        `json:"version"`
	SHA256      string     `json:"sha256"`
	Bytes       int64      `json:"bytes"`
	MediaType   string     `json:"media_type"`
	Actor       string     `json:"actor"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
	ArchivedAt  *time.Time `json:"archived_at"`
}

type ScienceFileVersion struct {
	ID        string    `json:"id"`
	FileID    string    `json:"file_id"`
	Number    int       `json:"number"`
	SHA256    string    `json:"sha256"`
	Bytes     int64     `json:"bytes"`
	MediaType string    `json:"media_type"`
	Note      string    `json:"note"`
	Actor     string    `json:"actor"`
	CreatedAt time.Time `json:"created_at"`
}

type ScienceUpload struct {
	Path        string
	MediaType   string
	Note        string
	Description string
	Data        []byte
	Key         string
}

type ScienceUsage struct {
	Bytes int64 `json:"bytes"`
	Quota int64 `json:"quota"`
	Files int   `json:"files"`
}

var mediaTypeRe = regexp.MustCompile(`^[a-z0-9.+-]+/[a-z0-9.+-]+$`)

// NormalizeMediaType keeps a declared type when it is well formed.
func NormalizeMediaType(value string) string {
	value = strings.ToLower(strings.TrimSpace(strings.SplitN(value, ";", 2)[0]))
	if len(value) > 100 || !mediaTypeRe.MatchString(value) {
		return "application/octet-stream"
	}
	return value
}

const fileColumns = `f.id::text,f.project_id,f.path,f.description,f.version,COALESCE(v.sha256,''),COALESCE(v.bytes,0),COALESCE(v.media_type,''),f.actor,f.created_at,f.updated_at,f.archived_at`
const fileFrom = ` FROM science_files f LEFT JOIN science_file_versions v ON v.file_id=f.id AND v.number=f.version AND v.organization_id=f.organization_id`

func scanFile(row pgx.Row) (ScienceFile, error) {
	var f ScienceFile
	err := row.Scan(&f.ID, &f.ProjectID, &f.Path, &f.Description, &f.Version, &f.SHA256, &f.Bytes, &f.MediaType, &f.Actor, &f.CreatedAt, &f.UpdatedAt, &f.ArchivedAt)
	return f, normalize(err)
}

const versionColumns = `id::text,file_id::text,number,sha256,bytes,media_type,note,actor,created_at`

func scanFileVersion(row pgx.Row) (ScienceFileVersion, error) {
	var v ScienceFileVersion
	err := row.Scan(&v.ID, &v.FileID, &v.Number, &v.SHA256, &v.Bytes, &v.MediaType, &v.Note, &v.Actor, &v.CreatedAt)
	return v, normalize(err)
}

func (s *Store) ScienceFiles(ctx context.Context, project string, archived bool) ([]ScienceFile, ScienceUsage, error) {
	out, usage := []ScienceFile{}, ScienceUsage{Quota: ScienceProjectQuota}
	err := s.tx(ctx, func(tx pgx.Tx) error {
		if err := scienceProject(ctx, tx, project); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, `SELECT `+fileColumns+fileFrom+` WHERE f.project_id=$1 AND (f.archived_at IS NULL OR $2) ORDER BY f.path LIMIT 2000`, project, archived)
		if err != nil {
			return err
		}
		for rows.Next() {
			f, err := scanFile(rows)
			if err != nil {
				rows.Close()
				return err
			}
			out = append(out, f)
		}
		rows.Close()
		if err = rows.Err(); err != nil {
			return err
		}
		return tx.QueryRow(ctx, `SELECT COALESCE(sum(bytes),0),(SELECT count(*) FROM science_files WHERE project_id=$1 AND archived_at IS NULL) FROM science_file_versions WHERE project_id=$1`, project).Scan(&usage.Bytes, &usage.Files)
	})
	return out, usage, normalize(err)
}

// UploadScienceFile stores a new version of the file at Path. Uploading the
// bytes of the newest version again changes nothing. Every version counts
// toward the project's storage quota, because versions are permanent.
func (s *Store) UploadScienceFile(ctx context.Context, project string, in ScienceUpload) (ScienceFile, ScienceFileVersion, error) {
	var file ScienceFile
	var version ScienceFileVersion
	in.Note, in.Description = strings.TrimSpace(in.Note), strings.TrimSpace(in.Description)
	if !validOperationKey(in.Key) || !manuscript.ValidPath(in.Path) {
		return file, version, scienceInvalid("use a path such as figures/plot.png: letters, digits, dot, dash and underscore, no hidden names")
	}
	if len(in.Data) > ScienceFileMaxBytes {
		return file, version, scienceInvalid("files are limited to 25 MiB")
	}
	if utf8.RuneCountInString(in.Note) > 500 || utf8.RuneCountInString(in.Description) > 2000 {
		return file, version, scienceInvalid("the note is limited to 500 characters and the description to 2,000")
	}
	media := NormalizeMediaType(in.MediaType)
	sum := manuscript.SHA256(in.Data)
	err := s.tx(ctx, func(tx pgx.Tx) error {
		if err := scienceProject(ctx, tx, project); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1,0))", OrganizationID(ctx)+":"+project+":science-files"); err != nil {
			return err
		}
		prior, err := scanFileVersion(tx.QueryRow(ctx, `SELECT `+versionColumns+` FROM science_file_versions WHERE project_id=$1 AND operation_key=$2`, project, in.Key))
		if err == nil {
			version = prior
			file, err = scanFile(tx.QueryRow(ctx, `SELECT `+fileColumns+fileFrom+` WHERE f.project_id=$1 AND f.id=$2`, project, prior.FileID))
			if err == nil && (file.Path != in.Path || prior.SHA256 != sum) {
				return scienceConflict("this operation key was already used for a different upload")
			}
			return err
		}
		if !errors.Is(err, ErrNotFound) {
			return err
		}
		file, err = scanFile(tx.QueryRow(ctx, `SELECT `+fileColumns+fileFrom+` WHERE f.project_id=$1 AND f.path=$2 FOR UPDATE OF f`, project, in.Path))
		if errors.Is(err, ErrNotFound) {
			id := uuid.NewString()
			if _, err = tx.Exec(ctx, `INSERT INTO science_files(id,project_id,path,description,actor) VALUES($1,$2,$3,$4,$5)`, id, project, in.Path, in.Description, auditActor(ctx, "user")); err != nil {
				return err
			}
			file = ScienceFile{ID: id, Path: in.Path}
		} else if err != nil {
			return err
		}
		if file.Version > 0 && file.SHA256 == sum {
			if file.ArchivedAt != nil {
				if _, err = tx.Exec(ctx, `UPDATE science_files SET archived_at=NULL,updated_at=now(),actor=$3 WHERE project_id=$1 AND id=$2`, project, file.ID, auditActor(ctx, "user")); err != nil {
					return err
				}
			}
			version, err = scanFileVersion(tx.QueryRow(ctx, `SELECT `+versionColumns+` FROM science_file_versions WHERE project_id=$1 AND file_id=$2 AND number=$3`, project, file.ID, file.Version))
			if err != nil {
				return err
			}
			file, err = scanFile(tx.QueryRow(ctx, `SELECT `+fileColumns+fileFrom+` WHERE f.project_id=$1 AND f.id=$2`, project, file.ID))
			return err
		}
		var used int64
		if err = tx.QueryRow(ctx, `SELECT COALESCE(sum(bytes),0) FROM science_file_versions WHERE project_id=$1`, project).Scan(&used); err != nil {
			return err
		}
		if used+int64(len(in.Data)) > ScienceProjectQuota {
			return scienceConflict(fmt.Sprintf("the project's 1 GiB file storage is full (%d MiB used); archive is not deletion, so contact an administrator", used>>20))
		}
		number := file.Version + 1
		if _, err = tx.Exec(ctx, `INSERT INTO science_file_versions(id,project_id,file_id,number,sha256,bytes,media_type,content,note,operation_key,actor) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)`,
			uuid.NewString(), project, file.ID, number, sum, len(in.Data), media, in.Data, in.Note, in.Key, auditActor(ctx, "user")); err != nil {
			return err
		}
		description := file.Description
		if in.Description != "" {
			description = in.Description
		}
		if _, err = tx.Exec(ctx, `UPDATE science_files SET version=$3,description=$4,archived_at=NULL,updated_at=now(),actor=$5 WHERE project_id=$1 AND id=$2`, project, file.ID, number, description, auditActor(ctx, "user")); err != nil {
			return err
		}
		if file, err = scanFile(tx.QueryRow(ctx, `SELECT `+fileColumns+fileFrom+` WHERE f.project_id=$1 AND f.id=$2`, project, file.ID)); err != nil {
			return err
		}
		if version, err = scanFileVersion(tx.QueryRow(ctx, `SELECT `+versionColumns+` FROM science_file_versions WHERE project_id=$1 AND file_id=$2 AND number=$3`, project, file.ID, number)); err != nil {
			return err
		}
		return event(ctx, tx, "", "user", "science.file.uploaded", file.ID, map[string]any{"project_id": project, "path": file.Path, "version": number, "sha256": sum, "bytes": len(in.Data)})
	})
	return file, version, normalize(err)
}

func (s *Store) ScienceFileVersions(ctx context.Context, project, id string) ([]ScienceFileVersion, error) {
	out := []ScienceFileVersion{}
	err := s.tx(ctx, func(tx pgx.Tx) error {
		if !science.UUID(id) {
			return ErrNotFound
		}
		if _, err := scanFile(tx.QueryRow(ctx, `SELECT `+fileColumns+fileFrom+` WHERE f.project_id=$1 AND f.id=$2`, project, id)); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, `SELECT `+versionColumns+` FROM science_file_versions WHERE project_id=$1 AND file_id=$2 ORDER BY number DESC LIMIT 200`, project, id)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			v, err := scanFileVersion(rows)
			if err != nil {
				return err
			}
			out = append(out, v)
		}
		return rows.Err()
	})
	return out, normalize(err)
}

// ScienceFileContent returns one version's bytes; version 0 means the newest.
func (s *Store) ScienceFileContent(ctx context.Context, project, id string, version int) (ScienceFile, ScienceFileVersion, []byte, error) {
	var file ScienceFile
	var v ScienceFileVersion
	var data []byte
	err := s.tx(ctx, func(tx pgx.Tx) error {
		if !science.UUID(id) || version < 0 {
			return ErrNotFound
		}
		var err error
		if file, err = scanFile(tx.QueryRow(ctx, `SELECT `+fileColumns+fileFrom+` WHERE f.project_id=$1 AND f.id=$2`, project, id)); err != nil {
			return err
		}
		if version == 0 {
			version = file.Version
		}
		if v, err = scanFileVersion(tx.QueryRow(ctx, `SELECT `+versionColumns+` FROM science_file_versions WHERE project_id=$1 AND file_id=$2 AND number=$3`, project, id, version)); err != nil {
			return err
		}
		return tx.QueryRow(ctx, `SELECT content FROM science_file_versions WHERE project_id=$1 AND id=$2`, project, v.ID).Scan(&data)
	})
	return file, v, data, normalize(err)
}

func (s *Store) ChangeScienceFile(ctx context.Context, project, id, action string) (ScienceFile, error) {
	var out ScienceFile
	if action != "archive" && action != "restore" {
		return out, scienceInvalid("choose archive or restore")
	}
	err := s.tx(ctx, func(tx pgx.Tx) error {
		if !science.UUID(id) {
			return ErrNotFound
		}
		value := "now()"
		if action == "restore" {
			value = "NULL"
		}
		tag, err := tx.Exec(ctx, `UPDATE science_files SET archived_at=`+value+`,updated_at=now(),actor=$3 WHERE project_id=$1 AND id=$2 AND (archived_at IS NULL)=($4='archive')`, project, id, auditActor(ctx, "user"), action)
		if err != nil {
			return err
		}
		if out, err = scanFile(tx.QueryRow(ctx, `SELECT `+fileColumns+fileFrom+` WHERE f.project_id=$1 AND f.id=$2`, project, id)); err != nil || tag.RowsAffected() == 0 {
			return err
		}
		return event(ctx, tx, "", "user", "science.file."+action, id, map[string]string{"project_id": project, "path": out.Path})
	})
	return out, normalize(err)
}

// ---- bibliography ----

// ScienceBibEntry is one bibliography entry with its display label.
type ScienceBibEntry struct {
	ID           string            `json:"id"`
	ProjectID    string            `json:"project_id"`
	CiteKey      string            `json:"cite_key"`
	EntryType    string            `json:"entry_type"`
	Fields       map[string]string `json:"fields"`
	PaperID      *string           `json:"paper_id"`
	DOIStatus    string            `json:"doi_status"`
	DOICheckedAt *time.Time        `json:"doi_checked_at"`
	DOIRecord    map[string]any    `json:"doi_record"`
	Version      int               `json:"version"`
	Short        string            `json:"short"`
	BibTeX       string            `json:"bibtex"`
	Actor        string            `json:"actor"`
	CreatedAt    time.Time         `json:"created_at"`
	UpdatedAt    time.Time         `json:"updated_at"`
	ArchivedAt   *time.Time        `json:"archived_at"`
}

type ScienceBibInput struct {
	CiteKey   string            `json:"cite_key"`
	EntryType string            `json:"entry_type"`
	Fields    map[string]string `json:"fields"`
	PaperID   string            `json:"paper_id"`
	Version   int               `json:"version"`
}

const bibColumns = `id::text,project_id,cite_key,entry_type,fields,paper_id::text,doi_status,doi_checked_at,doi_record,version,actor,created_at,updated_at,archived_at`

func scanBib(row pgx.Row) (ScienceBibEntry, error) {
	var e ScienceBibEntry
	var fields, record []byte
	err := row.Scan(&e.ID, &e.ProjectID, &e.CiteKey, &e.EntryType, &fields, &e.PaperID, &e.DOIStatus, &e.DOICheckedAt, &record, &e.Version, &e.Actor, &e.CreatedAt, &e.UpdatedAt, &e.ArchivedAt)
	if err == nil {
		err = json.Unmarshal(fields, &e.Fields)
	}
	if err == nil && record != nil {
		err = json.Unmarshal(record, &e.DOIRecord)
	}
	if err == nil {
		entry := manuscript.Entry{Key: e.CiteKey, Type: e.EntryType, Fields: e.Fields}
		e.Short, e.BibTeX = entry.Short(), entry.BibTeX()
	}
	return e, normalize(err)
}

func bibGet(ctx context.Context, tx pgx.Tx, project, id string, lock bool) (ScienceBibEntry, error) {
	if !science.UUID(id) {
		return ScienceBibEntry{}, ErrNotFound
	}
	q := `SELECT ` + bibColumns + ` FROM science_bibliography WHERE project_id=$1 AND id=$2`
	if lock {
		q += " FOR UPDATE"
	}
	return scanBib(tx.QueryRow(ctx, q, project, id))
}

func validBib(in *ScienceBibInput) (manuscript.Entry, error) {
	in.CiteKey, in.EntryType = strings.TrimSpace(in.CiteKey), strings.ToLower(strings.TrimSpace(in.EntryType))
	clean := map[string]string{}
	for k, v := range in.Fields {
		k, v = strings.ToLower(strings.TrimSpace(k)), strings.TrimSpace(v)
		if v != "" {
			clean[k] = v
		}
	}
	if doi := clean["doi"]; doi != "" {
		if normal, ok := manuscript.NormalizeDOI(doi); ok {
			clean["doi"] = normal
		}
	}
	in.Fields = clean
	e := manuscript.Entry{Key: in.CiteKey, Type: in.EntryType, Fields: clean}
	if err := e.Validate(); err != nil {
		return e, scienceInvalid(err.Error())
	}
	if in.PaperID != "" && !science.UUID(in.PaperID) {
		return e, scienceInvalid("the linked paper must be a research record ID")
	}
	return e, nil
}

// ScienceBibliography lists up to scienceBibliographyPage entries for the
// library view. Code that needs every entry uses ScienceBibliographyAll or
// ScienceBibEntry instead of scanning this capped list.
func (s *Store) ScienceBibliography(ctx context.Context, project string, archived bool) ([]ScienceBibEntry, error) {
	return s.scienceBibliography(ctx, project, archived, scienceBibliographyPage)
}

// ScienceBibliographyAll returns every active entry, for references.bib.
func (s *Store) ScienceBibliographyAll(ctx context.Context, project string) ([]ScienceBibEntry, error) {
	return s.scienceBibliography(ctx, project, false, 0)
}

// ScienceBibEntry returns one entry, archived or not.
func (s *Store) ScienceBibEntry(ctx context.Context, project, id string) (ScienceBibEntry, error) {
	var out ScienceBibEntry
	err := s.tx(ctx, func(tx pgx.Tx) error {
		if err := scienceProject(ctx, tx, project); err != nil {
			return err
		}
		var err error
		out, err = bibGet(ctx, tx, project, id, false)
		return err
	})
	return out, normalize(err)
}

const scienceBibliographyPage = 5000

func (s *Store) scienceBibliography(ctx context.Context, project string, archived bool, limit int) ([]ScienceBibEntry, error) {
	out := []ScienceBibEntry{}
	err := s.tx(ctx, func(tx pgx.Tx) error {
		if err := scienceProject(ctx, tx, project); err != nil {
			return err
		}
		// LIMIT NULL is no limit.
		var max *int
		if limit > 0 {
			max = &limit
		}
		rows, err := tx.Query(ctx, `SELECT `+bibColumns+` FROM science_bibliography WHERE project_id=$1 AND (archived_at IS NULL OR $2) ORDER BY cite_key LIMIT $3`, project, archived, max)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			e, err := scanBib(rows)
			if err != nil {
				return err
			}
			out = append(out, e)
		}
		return rows.Err()
	})
	return out, normalize(err)
}

// SaveScienceBibEntry creates an entry (id "") or replaces one at Version.
// Creating the same key with the same content again returns the entry.
func (s *Store) SaveScienceBibEntry(ctx context.Context, project, id string, in ScienceBibInput) (ScienceBibEntry, error) {
	var out ScienceBibEntry
	if _, err := validBib(&in); err != nil {
		return out, err
	}
	err := s.tx(ctx, func(tx pgx.Tx) error {
		if err := scienceProject(ctx, tx, project); err != nil {
			return err
		}
		if in.PaperID != "" {
			if err := scienceReferences(ctx, tx, project, []science.Reference{{ID: in.PaperID, Kinds: []string{"paper"}}}); err != nil {
				return err
			}
		}
		if id == "" {
			if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1,0))", OrganizationID(ctx)+":"+project+":bib:"+in.CiteKey); err != nil {
				return err
			}
			existing, err := scanBib(tx.QueryRow(ctx, `SELECT `+bibColumns+` FROM science_bibliography WHERE project_id=$1 AND cite_key=$2`, project, in.CiteKey))
			if err == nil {
				if existing.EntryType == in.EntryType && string(jsonBytes(existing.Fields)) == string(jsonBytes(in.Fields)) && existing.ArchivedAt == nil {
					out = existing
					return nil
				}
				return scienceConflict("cite key " + in.CiteKey + " is already in the bibliography; edit that entry or choose another key")
			}
			if !errors.Is(err, ErrNotFound) {
				return err
			}
			id = uuid.NewString()
			if _, err = tx.Exec(ctx, `INSERT INTO science_bibliography(id,project_id,cite_key,entry_type,fields,paper_id,actor) VALUES($1,$2,$3,$4,$5,NULLIF($6,'')::uuid,$7)`, id, project, in.CiteKey, in.EntryType, jsonBytes(in.Fields), in.PaperID, auditActor(ctx, "user")); err != nil {
				return err
			}
		} else {
			current, err := bibGet(ctx, tx, project, id, true)
			if err != nil {
				return err
			}
			if current.Version != in.Version {
				return scienceConflict(fmt.Sprintf("the entry changed elsewhere (now version %d); reload to continue", current.Version))
			}
			doiChanged := current.Fields["doi"] != in.Fields["doi"]
			if _, err = tx.Exec(ctx, `UPDATE science_bibliography SET cite_key=$3,entry_type=$4,fields=$5,paper_id=NULLIF($6,'')::uuid,version=version+1,actor=$7,updated_at=now(),
			 doi_status=CASE WHEN $8 THEN 'unchecked' ELSE doi_status END,doi_checked_at=CASE WHEN $8 THEN NULL ELSE doi_checked_at END,doi_record=CASE WHEN $8 THEN NULL ELSE doi_record END WHERE project_id=$1 AND id=$2`,
				project, id, in.CiteKey, in.EntryType, jsonBytes(in.Fields), in.PaperID, auditActor(ctx, "user"), doiChanged); err != nil {
				return err
			}
		}
		var err error
		if out, err = bibGet(ctx, tx, project, id, false); err != nil {
			return err
		}
		return event(ctx, tx, "", "user", "science.bibliography.saved", id, map[string]string{"project_id": project, "cite_key": out.CiteKey})
	})
	if c := (*Conflict)(nil); errors.As(err, &c) && c.Message == "record already exists" {
		return out, scienceConflict("cite key " + in.CiteKey + " is already in the bibliography")
	}
	return out, normalize(err)
}

func (s *Store) ChangeScienceBibEntry(ctx context.Context, project, id, action string, version int) (ScienceBibEntry, error) {
	var out ScienceBibEntry
	if action != "archive" && action != "restore" {
		return out, scienceInvalid("choose archive or restore")
	}
	err := s.tx(ctx, func(tx pgx.Tx) error {
		current, err := bibGet(ctx, tx, project, id, true)
		if err != nil {
			return err
		}
		if (current.ArchivedAt == nil) != (action == "archive") {
			out = current
			return nil
		}
		if current.Version != version {
			return scienceConflict(fmt.Sprintf("the entry changed elsewhere (now version %d); reload to continue", current.Version))
		}
		value := "now()"
		if action == "restore" {
			value = "NULL"
		}
		if _, err = tx.Exec(ctx, `UPDATE science_bibliography SET archived_at=`+value+`,version=version+1,actor=$3,updated_at=now() WHERE project_id=$1 AND id=$2`, project, id, auditActor(ctx, "user")); err != nil {
			return err
		}
		if out, err = bibGet(ctx, tx, project, id, false); err != nil {
			return err
		}
		return event(ctx, tx, "", "user", "science.bibliography."+action, id, map[string]string{"project_id": project, "cite_key": out.CiteKey})
	})
	return out, normalize(err)
}

type ScienceImportResult struct {
	Created  []ScienceBibEntry    `json:"created"`
	Existing []string             `json:"existing"`
	Problems []manuscript.Problem `json:"problems"`
}

// ImportScienceBibliography adds parsed entries whose keys are new. Keys that
// already exist are listed, never overwritten.
func (s *Store) ImportScienceBibliography(ctx context.Context, project string, entries []manuscript.Entry, problems []manuscript.Problem) (ScienceImportResult, error) {
	out := ScienceImportResult{Created: []ScienceBibEntry{}, Existing: []string{}, Problems: problems}
	if len(entries) > 2000 {
		return out, scienceInvalid("import at most 2,000 entries at a time")
	}
	err := s.tx(ctx, func(tx pgx.Tx) error {
		if err := scienceProject(ctx, tx, project); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1,0))", OrganizationID(ctx)+":"+project+":bib-import"); err != nil {
			return err
		}
		seen := map[string]bool{}
		for _, e := range entries {
			if seen[e.Key] {
				out.Problems = append(out.Problems, manuscript.Problem{Key: e.Key, Message: "the file lists this key twice; the first entry was used"})
				continue
			}
			seen[e.Key] = true
			id := uuid.NewString()
			tag, err := tx.Exec(ctx, `INSERT INTO science_bibliography(id,project_id,cite_key,entry_type,fields,actor) VALUES($1,$2,$3,$4,$5,$6) ON CONFLICT(organization_id,project_id,cite_key) DO NOTHING`, id, project, e.Key, e.Type, jsonBytes(e.Fields), auditActor(ctx, "user"))
			if err != nil {
				return err
			}
			if tag.RowsAffected() == 0 {
				out.Existing = append(out.Existing, e.Key)
				continue
			}
			created, err := bibGet(ctx, tx, project, id, false)
			if err != nil {
				return err
			}
			out.Created = append(out.Created, created)
		}
		return event(ctx, tx, "", "user", "science.bibliography.imported", project, map[string]int{"created": len(out.Created), "existing": len(out.Existing), "problems": len(out.Problems)})
	})
	return out, normalize(err)
}

// RecordScienceDOICheck stores what the DOI registry returned for an entry.
func (s *Store) RecordScienceDOICheck(ctx context.Context, project, id, doi, status string, record map[string]any) (ScienceBibEntry, error) {
	var out ScienceBibEntry
	if status != "verified" && status != "mismatch" && status != "not_found" {
		return out, ErrInvalid
	}
	err := s.tx(ctx, func(tx pgx.Tx) error {
		current, err := bibGet(ctx, tx, project, id, true)
		if err != nil {
			return err
		}
		if current.Fields["doi"] != doi {
			return scienceConflict("the entry's DOI changed during the check; check again")
		}
		if _, err = tx.Exec(ctx, `UPDATE science_bibliography SET doi_status=$3,doi_checked_at=now(),doi_record=$4,updated_at=now() WHERE project_id=$1 AND id=$2`, project, id, status, jsonBytes(record)); err != nil {
			return err
		}
		if out, err = bibGet(ctx, tx, project, id, false); err != nil {
			return err
		}
		return event(ctx, tx, "", "user", "science.bibliography.doi_checked", id, map[string]string{"project_id": project, "cite_key": out.CiteKey, "status": status})
	})
	return out, normalize(err)
}
