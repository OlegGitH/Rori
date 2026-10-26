// The ticket laboratory is an independent HTTP provider with its own committed
// records. It is deliberately synthetic; it never sends email or charges money.
package provider

import (
	"agentreconcile/internal/domain"
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"net/http"
	"strings"
	"time"
)

type CreateTicket struct {
	Reference   string         `json:"external_reference"`
	AttemptID   string         `json:"attempt_id"`
	Correlation string         `json:"correlation_id"`
	Payload     domain.Payload `json:"payload"`
}
type Fault struct {
	Provider    string `json:"provider"`
	Correlation string `json:"correlation_id"`
	Mode        string `json:"mode"`
	Remaining   int    `json:"remaining"`
	DelayMS     int    `json:"delay_ms"`
}
type Lab struct {
	Pool  *pgxpool.Pool
	Token string
}

func jsonResponse(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
func decode(w http.ResponseWriter, r *http.Request, v any) error {
	r.Body = http.MaxBytesReader(w, r.Body, 32768)
	d := json.NewDecoder(r.Body)
	d.DisallowUnknownFields()
	return d.Decode(v)
}
func (l *Lab) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) { jsonResponse(w, 200, map[string]bool{"alive": true}) })
	mux.HandleFunc("POST /__faults", l.setFault)
	mux.HandleFunc("POST /__visible", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Reference string `json:"reference"`
		}
		if decode(w, r, &in) != nil {
			jsonResponse(w, 400, map[string]string{"error": "invalid request"})
			return
		}
		_, e := l.Pool.Exec(r.Context(), `UPDATE ticketlab.entities SET visible_at=clock_timestamp() WHERE external_reference=$1`, in.Reference)
		if e != nil {
			jsonResponse(w, 503, map[string]string{"error": "lab database unavailable"})
			return
		}
		jsonResponse(w, 200, map[string]bool{"updated": true})
	})
	mux.HandleFunc("GET /__entities", l.groundTruth)
	mux.HandleFunc("POST /{provider}/tickets", l.create)
	mux.HandleFunc("GET /{provider}/tickets", l.list)
	mux.HandleFunc("GET /{provider}/verify", l.verify)
	mux.HandleFunc("GET /{provider}/tickets/{id}", l.get)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/healthz" {
			got := sha256.Sum256([]byte(strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")))
			want := sha256.Sum256([]byte(l.Token))
			if len(l.Token) < 24 || subtle.ConstantTimeCompare(got[:], want[:]) != 1 {
				jsonResponse(w, 401, map[string]string{"error": "unauthorized"})
				return
			}
		}
		mux.ServeHTTP(w, r)
	})
}
func validMode(m string) bool { return m == "native" || m == "plain" || m == "opaque" }
func (l *Lab) setFault(w http.ResponseWriter, r *http.Request) {
	var in Fault
	if decode(w, r, &in) != nil || !validMode(in.Provider) || in.Correlation == "" || in.Remaining < 0 || in.Remaining > 100 || in.DelayMS < 0 || in.DelayMS > 60000 {
		jsonResponse(w, 400, map[string]string{"error": "invalid fault"})
		return
	}
	switch in.Mode {
	case "lost_response", "commit_error", "reject_before_commit", "unavailable", "rate_limit", "delay_visibility", "duplicates", "verify_stale", "verify_contradictory", "verify_unavailable":
	default:
		jsonResponse(w, 400, map[string]string{"error": "unknown fault"})
		return
	}
	if in.Mode == "duplicates" && in.Provider == "native" {
		jsonResponse(w, 400, map[string]string{"error": "native idempotency forbids duplicates"})
		return
	}
	_, e := l.Pool.Exec(r.Context(), `INSERT INTO ticketlab.faults(provider,correlation_id,mode,remaining,delay_ms) VALUES($1,$2,$3,$4,$5) ON CONFLICT(provider,correlation_id) DO UPDATE SET mode=$3,remaining=$4,delay_ms=$5`, in.Provider, in.Correlation, in.Mode, in.Remaining, in.DelayMS)
	if e != nil {
		jsonResponse(w, 503, map[string]string{"error": "lab unavailable"})
		return
	}
	jsonResponse(w, 200, in)
}
func fault(ctx context.Context, tx pgx.Tx, mode, correlation string, verify bool) (string, int, error) {
	var name string
	var delay, left int
	e := tx.QueryRow(ctx, `SELECT mode,remaining,delay_ms FROM ticketlab.faults WHERE provider=$1 AND correlation_id=$2 FOR UPDATE`, mode, correlation).Scan(&name, &left, &delay)
	if errors.Is(e, pgx.ErrNoRows) {
		return "", 0, nil
	}
	if e != nil {
		return "", 0, e
	}
	if left == 0 || strings.HasPrefix(name, "verify_") != verify {
		return "", 0, nil
	}
	_, e = tx.Exec(ctx, `UPDATE ticketlab.faults SET remaining=remaining-1 WHERE provider=$1 AND correlation_id=$2`, mode, correlation)
	return name, delay, e
}
func (l *Lab) create(w http.ResponseWriter, r *http.Request) {
	mode := r.PathValue("provider")
	var in CreateTicket
	if !validMode(mode) || decode(w, r, &in) != nil {
		jsonResponse(w, 400, map[string]string{"error": "invalid ticket"})
		return
	}
	if _, e := uuid.Parse(in.Reference); e != nil {
		jsonResponse(w, 400, map[string]string{"error": "invalid reference"})
		return
	}
	if _, e := uuid.Parse(in.AttemptID); e != nil {
		jsonResponse(w, 400, map[string]string{"error": "invalid attempt"})
		return
	}
	tx, e := l.Pool.Begin(r.Context())
	if e != nil {
		jsonResponse(w, 503, map[string]string{"error": "lab unavailable"})
		return
	}
	defer tx.Rollback(r.Context())
	name, delay, e := fault(r.Context(), tx, mode, in.Correlation, false)
	if e != nil {
		jsonResponse(w, 503, map[string]string{"error": "lab unavailable"})
		return
	}
	notApplied := name == "reject_before_commit" || name == "unavailable" || name == "rate_limit"
	_, e = tx.Exec(r.Context(), `INSERT INTO ticketlab.requests(attempt_id,provider,external_reference,not_applied) VALUES($1,$2,$3,$4) ON CONFLICT DO NOTHING`, in.AttemptID, mode, in.Reference, notApplied)
	if e != nil {
		jsonResponse(w, 503, map[string]string{"error": "lab unavailable"})
		return
	}
	w.Header().Set("X-Request-ID", in.AttemptID)
	if notApplied {
		if e = tx.Commit(r.Context()); e != nil {
			jsonResponse(w, 503, map[string]string{"error": "lab unavailable"})
			return
		}
		status := 503
		if name == "rate_limit" {
			status = 429
			w.Header().Set("Retry-After", "1")
		}
		jsonResponse(w, status, map[string]string{"error": "synthetic pre-commit rejection"})
		return
	}
	copies := 1
	if name == "duplicates" {
		copies = 2
	}
	id := ""
	payload, _ := json.Marshal(in.Payload)
	for i := 0; i < copies; i++ {
		candidate := uuid.NewString()
		var key any
		if mode == "native" {
			key = in.Reference
		}
		visible := time.Now().UTC()
		if name == "delay_visibility" {
			visible = visible.Add(time.Duration(delay) * time.Millisecond)
		}
		e = tx.QueryRow(r.Context(), `INSERT INTO ticketlab.entities(id,provider,external_reference,fingerprint,payload,native_key,visible_at) VALUES($1,$2,$3,$4,$5,$6,$7) ON CONFLICT(provider,native_key) WHERE native_key IS NOT NULL DO UPDATE SET native_key=excluded.native_key RETURNING id::text`, candidate, mode, in.Reference, domain.Digest(in.Payload), payload, key, visible).Scan(&id)
		if e != nil {
			jsonResponse(w, 503, map[string]string{"error": "lab unavailable"})
			return
		}
	}
	if e = tx.Commit(r.Context()); e != nil {
		jsonResponse(w, 503, map[string]string{"error": "lab unavailable"})
		return
	}
	if name == "lost_response" {
		if h, ok := w.(http.Hijacker); ok {
			conn, _, err := h.Hijack()
			if err == nil {
				_ = conn.Close()
				return
			}
		}
		return
	}
	if name == "commit_error" {
		jsonResponse(w, 500, map[string]string{"error": "synthetic post-commit error"})
		return
	}
	jsonResponse(w, 201, map[string]string{"id": id})
}
func (l *Lab) verify(w http.ResponseWriter, r *http.Request) {
	mode := r.PathValue("provider")
	if !validMode(mode) {
		jsonResponse(w, 404, map[string]string{"error": "unknown provider"})
		return
	}
	if mode == "opaque" {
		jsonResponse(w, 403, map[string]string{"error": "lookup unsupported"})
		return
	}
	ref := r.URL.Query().Get("reference")
	if _, e := uuid.Parse(ref); e != nil {
		jsonResponse(w, 400, map[string]string{"error": "invalid reference"})
		return
	}
	tx, e := l.Pool.Begin(r.Context())
	if e != nil {
		jsonResponse(w, 503, map[string]string{"error": "lab unavailable"})
		return
	}
	defer tx.Rollback(r.Context())
	name, _, e := fault(r.Context(), tx, mode, r.URL.Query().Get("correlation"), true)
	if e != nil {
		jsonResponse(w, 503, map[string]string{"error": "lab unavailable"})
		return
	}
	evidence := domain.Evidence{Source: "ticketlab_authoritative_store", ObservedAt: time.Now().UTC(), Entities: []domain.Entity{}}
	var hidden int
	e = tx.QueryRow(r.Context(), `SELECT count(*) FROM ticketlab.entities WHERE provider=$1 AND external_reference=$2 AND visible_at>clock_timestamp()`, mode, ref).Scan(&hidden)
	if e != nil {
		jsonResponse(w, 503, map[string]string{"error": "lab unavailable"})
		return
	}
	evidence.Complete = hidden == 0
	rows, e := tx.Query(r.Context(), `SELECT id::text,fingerprint FROM ticketlab.entities WHERE provider=$1 AND external_reference=$2 AND visible_at<=clock_timestamp() ORDER BY id LIMIT 101`, mode, ref)
	if e != nil {
		jsonResponse(w, 503, map[string]string{"error": "lab unavailable"})
		return
	}
	for rows.Next() {
		var entity domain.Entity
		if e = rows.Scan(&entity.ID, &entity.Fingerprint); e != nil {
			rows.Close()
			jsonResponse(w, 503, map[string]string{"error": "lab unavailable"})
			return
		}
		evidence.Entities = append(evidence.Entities, entity)
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		jsonResponse(w, 503, map[string]string{"error": "lab unavailable"})
		return
	}
	ids := strings.Split(r.URL.Query().Get("attempts"), ",")
	proof := evidence.Complete && len(evidence.Entities) == 0 && ids[0] != ""
	for _, id := range ids {
		if _, e := uuid.Parse(id); e != nil {
			proof = false
			break
		}
		var settled bool
		e = tx.QueryRow(r.Context(), `SELECT not_applied FROM ticketlab.requests WHERE attempt_id=$1 AND provider=$2 AND external_reference=$3`, id, mode, ref).Scan(&settled)
		if e != nil || !settled {
			proof = false
			break
		}
	}
	evidence.FinalNotApplied = proof
	switch name {
	case "verify_stale":
		evidence.ObservedAt = evidence.ObservedAt.Add(-time.Hour)
	case "verify_contradictory":
		evidence.Contradictory = true
	}
	if e = tx.Commit(r.Context()); e != nil {
		jsonResponse(w, 503, map[string]string{"error": "lab unavailable"})
		return
	}
	if name == "verify_unavailable" {
		jsonResponse(w, 503, map[string]string{"error": "synthetic verification failure"})
		return
	}
	jsonResponse(w, 200, evidence)
}
func (l *Lab) get(w http.ResponseWriter, r *http.Request) {
	var fingerprint string
	id := r.PathValue("id")
	if _, e := uuid.Parse(id); e != nil {
		jsonResponse(w, 404, map[string]string{"error": "not found"})
		return
	}
	e := l.Pool.QueryRow(r.Context(), `SELECT fingerprint FROM ticketlab.entities WHERE provider=$1 AND id=$2 AND visible_at<=clock_timestamp()`, r.PathValue("provider"), id).Scan(&fingerprint)
	if e != nil {
		jsonResponse(w, 404, map[string]string{"error": "not found"})
		return
	}
	jsonResponse(w, 200, domain.Entity{ID: id, Fingerprint: fingerprint})
}

