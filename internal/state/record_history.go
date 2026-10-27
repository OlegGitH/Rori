package state

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// History deliberately excludes credentials, enrollment secrets and internal
// execution checkpoints. Every query still runs inside the authenticated RLS context.
var historyResources = map[string]bool{"projects": true, "objectives": true, "work_items": true, "sessions": true, "runs": true, "jobs": true, "results": true, "evidence": true, "artifacts": true, "decisions": true, "approvals": true, "devices": true, "device_jobs": true, "device_receipts": true, "events": true, "alien_tasks": true}

type RecordPage struct {
	Resource    string            `json:"resource"`
	Items       []json.RawMessage `json:"items"`
	NextCursor  string            `json:"next_cursor,omitempty"`
	StartCursor string            `json:"start_cursor"`
	HasMore     bool              `json:"has_more"`
	AsOf        time.Time         `json:"as_of"`
	Limit       int               `json:"limit"`
}

type historyCursor struct {
	Start        bool      `json:"start,omitempty"`
	Version      int       `json:"v"`
	Organization string    `json:"org"`
	Resource     string    `json:"resource"`
	Filter       string    `json:"filter"`
	AsOf         time.Time `json:"as_of"`
	Created      time.Time `json:"created"`
	ID           string    `json:"id"`
}

func historyFingerprint(f Filter) string {
	parts := []string{f.ProjectID, f.SessionID, f.RunID, f.DeviceID, f.Status, f.Query}
	// Keep existing owner cursor fingerprints compatible. A guest page also
	// binds the cursor to the agent derived from its authenticated identity.
	if f.AgentID != "" {
		parts = append(parts, f.AgentID)
	}
	raw, _ := json.Marshal(parts)
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

// A cursor is a bounded position, never an authority token. Its scope is
// checked against the principal and requested filters; SQL/RLS is authoritative.
func decodeHistoryCursor(raw, org, resource string, f Filter) (historyCursor, error) {
	var c historyCursor
	if len(raw) > 4096 {
		return c, ErrInvalid
	}
	data, err := base64.RawURLEncoding.DecodeString(raw)
	if err != nil {
		return c, ErrInvalid
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&c) != nil {
		return c, ErrInvalid
	}
	var extra any
	if decoder.Decode(&extra) != io.EOF {
		return c, ErrInvalid
	}
	if c.Organization != org {
		return c, ErrNotFound
	}
	if c.Version != 1 || c.Resource != resource || c.Filter != historyFingerprint(f) || c.AsOf.IsZero() {
		return c, ErrInvalid
	}
	if c.Start {
		if c.ID != "" || !c.Created.IsZero() {
			return c, ErrInvalid
		}
	} else if c.Created.IsZero() || c.Created.After(c.AsOf) || len(c.ID) == 0 || len(c.ID) > 128 {
		return c, ErrInvalid
	}
	if resource == "events" && !c.Start {
		if n, err := strconv.ParseInt(c.ID, 10, 64); err != nil || n <= 0 {
			return c, ErrInvalid
		}
	}
	return c, nil
}

func historyProjectCondition(resource, argument string) string {
	switch resource {
	case "projects":
		return "t.id=" + argument
	case "sessions":
		return "EXISTS(SELECT 1 FROM runs r WHERE r.session_id=t.id AND r.project_id=" + argument + ")"
	case "jobs", "artifacts", "events":
		condition := "EXISTS(SELECT 1 FROM runs r WHERE r.id=t.run_id AND r.project_id=" + argument + ")"
		if resource == "events" {
			condition = "(" + condition + " OR t.record_id=" + argument + ")"
		}
		return condition
	case "results":
		return "EXISTS(SELECT 1 FROM jobs j JOIN runs r ON r.id=j.run_id WHERE j.id=t.job_id AND r.project_id=" + argument + ")"
	case "evidence":
		return "EXISTS(SELECT 1 FROM results z JOIN jobs j ON j.id=z.job_id JOIN runs r ON r.id=j.run_id WHERE z.id=t.result_id AND r.project_id=" + argument + ")"
	case "devices":
		return "EXISTS(SELECT 1 FROM device_jobs j WHERE j.device_id=t.id AND j.project_id=" + argument + ")"
	case "device_receipts":
		return "EXISTS(SELECT 1 FROM device_jobs j WHERE j.id=t.job_id AND j.project_id=" + argument + ")"
	case "approvals":
		return "t.proposal->>'project_id'=" + argument
	default:
		return "to_jsonb(t)->>'project_id'=" + argument
	}
}

func historyWhere(resource string, f Filter, args *[]any) []string {
	where := []string{"t.created_at<=$1"}
	add := func(condition string, value string) {
		if value != "" {
			*args = append(*args, value)
			where = append(where, fmt.Sprintf(condition, len(*args)))
		}
	}
	if f.ProjectID != "" {
		add(historyProjectCondition(resource, "$%[1]d"), f.ProjectID)
	}
	add("to_jsonb(t)->>'session_id'=$%d", f.SessionID)
	add("to_jsonb(t)->>'run_id'=$%d", f.RunID)
	add("to_jsonb(t)->>'device_id'=$%d", f.DeviceID)
	add("to_jsonb(t)->>'agent_id'=$%d", f.AgentID)
	if resource == "work_items" {
		// Keep filtering consistent with the status exposed by projection():
		// an unsubmitted brief is saved; submitted work follows its run.
		add("COALESCE((SELECT r.status FROM runs r WHERE r.id=t.run_id),'saved')=$%d", f.Status)
	} else {
		add("to_jsonb(t)->>'status'=$%d", f.Status)
	}
	if f.Query != "" {
		*args = append(*args, f.Query)
		n := len(*args)
		where = append(where, fmt.Sprintf(`(t.id::text=$%[1]d OR to_jsonb(t)->>'ref'=$%[1]d OR strpos(lower(concat_ws(' ',to_jsonb(t)->>'title',to_jsonb(t)->>'objective',to_jsonb(t)->>'recommendation',to_jsonb(t)->>'rationale',to_jsonb(t)->>'content',to_jsonb(t)->>'message',to_jsonb(t)->>'type',to_jsonb(t)->>'name')),lower($%[1]d))>0)`, n))
	}
	return where
}

func normalizeHistoryFilter(resource string, f Filter) (Filter, error) {
	if !historyResources[resource] || f.Limit < 0 || f.Limit > 100 || f.Offset != 0 || len(f.Query) > 512 || (f.AgentID != "" && resource != "alien_tasks") {
		return f, ErrInvalid
	}
	for _, value := range []string{f.ProjectID, f.RunID, f.SessionID, f.DeviceID, f.Status, f.AgentID} {
		if len(value) > 128 {
			return f, ErrInvalid
		}
	}
	if f.Limit == 0 {
		f.Limit = 50
	}
	return f, nil
}

func readHistoryRows(rows pgx.Rows, page *RecordPage) (time.Time, string, error) {
	var lastCreated time.Time
	var lastID string
	for rows.Next() {
		var raw []byte
		var at time.Time
		var id string
		if err := rows.Scan(&raw, &at, &id); err != nil {
			return lastCreated, lastID, err
		}
		if len(page.Items) == page.Limit {
			page.HasMore = true
			break
		}
		page.Items = append(page.Items, json.RawMessage(raw))
		lastCreated, lastID = at, id
	}
	if err := rows.Err(); err != nil {
		return lastCreated, lastID, err
	}
	return lastCreated, lastID, nil
}

func (s *Store) RecordHistory(ctx context.Context, resource string, f Filter, rawCursor string) (RecordPage, error) {
	page := RecordPage{Resource: resource, Items: []json.RawMessage{}}
	var validationErr error
	f, validationErr = normalizeHistoryFilter(resource, f)
	if validationErr != nil {
		return page, validationErr
	}
	page.Limit = f.Limit
	var cursor historyCursor
	if rawCursor != "" {
		var err error
		cursor, err = decodeHistoryCursor(rawCursor, OrganizationID(ctx), resource, f)
		if err != nil {
			return page, err
		}
	}
	fingerprint := historyFingerprint(f)
	err := s.tx(ctx, func(tx pgx.Tx) error {
		var now time.Time
		if err := tx.QueryRow(ctx, "SELECT transaction_timestamp()").Scan(&now); err != nil {
			return err
		}
		page.AsOf = now
		if rawCursor != "" {
			if cursor.AsOf.After(now) {
				return ErrInvalid
			}
			page.AsOf = cursor.AsOf
		}
		if f.ProjectID != "" {
			var id string
			err := tx.QueryRow(ctx, "SELECT id FROM projects WHERE id=$1 OR ref=$1", f.ProjectID).Scan(&id)
			if err != nil {
				return err
			}
			f.ProjectID = id
		}
		rootCursor, _ := json.Marshal(historyCursor{Start: true, Version: 1, Organization: OrganizationID(ctx), Resource: resource, Filter: fingerprint, AsOf: page.AsOf})
		page.StartCursor = base64.RawURLEncoding.EncodeToString(rootCursor)
		args := []any{page.AsOf}
		where := historyWhere(resource, f, &args)
		if rawCursor != "" && !cursor.Start {
			args = append(args, cursor.Created, cursor.ID)
			cast := "::text"
			if resource == "events" {
				cast = "::bigint"
			}
			where = append(where, fmt.Sprintf("(t.created_at,t.id)<($%d,$%d%s)", len(args)-1, len(args), cast))
		}
		args = append(args, f.Limit+1)
		selected := projection(resource)
		if resource == "events" {
			selected = "(" + selected + ") || jsonb_build_object('id',t.id::text)"
		}
		query := "SELECT " + selected + ",t.created_at,t.id::text FROM " + resource + " t WHERE " + strings.Join(where, " AND ") + fmt.Sprintf(" ORDER BY t.created_at DESC,t.id DESC LIMIT $%d", len(args))
		rows, err := tx.Query(ctx, query, args...)
		if err != nil {
			return err
		}
		defer rows.Close()
		lastCreated, lastID, err := readHistoryRows(rows, &page)
		if err != nil {
			return err
		}
		if page.HasMore {
			raw, _ := json.Marshal(historyCursor{Version: 1, Organization: OrganizationID(ctx), Resource: resource, Filter: fingerprint, AsOf: page.AsOf, Created: lastCreated, ID: lastID})
			page.NextCursor = base64.RawURLEncoding.EncodeToString(raw)
		}
		return nil
	})
	return page, normalize(err)
}
