package api

import (
	"errors"
	"io"
	"net/http"
	"strings"

	"paro/internal/state"
)

func (s *Server) inboxBoard(w http.ResponseWriter, r *http.Request) {
	out, err := s.Store.Inbox(r.Context(), r.PathValue("id"))
	s.respond(w, r, out, err, 200)
}
func (s *Server) inboxItem(w http.ResponseWriter, r *http.Request) {
	out, err := s.Store.InboxItem(r.Context(), r.PathValue("id"), r.PathValue("item"))
	s.respond(w, r, out, err, 200)
}
func inboxAdmin(w http.ResponseWriter, r *http.Request) bool {
	p, ok := principalFrom(r.Context())
	if !ok || p.Role != "admin" || !hasPermission(p, "admin") {
		write(w, 403, map[string]string{"error": "administrator permission required"})
		return false
	}
	return true
}
func (s *Server) createInboxConnection(w http.ResponseWriter, r *http.Request) {
	if !inboxAdmin(w, r) {
		return
	}
	var in state.InboxConnectionInput
	if err := decode(w, r, &in); err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	out, err := s.Store.CreateInboxConnection(r.Context(), r.PathValue("id"), in)
	s.respond(w, r, out, err, 201)
}
func (s *Server) setInboxConnection(w http.ResponseWriter, r *http.Request) {
	if !inboxAdmin(w, r) {
		return
	}
	var in struct {
		Status string `json:"status"`
	}
	if err := decode(w, r, &in); err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	s.respond(w, r, nil, s.Store.SetInboxConnectionStatus(r.Context(), r.PathValue("id"), r.PathValue("connection"), in.Status), 204)
}
func inboxBody(w http.ResponseWriter, r *http.Request) ([]byte, bool) {
	if strings.ToLower(strings.TrimSpace(strings.Split(r.Header.Get("Content-Type"), ";")[0])) != "application/json" {
		write(w, 415, map[string]string{"error": "JSON content type required"})
		return nil, false
	}
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20))
	if err != nil {
		write(w, 413, map[string]string{"error": "body exceeds one MiB or cannot be read"})
		return nil, false
	}
	return raw, true
}
func (s *Server) inboxImport(w http.ResponseWriter, r *http.Request) {
	raw, ok := inboxBody(w, r)
	if !ok {
		return
	}
	out, err := s.Store.ReceiveInboxUpdate(r.Context(), r.PathValue("id"), r.PathValue("connection"), raw, "manual_import")
	s.inboxReceipt(w, r, out, err)
}
func (s *Server) inboxReceipt(w http.ResponseWriter, r *http.Request, out state.InboxReceipt, err error) {
	if errors.Is(err, state.ErrInboxDenied) {
		write(w, 403, map[string]string{"error": "Telegram source not permitted"})
		return
	}
	if err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	if out.Conflict {
		write(w, 409, out)
		return
	}
	write(w, 200, out)
}
func (s *Server) inboxWebhook(w http.ResponseWriter, r *http.Request) {
	org, err := s.Store.InboxWebhookOrganization(r.Context(), r.PathValue("connection"), r.Header.Get("X-Telegram-Bot-Api-Secret-Token"))
	if errors.Is(err, state.ErrNotFound) {
		write(w, 401, map[string]string{"error": "invalid webhook credentials"})
		return
	}
	if err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	// The server-owned connection is the only source of tenant scope.
	ctx := state.WithActor(state.WithOrganization(r.Context(), org), "integration:telegram:"+r.PathValue("connection"))
	r = r.WithContext(ctx)
	raw, ok := inboxBody(w, r)
	if !ok {
		return
	}
	out, err := s.Store.ReceiveInboxUpdate(ctx, "", r.PathValue("connection"), raw, "telegram_webhook")
	// Telegram retries non-2xx. Conflicting duplicate IDs are durably quarantined
	// in audit and acknowledged to prevent an endless poison-delivery loop.
	if err == nil && out.Conflict {
		write(w, 200, out)
		return
	}
	s.inboxReceipt(w, r, out, err)
}
