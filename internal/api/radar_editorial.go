package api

import (
	"context"
	"errors"
	"io"
	"net/http"
	"paro/internal/egress"
	"paro/internal/state"
	"time"
)

func (s *Server) radarEditorialHistory(w http.ResponseWriter, r *http.Request) {
	items, e := s.Store.RadarEditorialHistory(r.Context(), r.PathValue("slug"))
	s.respond(w, r, map[string]any{"items": items}, e, 200)
}
func (s *Server) radarEditorial(w http.ResponseWriter, r *http.Request) {
	p, _ := principalFrom(r.Context())
	if !humanProductOperator(p) {
		write(w, 403, map[string]string{"error": "Editorial approval requires an authenticated human operator."})
		return
	}
	var in state.RadarEditorialInput
	if e := decode(w, r, &in); e != nil {
		s.respond(w, r, nil, e, 0)
		return
	}
	if in.Action == "source_check" {
		s.respond(w, r, nil, state.ErrInvalid, 0)
		return
	}
	in.Key = r.Header.Get("Idempotency-Key")
	out, e := s.Store.ReviewRadarArticle(r.Context(), r.PathValue("slug"), in)
	s.respond(w, r, out, e, 201)
}
func (s *Server) radarSourceCheck(w http.ResponseWriter, r *http.Request) {
	a, e := s.Store.RadarArticle(r.Context(), r.PathValue("slug"))
	if e != nil {
		s.respond(w, r, nil, e, 0)
		return
	}
	var requested state.RadarEditorialInput
	if err := decode(w, r, &requested); err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	if requested.VersionID != a.VersionID || requested.ContentHash != a.ContentHash {
		s.respond(w, r, nil, state.ErrConflict, 0)
		return
	}
	key := r.Header.Get("Idempotency-Key")
	if key == "" || len(key) > 128 {
		s.respond(w, r, nil, state.ErrInvalid, 0)
		return
	}
	if prior, err := s.Store.RadarEditorialByKey(r.Context(), key); err == nil {
		if prior.Action != "source_check" || prior.VersionID != a.VersionID {
			s.respond(w, r, nil, state.ErrConflict, 0)
			return
		}
		write(w, 201, prior)
		return
	} else if !errors.Is(err, state.ErrNotFound) {
		s.respond(w, r, nil, err, 0)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	client := egress.Client(s.HTTPClient, s.Store, s.EgressOptions)
	client.Timeout = 3 * time.Second
	defer client.CloseIdleConnections()
	checks := []state.RadarSourceCheck{}
	for _, source := range a.Content.Sources {
		check := state.RadarSourceCheck{SourceID: source.ID, CheckedAt: time.Now().UTC(), Verdict: "unavailable", Note: "No successful retrieval; source claims remain unverified."}
		if ctx.Err() != nil {
			check.Note = "Overall source-check deadline reached; not checked."
			checks = append(checks, check)
			continue
		}
		req, err := http.NewRequestWithContext(ctx, "GET", source.URL, nil)
		if err == nil {
			req.Header.Set("User-Agent", "WorldFutureRadar/0.2 source-availability-check")
			res, err := client.Do(req)
			if err == nil {
				check.HTTPStatus = res.StatusCode
				body, readErr := io.ReadAll(io.LimitReader(res.Body, 256*1024+1))
				res.Body.Close()
				if readErr == nil && res.StatusCode >= 200 && res.StatusCode < 300 {
					check.Verdict = "reachable"
					captured := body
					if len(captured) > 256*1024 {
						captured = captured[:256*1024]
					}
					check.BodySHA256 = state.AccessHash(string(captured))
					check.Note = "Source endpoint responded; SHA-256 covers at most the first 256 KiB. Availability does not verify the article's claims."
					if len(body) > 256*1024 {
						check.Note = "Response exceeded capture limit; prefix SHA-256 only. Availability is not claim verification."
					}
				}
			}
		}
		checks = append(checks, check)
	}
	out, e := s.Store.ReviewRadarArticle(r.Context(), a.Slug, state.RadarEditorialInput{VersionID: a.VersionID, ContentHash: a.ContentHash, Action: "source_check", Checks: checks, Note: "Automated source availability only; no independent replication or factual endorsement.", Key: r.Header.Get("Idempotency-Key")})
	s.respond(w, r, out, e, 201)
}
