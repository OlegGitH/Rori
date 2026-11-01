package state

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"paro/internal/science"
)

type ScienceRecord struct {
	ID             string         `json:"id"`
	ProjectID      string         `json:"project_id"`
	Ref            string         `json:"ref"`
	Kind           string         `json:"kind"`
	Title          string         `json:"title"`
	Status         string         `json:"status"`
	Data           map[string]any `json:"data"`
	Origin         string         `json:"origin"`
	Version        int            `json:"version"`
	MethodLockedAt *time.Time     `json:"method_locked_at"`
	MethodHash     *string        `json:"method_hash"`
	Actor          string         `json:"actor"`
	CreatedAt      time.Time      `json:"created_at"`
	UpdatedAt      time.Time      `json:"updated_at"`
	ArchivedAt     *time.Time     `json:"archived_at"`
}
type ScienceInput struct {
	Kind        string         `json:"kind"`
	Title       string         `json:"title"`
	Status      string         `json:"status"`
	Data        map[string]any `json:"data"`
	Origin      string         `json:"origin"`
	BaseVersion int            `json:"base_version"`
	Key         string         `json:"-"`
}
type ScienceRelation struct {
	ID     string `json:"id"`
	Source string `json:"source_id"`
	Target string `json:"target_id"`
	Type   string `json:"relation"`
	Note   string `json:"note"`
	Actor  string `json:"actor"`
}
type ScienceRelationInput struct {
	Source string `json:"source_id"`
	Target string `json:"target_id"`
	Type   string `json:"relation"`
	Note   string `json:"note"`
}
type ScienceFilter struct {
	Kind, Query, Status, After string
	Archived                   bool
	Limit                      int
}

const scienceSelect = `SELECT id::text,project_id,ref,kind,title,status,data,origin,version,method_locked_at,method_hash,actor,created_at,updated_at,archived_at FROM science_records`

