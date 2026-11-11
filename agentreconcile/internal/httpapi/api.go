package httpapi

import (
	"agentreconcile/internal/domain"
	"agentreconcile/internal/postgres"
	"agentreconcile/migrations"
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/propagation"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"
)

type Credential struct {
	TenantID string   `json:"tenant_id"`
	Name     string   `json:"name,omitempty"`
	SHA256   string   `json:"token_sha256"`
	Scopes   []string `json:"scopes"`
}

// Actor names a credential in audit records without exposing the token.
func (c Credential) Actor() string {
	if c.Name != "" {
		return c.Name
	}
	return "credential:" + c.SHA256[:8]
}

type API struct {
	Store       *postgres.Store
	Credentials []Credential
	Providers   map[string]bool
	// Types lists the operation types each provider accepts. A provider with no
	// entry accepts ticket.create only.
	Types   map[string][]string
	Metrics http.Handler
	Log     *slog.Logger
}

func Credentials(raw string) ([]Credential, error) {
	var cs []Credential
	if json.Unmarshal([]byte(raw), &cs) != nil || len(cs) == 0 || len(cs) > 32 {
		return nil, errors.New("configure scoped credential hashes")
	}
	for _, c := range cs {
		b, e := hex.DecodeString(c.SHA256)
		if e != nil || len(b) != 32 || c.TenantID == "" || len(c.TenantID) > 128 || len(c.Name) > 64 || len(c.Scopes) == 0 {
			return nil, errors.New("invalid credential configuration")
		}
		for _, s := range c.Scopes {
			if s != "read" && s != "write" && s != "approve" && s != "metrics" {
				return nil, errors.New("unknown credential scope")
			}
		}
	}
	return cs, nil
}
func (a *API) principal(r *http.Request, scope string) (Credential, bool) {
	header := r.Header.Get("Authorization")
	if !strings.HasPrefix(header, "Bearer ") || len(header) < 31 || len(header) > 263 {
		return Credential{}, false
	}
	sum := sha256.Sum256([]byte(strings.TrimPrefix(header, "Bearer ")))
	for _, c := range a.Credentials {
		expected, _ := hex.DecodeString(c.SHA256)
		if subtle.ConstantTimeCompare(sum[:], expected) == 1 {
			for _, s := range c.Scopes {
				if s == scope {
					return c, true
				}
			}
		}
	}
	return Credential{}, false
}

