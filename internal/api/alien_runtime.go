package api

import (
	"github.com/OlegGitH/Rori/internal/runtimeprotocol"
	"github.com/OlegGitH/Rori/internal/state"
	"net/http"
)

func (s *Server) runtimeFallbacks(w http.ResponseWriter, r *http.Request) {
	out, err := s.Store.RuntimeFallbacks(r.Context())
	s.respond(w, r, out, err, 200)
}
func (s *Server) saveRuntimeFallback(w http.ResponseWriter, r *http.Request) {
	p, ok := principalFrom(r.Context())
	if !ok || p.Role != "admin" || !hasPermission(p, "admin") {
		write(w, 403, map[string]string{"error": "administrator permission required for automatic fallback"})
		return
	}
	var in state.RuntimeFallbackInput
	if err := decode(w, r, &in); err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	out, err := s.Store.SaveRuntimeFallback(r.Context(), r.PathValue("id"), in)
	s.respond(w, r, out, err, 200)
}

func (s *Server) runtimeWorkers(w http.ResponseWriter, r *http.Request) {
	out, err := s.Store.RuntimeWorkers(r.Context())
	s.respond(w, r, out, err, 200)
}
func (s *Server) runtimeControl(w http.ResponseWriter, r *http.Request) {
	p, ok := principalFrom(r.Context())
	action := r.PathValue("action")
	if !ok || !hasPermission(p, "execute") || ((action == "allow-edits" || action == "read-only") && p.Role != "admin") {
		write(w, 403, map[string]string{"error": "runtime policy permission required"})
		return
	}
	s.respond(w, r, nil, s.Store.ControlRuntime(r.Context(), r.PathValue("id"), action), 204)
}
func (s *Server) runtimeRegister(w http.ResponseWriter, r *http.Request) {
	var in runtimeprotocol.Registration
	if err := decode(w, r, &in); err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	out, err := s.Store.RegisterRuntime(r.Context(), alienIdentity(r), in)
	s.respond(w, r, out, err, 200)
}
func (s *Server) runtimePulse(w http.ResponseWriter, r *http.Request) {
	var in runtimeprotocol.Pulse
	if err := decode(w, r, &in); err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	out, err := s.Store.PulseRuntime(r.Context(), alienIdentity(r), r.PathValue("id"), in)
	s.respond(w, r, out, err, 200)
}
func (s *Server) runtimeClaim(w http.ResponseWriter, r *http.Request) {
	var in runtimeprotocol.ClaimInput
	if err := decode(w, r, &in); err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	out, err := s.Store.ClaimRuntimeTask(r.Context(), alienIdentity(r), r.PathValue("id"), in)
	s.respond(w, r, out, err, 200)
}