func scienceScan(row pgx.Row) (ScienceRecord, error) {
	var out ScienceRecord
	var raw []byte
	err := row.Scan(&out.ID, &out.ProjectID, &out.Ref, &out.Kind, &out.Title, &out.Status, &raw, &out.Origin, &out.Version, &out.MethodLockedAt, &out.MethodHash, &out.Actor, &out.CreatedAt, &out.UpdatedAt, &out.ArchivedAt)
	if err == nil {
		err = json.Unmarshal(raw, &out.Data)
	}
	return out, normalize(err)
}
func scienceProject(ctx context.Context, tx pgx.Tx, project string) error {
	var found string
	return normalize(tx.QueryRow(ctx, "SELECT id FROM projects WHERE id=$1", project).Scan(&found))
}
func scienceGet(ctx context.Context, tx pgx.Tx, project, id string, lock bool) (ScienceRecord, error) {
	if !science.UUID(id) {
		return ScienceRecord{}, ErrNotFound
	}
	q := scienceSelect + " WHERE project_id=$1 AND id=$2"
	if lock {
		q += " FOR UPDATE"
	}
	return scienceScan(tx.QueryRow(ctx, q, project, id))
}
func (s *Store) ScienceRecord(ctx context.Context, project, id string) (ScienceRecord, error) {
	var out ScienceRecord
	err := s.tx(ctx, func(tx pgx.Tx) error { var e error; out, e = scienceGet(ctx, tx, project, id, false); return e })
	return out, normalize(err)
}
func (s *Store) ScienceRecords(ctx context.Context, project string, f ScienceFilter) ([]ScienceRecord, error) {
	out := []ScienceRecord{}
	if f.Limit <= 0 {
		f.Limit = 100
	}
	if f.Limit > 500 {
		f.Limit = 500
	}
	if len(f.Query) > 200 || (f.After != "" && !science.UUID(f.After)) {
		return out, ErrInvalid
	}
	err := s.tx(ctx, func(tx pgx.Tx) error {
		if err := scienceProject(ctx, tx, project); err != nil {
			return err
		}
		q := scienceSelect + ` WHERE project_id=$1 AND ($2='' OR kind=$2) AND ($3='' OR status=$3) AND ($4='' OR title ILIKE '%'||$4||'%' OR data::text ILIKE '%'||$4||'%') AND (archived_at IS NULL OR $5) AND ($6='' OR (created_at,id)<(SELECT created_at,id FROM science_records WHERE project_id=$1 AND id=NULLIF($6,'')::uuid)) ORDER BY created_at DESC,id DESC LIMIT $7`
		rows, err := tx.Query(ctx, q, project, f.Kind, f.Status, f.Query, f.Archived, f.After, f.Limit)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			record, e := scienceScan(rows)
			if e != nil {
				return e
			}
			out = append(out, record)
		}
		return rows.Err()
	})
	return out, normalize(err)
}
func scienceReferences(ctx context.Context, tx pgx.Tx, project string, refs []science.Reference) error {
	for _, ref := range refs {
		var kind string
		if err := tx.QueryRow(ctx, "SELECT kind FROM science_records WHERE project_id=$1 AND id=$2 AND archived_at IS NULL", project, ref.ID).Scan(&kind); err != nil {
			return normalize(err)
		}
		found := false
		for _, allowed := range ref.Kinds {
			if allowed == kind {
				found = true
			}
		}
		if !found {
			return fmt.Errorf("%w: related record has the wrong scientific type", ErrInvalid)
		}
	}
	return nil
}
func scienceJournal(ctx context.Context, tx pgx.Tx, record ScienceRecord, key, hash, operation string) error {
	if _, err := tx.Exec(ctx, `INSERT INTO science_versions(id,project_id,record_id,version,operation_key,request_hash,snapshot,actor) VALUES($1,$2,$3,$4,$5,$6,$7,$8)`, uuid.NewString(), record.ProjectID, record.ID, record.Version, key, hash, jsonBytes(record), auditActor(ctx, "user")); err != nil {
		return err
	}
	return event(ctx, tx, "", "user", operation, record.ID, map[string]any{"project_id": record.ProjectID, "kind": record.Kind, "version": record.Version, "method_hash": record.MethodHash})
}
func scienceDelivery(ctx context.Context, tx pgx.Tx, project, key, hash string) (ScienceRecord, bool, error) {
	var raw []byte
	var old string
	err := tx.QueryRow(ctx, `SELECT snapshot,request_hash FROM science_versions WHERE project_id=$1 AND operation_key=$2`, project, key).Scan(&raw, &old)
	if err == pgx.ErrNoRows {
		return ScienceRecord{}, false, nil
	}
	if err != nil {
		return ScienceRecord{}, false, err
	}
	if old != hash {
		return ScienceRecord{}, false, ErrConflict
	}
	var out ScienceRecord
	err = json.Unmarshal(raw, &out)
	return out, true, err
}
func (s *Store) SaveScienceRecord(ctx context.Context, project, id string, in ScienceInput) (ScienceRecord, error) {
	var out ScienceRecord
	if in.Key == "" || len(in.Key) > 128 || in.BaseVersion < 0 || in.BaseVersion > 1000000 {
		return out, ErrInvalid
	}
	if in.Origin == "" {
		in.Origin = "user"
	}
	if in.Origin != "seed" && in.Origin != "user" && in.Origin != "import" && !(in.Origin == "fixture" && id != "") {
		return out, ErrInvalid
	}
	if science.Text(in.Data, "execution_kind") == "measured_process" {
		return out, fmt.Errorf("%w: measured records can only be produced by the measurement runner", ErrInvalid)
	}
	refs, err := science.Validate(in.Kind, in.Title, in.Status, in.Data)
	if err != nil {
		return out, fmt.Errorf("%w: %s", ErrInvalid, err)
	}
	hash := alienHash(struct {
		ID    string
		Input ScienceInput
	}{id, in})
	err = s.tx(ctx, func(tx pgx.Tx) error {
		if e := scienceProject(ctx, tx, project); e != nil {
			return e
		}
		if _, e := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1,0))", OrganizationID(ctx)+":"+project+":"+in.Key); e != nil {
			return e
		}
		old, found, e := scienceDelivery(ctx, tx, project, in.Key, hash)
		if e != nil {
			return e
		}
		if found {
			out = old
			return nil
		}
		if e = scienceReferences(ctx, tx, project, refs); e != nil {
			return e
		}
		if id == "" {
			if in.BaseVersion != 0 {
				return ErrConflict
			}
			id = uuid.NewString()
			if _, e = tx.Exec(ctx, `INSERT INTO science_records(id,project_id,kind,title,status,data,origin,actor) VALUES($1,$2,$3,$4,$5,$6,$7,$8)`, id, project, in.Kind, in.Title, in.Status, jsonBytes(in.Data), in.Origin, auditActor(ctx, "user")); e != nil {
				return e
			}
		} else {
			current, e := scienceGet(ctx, tx, project, id, true)
			if e != nil {
				return e
			}
			if current.Version != in.BaseVersion {
				return fmt.Errorf("%w: record changed; reload before saving", ErrConflict)
			}
			if current.Kind != in.Kind || current.Origin != in.Origin {
				return fmt.Errorf("%w: record identity cannot change", ErrInvalid)
			}
			changed := string(jsonBytes(current.Data)) != string(jsonBytes(in.Data)) || current.Title != in.Title
			if changed && (current.MethodLockedAt != nil || current.Kind == "notebook" || current.Origin == "fixture") {
				return fmt.Errorf("%w: method or notebook prediction is immutable; create a new record", ErrConflict)
			}
			if _, e = tx.Exec(ctx, `UPDATE science_records SET title=$3,status=$4,data=$5,version=version+1,actor=$6,updated_at=now() WHERE project_id=$1 AND id=$2`, project, id, in.Title, in.Status, jsonBytes(in.Data), auditActor(ctx, "user")); e != nil {
				return e
			}
		}
		out, e = scienceGet(ctx, tx, project, id, false)
		if e != nil {
			return e
		}
		return scienceJournal(ctx, tx, out, in.Key, hash, "science.record.saved")
	})
	return out, normalize(err)
}
func (s *Store) ChangeScienceRecord(ctx context.Context, project, id, key, action string, version int) (ScienceRecord, error) {
	var out ScienceRecord
	if key == "" || len(key) > 128 || version < 1 || !map[string]bool{"archive": true, "restore": true, "lock": true}[action] {
		return out, ErrInvalid
	}
	hash := alienHash(struct {
		ID, Action string
		Version    int
	}{id, action, version})
	err := s.tx(ctx, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1,0))", OrganizationID(ctx)+":"+project+":"+key); err != nil {
			return err
		}
		old, found, err := scienceDelivery(ctx, tx, project, key, hash)
		if err != nil {
			return err
		}
		if found {
			out = old
			return nil
		}
		out, err = scienceGet(ctx, tx, project, id, true)
		if err != nil {
			return err
		}
		if out.Version != version {
			return ErrConflict
		}
		switch action {
		case "archive":
			_, err = tx.Exec(ctx, `UPDATE science_records SET archived_at=now(),version=version+1,actor=$3,updated_at=now() WHERE project_id=$1 AND id=$2`, project, id, auditActor(ctx, "user"))
		case "restore":
			_, err = tx.Exec(ctx, `UPDATE science_records SET archived_at=NULL,version=version+1,actor=$3,updated_at=now() WHERE project_id=$1 AND id=$2`, project, id, auditActor(ctx, "user"))
		case "lock":
			if out.Kind != "experiment" || out.MethodLockedAt != nil {
				return ErrConflict
			}
			if e := science.CanLock(out.Data); e != nil {
				return fmt.Errorf("%w: %s", ErrInvalid, e)
			}
			_, err = tx.Exec(ctx, `UPDATE science_records SET method_locked_at=now(),method_hash=$3,version=version+1,actor=$4,updated_at=now() WHERE project_id=$1 AND id=$2`, project, id, alienHash(out.Data), auditActor(ctx, "user"))
		}
		if err != nil {
			return err
		}
		out, err = scienceGet(ctx, tx, project, id, false)
		if err != nil {
			return err
		}
		return scienceJournal(ctx, tx, out, key, hash, "science.record."+action)
	})
	return out, normalize(err)
}
func (s *Store) ScienceVersions(ctx context.Context, project, id string) ([]json.RawMessage, error) {
	out := []json.RawMessage{}
	err := s.tx(ctx, func(tx pgx.Tx) error {
		if _, err := scienceGet(ctx, tx, project, id, false); err != nil {
			return err
		}
		rows, e := tx.Query(ctx, `SELECT jsonb_build_object('version',version,'snapshot',snapshot,'actor',actor,'created_at',created_at) FROM science_versions WHERE project_id=$1 AND record_id=$2 ORDER BY version DESC LIMIT 100`, project, id)
		if e != nil {
			return e
		}
		defer rows.Close()
		for rows.Next() {
			var raw []byte
			if e = rows.Scan(&raw); e != nil {
				return e
			}
			out = append(out, json.RawMessage(raw))
		}
		return rows.Err()
	})
	return out, normalize(err)
}
func (s *Store) ScienceRelations(ctx context.Context, project string) ([]ScienceRelation, error) {
	out := []ScienceRelation{}
	err := s.tx(ctx, func(tx pgx.Tx) error {
		if e := scienceProject(ctx, tx, project); e != nil {
			return e
		}
		rows, e := tx.Query(ctx, `SELECT e.id::text,e.source_id::text,e.target_id::text,e.relation,e.note,e.actor FROM science_relations e JOIN science_records a ON a.id=e.source_id AND a.organization_id=e.organization_id JOIN science_records b ON b.id=e.target_id AND b.organization_id=e.organization_id WHERE e.project_id=$1 AND e.archived_at IS NULL AND a.archived_at IS NULL AND b.archived_at IS NULL ORDER BY e.created_at LIMIT 2000`, project)
		if e != nil {
			return e
		}
		defer rows.Close()
		for rows.Next() {
			var r ScienceRelation
			if e = rows.Scan(&r.ID, &r.Source, &r.Target, &r.Type, &r.Note, &r.Actor); e != nil {
				return e
			}
			out = append(out, r)
		}
		return rows.Err()
	})
	return out, normalize(err)
}
func (s *Store) SaveScienceRelation(ctx context.Context, project string, in ScienceRelationInput) (ScienceRelation, error) {
	var out ScienceRelation
	if !science.UUID(in.Source) || !science.UUID(in.Target) || in.Source == in.Target || !science.Relations[in.Type] || len(in.Note) > 2000 {
		return out, ErrInvalid
	}
	err := s.tx(ctx, func(tx pgx.Tx) error {
		for _, id := range []string{in.Source, in.Target} {
			r, e := scienceGet(ctx, tx, project, id, false)
			if e != nil {
				return e
			}
			if r.ArchivedAt != nil {
				return ErrNotFound
			}
		}
		lockKey := OrganizationID(ctx) + ":" + project + ":" + in.Source + ":" + in.Target + ":" + in.Type
		if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1,0))", lockKey); err != nil {
			return err
		}
		err := tx.QueryRow(ctx, `SELECT id::text,source_id::text,target_id::text,relation,note,actor FROM science_relations WHERE project_id=$1 AND source_id=$2 AND target_id=$3 AND relation=$4 AND archived_at IS NULL AND note=$5`, project, in.Source, in.Target, in.Type, in.Note).Scan(&out.ID, &out.Source, &out.Target, &out.Type, &out.Note, &out.Actor)
		if err == nil {
			return nil
		}
		if err != pgx.ErrNoRows {
			return err
		}
		err = tx.QueryRow(ctx, `INSERT INTO science_relations(id,project_id,source_id,target_id,relation,note,actor) VALUES($1,$2,$3,$4,$5,$6,$7) ON CONFLICT(organization_id,project_id,source_id,target_id,relation) DO UPDATE SET archived_at=NULL,note=EXCLUDED.note RETURNING id::text,source_id::text,target_id::text,relation,note,actor`, uuid.NewString(), project, in.Source, in.Target, in.Type, in.Note, auditActor(ctx, "user")).Scan(&out.ID, &out.Source, &out.Target, &out.Type, &out.Note, &out.Actor)
		if err != nil {
			return err
		}
		return event(ctx, tx, "", "user", "science.relation.saved", out.ID, map[string]string{"project_id": project, "relation": in.Type})
	})
	return out, normalize(err)
}
func (s *Store) DeleteScienceRelation(ctx context.Context, project, id string) error {
	if !science.UUID(id) {
		return ErrNotFound
	}
	return normalize(s.tx(ctx, func(tx pgx.Tx) error {
		var found string
		if err := tx.QueryRow(ctx, `UPDATE science_relations SET archived_at=now() WHERE project_id=$1 AND id=$2 AND archived_at IS NULL RETURNING id::text`, project, id).Scan(&found); err != nil {
			if err == pgx.ErrNoRows {
				return tx.QueryRow(ctx, "SELECT id::text FROM science_relations WHERE project_id=$1 AND id=$2", project, id).Scan(&found)
			}
			return err
		}
		return event(ctx, tx, "", "user", "science.relation.archived", id, map[string]string{"project_id": project})
	}))
}
func (s *Store) ScienceCounts(ctx context.Context, project string) (map[string]map[string]int, error) {
	out := map[string]map[string]int{}
	err := s.tx(ctx, func(tx pgx.Tx) error {
		if err := scienceProject(ctx, tx, project); err != nil {
			return err
		}
		rows, e := tx.Query(ctx, `SELECT kind,status,count(*) FROM science_records WHERE project_id=$1 AND archived_at IS NULL GROUP BY kind,status`, project)
		if e != nil {
			return e
		}
		defer rows.Close()
		for rows.Next() {
			var kind, status string
			var n int
			if e = rows.Scan(&kind, &status, &n); e != nil {
				return e
			}
			if out[kind] == nil {
				out[kind] = map[string]int{}
			}
			out[kind][status] = n
		}
		return rows.Err()
	})
	return out, normalize(err)
}
func ScienceSearchTerms(value string) string { return strings.TrimSpace(value) }
