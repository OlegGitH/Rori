package api

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"paro/internal/egress"
	"paro/internal/inbox"
	"paro/internal/state"
)

func (s *Server) inboxPilotRoutes(mux *http.ServeMux) {
	app := func(fn http.HandlerFunc) http.HandlerFunc { return s.projectApplication("telegram-inbox", fn) }
	mux.HandleFunc("GET /v1/projects/{id}/inbox/items", app(s.inboxItems))
	mux.HandleFunc("GET /v1/projects/{id}/inbox/items/{item}/history", app(s.inboxHistory))
	mux.HandleFunc("PATCH /v1/projects/{id}/inbox/items/{item}/tags", app(s.inboxTags))
	mux.HandleFunc("POST /v1/projects/{id}/inbox/exports", app(s.inboxCreateExport))
	mux.HandleFunc("GET /v1/projects/{id}/inbox/exports/{export}", app(s.inboxDownloadExport))
	mux.HandleFunc("POST /v1/projects/{id}/inbox/connections/{connection}/bot", app(s.inboxConnectBot))
	mux.HandleFunc("POST /v1/projects/{id}/inbox/connections/{connection}/bot/test", app(s.inboxTestBot))
	mux.HandleFunc("PUT /v1/projects/{id}/inbox/connections/{connection}/bot", app(s.inboxEnableBot))
	mux.HandleFunc("GET /v1/projects/{id}/inbox/experiment", app(s.inboxExperiment))
	mux.HandleFunc("POST /v1/projects/{id}/inbox/experiment", app(s.inboxEnsureExperiment))
	mux.HandleFunc("POST /v1/projects/{id}/inbox/experiment/records", app(s.inboxExperimentRecord))
	mux.HandleFunc("POST /v1/projects/{id}/inbox/experiment/participants", app(s.inboxParticipant))
	mux.HandleFunc("POST /v1/projects/{id}/inbox/experiment/start", app(s.inboxStartPilot))
	mux.HandleFunc("GET /v1/projects/{id}/income/inbox-pilots", s.projectApplication("income-manager", s.incomeInboxPilots))
}
func inboxHuman(w http.ResponseWriter, r *http.Request) bool {
	p, ok := principalFrom(r.Context())
	if !ok || (p.Role != "admin" && p.Role != "operator") || (p.AuthMethod != "personal_token" && p.AuthMethod != "bootstrap_token" && p.AuthMethod != "workos_session") {
		write(w, 403, map[string]string{"error": "An authenticated human operator is required"})
		return false
	}
	return true
}
func inboxQuery(r *http.Request) state.InboxQuery {
	q := r.URL.Query()
	limit, e := strconv.Atoi(q.Get("limit"))
	if e != nil && q.Get("limit") != "" {
		limit = -1
	}
	return state.InboxQuery{Query: q.Get("query"), Tag: q.Get("tag"), Connection: q.Get("source"), Kind: q.Get("kind"), From: q.Get("from"), Before: q.Get("before"), Limit: limit}
}
func (s *Server) inboxItems(w http.ResponseWriter, r *http.Request) {
	v, e := s.Store.InboxItems(r.Context(), r.PathValue("id"), inboxQuery(r))
	s.respond(w, r, v, e, 200)
}
func (s *Server) inboxHistory(w http.ResponseWriter, r *http.Request) {
	v, e := s.Store.InboxHistory(r.Context(), r.PathValue("id"), r.PathValue("item"), r.URL.Query().Get("version_cursor"), r.URL.Query().Get("event_cursor"))
	s.respond(w, r, v, e, 200)
}
func (s *Server) inboxTags(w http.ResponseWriter, r *http.Request) {
	var in state.InboxTagInput
	if e := decode(w, r, &in); e != nil {
		s.respond(w, r, nil, e, 0)
		return
	}
	v, e := s.Store.TagInboxItem(r.Context(), r.PathValue("id"), r.PathValue("item"), in)
	s.respond(w, r, v, e, 200)
}
func (s *Server) inboxCreateExport(w http.ResponseWriter, r *http.Request) {
	var in state.InboxExportInput
	if e := decode(w, r, &in); e != nil {
		s.respond(w, r, nil, e, 0)
		return
	}
	v, e := s.Store.CreateInboxExport(r.Context(), r.PathValue("id"), in)
	s.respond(w, r, v, e, 201)
}
func (s *Server) inboxDownloadExport(w http.ResponseWriter, r *http.Request) {
	v, e := s.Store.InboxExport(r.Context(), r.PathValue("id"), r.PathValue("export"))
	if e != nil {
		s.respond(w, r, nil, e, 0)
		return
	}
	w.Header().Set("Content-Type", "text/markdown; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="telegram-inbox-%s.md"`, v.ID))
	w.Header().Set("X-Content-SHA256", v.Hash)
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(200)
	_, _ = w.Write([]byte(v.Content))
}
func (s *Server) inboxBotAPI() inbox.BotAPI {
	if s.InboxBot != nil {
		return s.InboxBot
	}
	return &inbox.BotClient{HTTP: egress.Client(s.HTTPClient, s.Store, s.EgressOptions)}
}
func (s *Server) inboxConnectBot(w http.ResponseWriter, r *http.Request) {
	if !inboxAdmin(w, r) || !inboxHuman(w, r) {
		return
	}
	var in struct {
		Token string `json:"token"`
	}
	if e := decode(w, r, &in); e != nil {
		s.respond(w, r, nil, e, 0)
		return
	}
	if !inbox.ValidBotToken(in.Token) {
		s.respond(w, r, nil, state.ErrInvalid, 0)
		return
	}
	if _, e := s.Store.InboxConnection(r.Context(), r.PathValue("id"), r.PathValue("connection")); e != nil {
		s.respond(w, r, nil, e, 0)
		return
	}
	if s.Vault == nil {
		write(w, 503, map[string]string{"error": "Encrypted credential storage unavailable"})
		return
	}
	bot, e := s.inboxBotAPI().Identity(r.Context(), in.Token)
	if e != nil {
		write(w, 422, map[string]string{"error": "Bot verification failed. Check its token privately; it has not been enabled."})
		return
	}
	cipher, nonce, e := s.Vault.Seal(r.PathValue("connection"), "telegram-inbox", in.Token)
	if e != nil {
		s.respond(w, r, nil, e, 0)
		return
	}
	v, e := s.Store.SaveInboxBot(r.Context(), r.PathValue("id"), r.PathValue("connection"), in.Token, bot, cipher, nonce, s.Vault.Version())
	w.Header().Set("Cache-Control", "no-store")
	s.respond(w, r, v, e, 200)
}
func (s *Server) inboxStoredBot(w http.ResponseWriter, r *http.Request) (state.InboxBotSecret, string, bool) {
	saved, e := s.Store.InboxBotSecret(r.Context(), r.PathValue("id"), r.PathValue("connection"))
	if e != nil {
		s.respond(w, r, nil, e, 0)
		return saved, "", false
	}
	if s.Vault == nil {
		write(w, 503, map[string]string{"error": "Encrypted credentials unavailable"})
		return saved, "", false
	}
	token, e := s.Vault.Open(saved.ConnectionID, "telegram-inbox", saved.Ciphertext, saved.Nonce)
	if e != nil {
		write(w, 503, map[string]string{"error": "Encrypted credentials unavailable"})
		return saved, "", false
	}
	return saved, token, true
}
func (s *Server) inboxTestBot(w http.ResponseWriter, r *http.Request) {
	if !inboxAdmin(w, r) || !inboxHuman(w, r) {
		return
	}
	saved, token, ok := s.inboxStoredBot(w, r)
	if !ok {
		return
	}
	identity, e := s.inboxBotAPI().Identity(r.Context(), token)
	if e != nil || identity.ID != saved.BotID {
		write(w, 422, map[string]string{"error": "Bot identity test failed; reconnect privately"})
		return
	}
	hook, e := s.inboxBotAPI().Webhook(r.Context(), token)
	if e != nil {
		write(w, 503, map[string]string{"error": "Cannot check Telegram delivery configuration"})
		return
	}
	write(w, 200, map[string]any{"bot_id": identity.ID, "username": identity.Username, "bot_verified": true, "polling_available": hook.URL == "", "existing_webhook": hook.URL != "", "checked_at": time.Now().UTC()})
}
func (s *Server) inboxEnableBot(w http.ResponseWriter, r *http.Request) {
	if !inboxAdmin(w, r) || !inboxHuman(w, r) {
		return
	}
	var in struct {
		Enabled  bool `json:"enabled"`
		Revision int  `json:"expected_revision"`
	}
	if e := decode(w, r, &in); e != nil {
		s.respond(w, r, nil, e, 0)
		return
	}
	if !in.Enabled {
		v, e := s.Store.SetInboxBotEnabled(r.Context(), r.PathValue("id"), r.PathValue("connection"), false, in.Revision)
		s.respond(w, r, v, e, 200)
		return
	}
	saved, token, ok := s.inboxStoredBot(w, r)
	if !ok {
		return
	}
	if saved.Revision != in.Revision {
		s.respond(w, r, nil, state.ErrConflict, 0)
		return
	}
	if in.Enabled {
		identity, e := s.inboxBotAPI().Identity(r.Context(), token)
		if e != nil || identity.ID != saved.BotID {
			write(w, 422, map[string]string{"error": "Bot identity cannot be verified; polling was not enabled"})
			return
		}
		hook, e := s.inboxBotAPI().Webhook(r.Context(), token)
		if e != nil {
			write(w, 503, map[string]string{"error": "Cannot verify delivery mode"})
			return
		}
		if hook.URL != "" {
			write(w, 409, map[string]string{"error": "This bot already has a webhook. Remove it deliberately in its existing configuration before enabling polling; no webhook was changed."})
			return
		}
	}
	v, e := s.Store.SetInboxBotEnabled(r.Context(), r.PathValue("id"), saved.ConnectionID, in.Enabled, in.Revision)
	s.respond(w, r, v, e, 200)
}
func (s *Server) inboxExperiment(w http.ResponseWriter, r *http.Request) {
	v, e := s.Store.InboxExperiment(r.Context(), r.PathValue("id"))
	if errors.Is(e, state.ErrNotFound) {
		write(w, 200, map[string]any{"experiment": nil})
		return
	}
	s.respond(w, r, map[string]any{"experiment": v}, e, 200)
}
func (s *Server) inboxEnsureExperiment(w http.ResponseWriter, r *http.Request) {
	if !inboxHuman(w, r) {
		return
	}
	var in state.InboxExperimentInput
	if e := decode(w, r, &in); e != nil {
		s.respond(w, r, nil, e, 0)
		return
	}
	v, e := s.Store.EnsureInboxExperiment(r.Context(), r.PathValue("id"), in)
	s.respond(w, r, v, e, 201)
}
func (s *Server) inboxExperimentRecord(w http.ResponseWriter, r *http.Request) {
	if !inboxHuman(w, r) {
		return
	}
	var in state.InboxExperimentRecordInput
	if e := decode(w, r, &in); e != nil {
		s.respond(w, r, nil, e, 0)
		return
	}
	id, e := s.Store.AddInboxExperimentRecord(r.Context(), r.PathValue("id"), in)
	s.respond(w, r, map[string]string{"id": id}, e, 201)
}
func (s *Server) inboxParticipant(w http.ResponseWriter, r *http.Request) {
	if !inboxAdmin(w, r) || !inboxHuman(w, r) {
		return
	}
	var in state.InboxParticipantInput
	if e := decode(w, r, &in); e != nil {
		s.respond(w, r, nil, e, 0)
		return
	}
	e := s.Store.AddInboxParticipant(r.Context(), r.PathValue("id"), in)
	s.respond(w, r, map[string]bool{"enrolled": e == nil}, e, 201)
}
func (s *Server) inboxStartPilot(w http.ResponseWriter, r *http.Request) {
	if !inboxHuman(w, r) {
		return
	}
	var in struct {
		Problem string `json:"chosen_problem"`
	}
	if e := decode(w, r, &in); e != nil {
		s.respond(w, r, nil, e, 0)
		return
	}
	e := s.Store.StartInboxPilot(r.Context(), r.PathValue("id"), in.Problem)
	s.respond(w, r, map[string]bool{"started": e == nil}, e, 200)
}
func (s *Server) incomeInboxPilots(w http.ResponseWriter, r *http.Request) {
	v, e := s.Store.IncomeInboxExperiments(r.Context(), r.PathValue("id"))
	s.respond(w, r, v, e, 200)
}