// MetricsHandler serves /metrics behind the metrics scope and an unauthenticated
// /healthz, for processes such as the worker that expose no API.
func MetricsHandler(credentials []Credential, metrics http.Handler) http.Handler {
	a := &API{Credentials: credentials}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) { write(w, 200, map[string]string{"status": "alive"}) })
	mux.HandleFunc("GET /metrics", a.protect("metrics", func(w http.ResponseWriter, r *http.Request, c Credential) { metrics.ServeHTTP(w, r) }))
	return mux
}
func write(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
func failure(w http.ResponseWriter, e error) {
	status := 503
	message := "service unavailable"
	switch {
	case errors.Is(e, domain.ErrNotFound):
		status = 404
		message = "not found"
	case errors.Is(e, domain.ErrConflict):
		status = 409
		message = "idempotency key belongs to a different request"
	case errors.Is(e, domain.ErrStale):
		status = 409
		message = "operation version or recovery action no longer current"
	case errors.Is(e, domain.ErrInvalid):
		status = 400
		message = "invalid request"
	}
	write(w, status, map[string]string{"error": message})
}
func strict(w http.ResponseWriter, r *http.Request, v any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 32768)
	d := json.NewDecoder(r.Body)
	d.DisallowUnknownFields()
	if d.Decode(v) != nil {
		failure(w, domain.ErrInvalid)
		return false
	}
	if d.Decode(&struct{}{}) != io.EOF {
		failure(w, domain.ErrInvalid)
		return false
	}
	return true
}
func (a *API) protect(scope string, next func(http.ResponseWriter, *http.Request, Credential)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		c, ok := a.principal(r, scope)
		if !ok {
			write(w, 401, map[string]string{"error": "credential missing or scope denied"})
			return
		}
		next(w, r, c)
	}
}
func (a *API) accepts(provider, kind string) bool {
	types, ok := a.Types[provider]
	if !ok {
		return kind == domain.TicketCreate
	}
	for _, t := range types {
		if t == kind {
			return true
		}
	}
	return false
}
func (a *API) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) { write(w, 200, map[string]string{"status": "alive"}) })
	mux.HandleFunc("GET /readyz", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		if a.Store.Pool.Ping(ctx) != nil {
			write(w, 503, map[string]string{"status": "not_ready"})
			return
		}
		var version int64
		if a.Store.Pool.QueryRow(ctx, `SELECT max(version_id) FROM goose_db_version WHERE is_applied`).Scan(&version) != nil || version != migrations.Latest() {
			write(w, 503, map[string]string{"status": "schema_mismatch"})
			return
		}
		write(w, 200, map[string]string{"status": "ready", "scope": "API database/schema; worker health is separate"})
	})
	mux.HandleFunc("GET /metrics", a.protect("metrics", func(w http.ResponseWriter, r *http.Request, c Credential) { a.Metrics.ServeHTTP(w, r) }))
	mux.HandleFunc("POST /v1/operations", a.protect("write", func(w http.ResponseWriter, r *http.Request, c Credential) {
		var in domain.Input
		if !strict(w, r, &in) {
			return
		}
		if in.TenantID != "" && in.TenantID != c.TenantID {
			failure(w, domain.ErrNotFound)
			return
		}
		if !a.Providers[in.Provider] || !a.accepts(in.Provider, in.Type) {
			failure(w, domain.ErrInvalid)
			return
		}
		o, e := a.Store.Register(r.Context(), c.TenantID, in)
		if e != nil {
			failure(w, e)
			return
		}
		w.Header().Set("Location", "/v1/operations/"+o.ID)
		write(w, 202, o)
	}))
	mux.HandleFunc("GET /v1/operations", a.protect("read", func(w http.ResponseWriter, r *http.Request, c Credential) {
		items, e := a.Store.List(r.Context(), c.TenantID, domain.State(r.URL.Query().Get("state")))
		if e != nil {
			failure(w, e)
			return
		}
		write(w, 200, items)
	}))
	mux.HandleFunc("GET /v1/operations/{id}", a.protect("read", func(w http.ResponseWriter, r *http.Request, c Credential) {
		o, e := a.Store.Get(r.Context(), c.TenantID, r.PathValue("id"))
		if e != nil {
			failure(w, e)
			return
		}
		write(w, 200, o)
	}))
	for _, kind := range []string{"attempts", "observations", "decisions", "events"} {
		mux.HandleFunc("GET /v1/operations/{id}/"+kind, a.protect("read", func(w http.ResponseWriter, r *http.Request, c Credential) {
			var result any
			var e error
			id := r.PathValue("id")
			switch kind {
			case "attempts":
				result, e = a.Store.Attempts(r.Context(), c.TenantID, id)
			case "observations":
				result, e = a.Store.Observations(r.Context(), c.TenantID, id)
			case "decisions":
				result, e = a.Store.Decisions(r.Context(), c.TenantID, id)
			case "events":
				result, e = a.Store.Audit(r.Context(), c.TenantID, id)
			}
			if e != nil {
				failure(w, e)
				return
			}
			write(w, 200, result)
		}))
	}
	mux.HandleFunc("POST /v1/operations/{id}/approve", a.protect("approve", func(w http.ResponseWriter, r *http.Request, c Credential) {
		var in domain.Approval
		if !strict(w, r, &in) {
			return
		}
		if e := a.Store.Approve(r.Context(), c.TenantID, r.PathValue("id"), c.Actor(), in); e != nil {
			failure(w, e)
			return
		}
		o, e := a.Store.Get(r.Context(), c.TenantID, r.PathValue("id"))
		if e != nil {
			failure(w, e)
			return
		}
		write(w, 202, o)
	}))
	for _, action := range []string{"reconcile", "cancel"} {
		mux.HandleFunc("POST /v1/operations/{id}/"+action, a.protect("write", func(w http.ResponseWriter, r *http.Request, c Credential) {
			var in struct{}
			if !strict(w, r, &in) {
				return
			}
			e := a.Store.Control(r.Context(), c.TenantID, r.PathValue("id"), c.Actor(), action, 0)
			if e != nil {
				failure(w, e)
				return
			}
			o, e := a.Store.Get(r.Context(), c.TenantID, r.PathValue("id"))
			if e != nil {
				failure(w, e)
				return
			}
			write(w, 202, o)
		}))
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx := otel.GetTextMapPropagator().Extract(r.Context(), propagation.HeaderCarrier(r.Header))
		ctx, span := otel.Tracer("agentreconcile").Start(ctx, "http "+r.Method)
		defer span.End()
		started := time.Now()
		recorder := &statusRecorder{ResponseWriter: w, status: 200}
		r = r.WithContext(ctx)
		mux.ServeHTTP(recorder, r)
		if a.Log != nil && r.URL.Path != "/healthz" {
			// The route pattern, never the raw path or headers, keeps IDs and tokens out of logs.
			a.Log.Info("http request", "method", r.Method, "route", r.Pattern, "status", recorder.status, "duration_ms", time.Since(started).Milliseconds(), "trace_id", span.SpanContext().TraceID().String())
		}
	})
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (s *statusRecorder) WriteHeader(status int) {
	s.status = status
	s.ResponseWriter.WriteHeader(status)
}