// list searches visible tickets by the client-generated external reference. The
// opaque provider deliberately offers no search.
func (l *Lab) list(w http.ResponseWriter, r *http.Request) {
	mode := r.PathValue("provider")
	ref := r.URL.Query().Get("external_reference")
	if !validMode(mode) {
		jsonResponse(w, 404, map[string]string{"error": "unknown provider"})
		return
	}
	if mode == "opaque" {
		jsonResponse(w, 403, map[string]string{"error": "lookup unsupported"})
		return
	}
	if _, e := uuid.Parse(ref); e != nil {
		jsonResponse(w, 400, map[string]string{"error": "invalid reference"})
		return
	}
	rows, e := l.Pool.Query(r.Context(), `SELECT id::text,fingerprint FROM ticketlab.entities WHERE provider=$1 AND external_reference=$2 AND visible_at<=clock_timestamp() ORDER BY created_at,id LIMIT 100`, mode, ref)
	if e != nil {
		jsonResponse(w, 503, map[string]string{"error": "lab unavailable"})
		return
	}
	defer rows.Close()
	tickets := []domain.Entity{}
	for rows.Next() {
		var t domain.Entity
		if e = rows.Scan(&t.ID, &t.Fingerprint); e != nil {
			jsonResponse(w, 503, map[string]string{"error": "lab unavailable"})
			return
		}
		tickets = append(tickets, t)
	}
	if rows.Err() != nil {
		jsonResponse(w, 503, map[string]string{"error": "lab unavailable"})
		return
	}
	jsonResponse(w, 200, map[string]any{"tickets": tickets})
}

// GroundTruth is the laboratory's own count of committed tickets, including
// writes not yet visible through provider reads. Production providers have no
// equivalent; it exists so tests and demos can count real side effects.
type GroundTruth struct {
	Reference string `json:"external_reference"`
	Committed int    `json:"committed_tickets"`
	Visible   int    `json:"visible_tickets"`
}

func (l *Lab) groundTruth(w http.ResponseWriter, r *http.Request) {
	ref := r.URL.Query().Get("external_reference")
	if _, e := uuid.Parse(ref); e != nil {
		jsonResponse(w, 400, map[string]string{"error": "invalid reference"})
		return
	}
	g := GroundTruth{Reference: ref}
	e := l.Pool.QueryRow(r.Context(), `SELECT count(*),count(*) FILTER(WHERE visible_at<=clock_timestamp()) FROM ticketlab.entities WHERE external_reference=$1`, ref).Scan(&g.Committed, &g.Visible)
	if e != nil {
		jsonResponse(w, 503, map[string]string{"error": "lab unavailable"})
		return
	}
	jsonResponse(w, 200, g)
}
