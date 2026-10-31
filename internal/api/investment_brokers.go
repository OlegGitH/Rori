package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"paro/internal/broker"
	"paro/internal/state"
	"strconv"
	"strings"
	"time"
)

func (s *Server) investmentBrokers(w http.ResponseWriter, r *http.Request) {
	project := r.PathValue("id")
	connections, err := s.Store.BrokerConnections(r.Context(), project)
	if err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	credentials := []marketCredentialOption{}
	p, _ := principalFrom(r.Context())
	if hasPermission(p, "credentials:manage") {
		raw, e := s.Store.ListCredentials(r.Context())
		if e != nil {
			s.respond(w, r, nil, e, 0)
			return
		}
		for _, v := range raw {
			var c marketCredentialOption
			if json.Unmarshal(v, &c) == nil && strings.HasPrefix(c.Provider, "broker-") {
				var status struct {
					Status string `json:"status"`
				}
				if json.Unmarshal(v, &status) == nil && status.Status == "active" {
					credentials = append(credentials, c)
				}
			}
		}
	}
	write(w, 200, map[string]any{"connections": connections, "credentials": credentials, "execution_mode": "read_only"})
}
func (s *Server) createBrokerCredential(w http.ResponseWriter, r *http.Request) {
	p, _ := principalFrom(r.Context())
	if !hasPermission(p, "credentials:manage") {
		write(w, 403, map[string]string{"error": "Administrator credential permission required."})
		return
	}
	if s.Vault == nil {
		write(w, 503, map[string]string{"error": "Credential vault unavailable."})
		return
	}
	if _, err := s.Store.Project(r.Context(), r.PathValue("id")); err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	var in struct {
		broker.Spec
		broker.Keys
		Label string `json:"label"`
	}
	if decode(w, r, &in) != nil || !in.Spec.Valid() || !in.Keys.Valid() || strings.TrimSpace(in.Label) == "" || len(in.Label) > 100 {
		s.respond(w, r, nil, state.ErrInvalid, 0)
		return
	}
	// API keys are a separate vault resource. Saving them is not verification.
	id := state.ID()
	provider := in.Spec.CredentialProvider()
	secret, _ := json.Marshal(in.Keys)
	ciphertext, nonce, err := s.Vault.Seal(id, provider, string(secret))
	if err != nil {
		write(w, 503, map[string]string{"error": "Credential encryption unavailable."})
		return
	}
	data, err := s.Store.CreateCredential(r.Context(), id, state.CredentialInput{Provider: provider, Label: in.Label, Ciphertext: ciphertext, Nonce: nonce, LastFour: lastFour(in.APIKey), KeyVersion: s.Vault.Version()})
	s.respond(w, r, data, err, 201)
}
func (s *Server) createBrokerConnection(w http.ResponseWriter, r *http.Request) {
	// Linking a key grants this project read access to that broker account.
	p, _ := principalFrom(r.Context())
	if !hasPermission(p, "credentials:manage") {
		write(w, 403, map[string]string{"error": "An administrator must link a brokerage credential."})
		return
	}
	if !validMarketKey(r) {
		s.respond(w, r, nil, state.ErrInvalid, 0)
		return
	}
	var c state.BrokerConnection
	if decode(w, r, &c) != nil {
		s.respond(w, r, nil, state.ErrInvalid, 0)
		return
	}
	out, err := s.Store.CreateBrokerConnection(r.Context(), r.PathValue("id"), r.Header.Get("Idempotency-Key"), c)
	s.respond(w, r, out, err, 201)
}
func (s *Server) syncBroker(w http.ResponseWriter, r *http.Request) {
	if !validMarketKey(r) {
		s.respond(w, r, nil, state.ErrInvalid, 0)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 12*time.Second)
	defer cancel()
	project, id, key := r.PathValue("id"), r.PathValue("connection"), r.Header.Get("Idempotency-Key")
	if _, err := s.Store.BrokerConnection(ctx, project, id); err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	var out *state.BrokerSync
	cached := false
	err := s.Store.WithBrokerLock(ctx, id, func() error {
		c, e := s.Store.BrokerConnection(ctx, project, id)
		if e != nil {
			return e
		}
		if c.Disconnected {
			return state.ErrConflict
		}
		delivery, e := s.Store.BrokerSyncDelivery(ctx, project, id, key)
		if e != nil {
			return e
		}
		if delivery != nil {
			out = delivery
			cached = true
			return nil
		}
		if c.Latest != nil && c.CredentialStatus == "active" && !c.CredentialUpdatedAt.After(c.Latest.CheckedAt) {
			wait := 60
			if c.Latest.RetryAfter > wait {
				wait = c.Latest.RetryAfter
			}
			if time.Since(c.Latest.CheckedAt) < time.Duration(wait)*time.Second {
				out = c.Latest
				cached = true
				return s.Store.ReuseBrokerSync(ctx, project, key, out)
			}
		}
		v := state.BrokerSync{ConnectionID: id, CheckedAt: time.Now().UTC(), Status: "vault_unavailable"}
		if s.Vault != nil {
			credential, e := s.Store.CredentialForTest(ctx, c.CredentialID)
			if e != nil {
				if errors.Is(e, state.ErrNotFound) {
					v.Status = "credential_revoked"
				} else {
					return e
				}
			} else {
				if credential.Provider != c.Spec.CredentialProvider() {
					return state.ErrInvalid
				}
				secret, e := s.Vault.Open(credential.ID, credential.Provider, credential.Ciphertext, credential.Nonce)
				var keys broker.Keys
				if e != nil || json.Unmarshal([]byte(secret), &keys) != nil || !keys.Valid() {
					v.Status = "credential_revoked"
				} else {
					client, e := s.outbound(ctx, c.Spec.Origin())
					if e != nil {
						v.Status = "policy_blocked"
					} else {
						defer client.CloseIdleConnections()
						portfolio, e := broker.Fetch(ctx, client, c.Spec, keys)
						if e == nil {
							current, checkErr := s.Store.CredentialForTest(ctx, c.CredentialID)
							e = checkErr
							if e != nil {
								if !errors.Is(e, state.ErrNotFound) {
									return e
								}
								v.Status = "credential_revoked"
							} else if !current.UpdatedAt.Equal(credential.UpdatedAt) {
								v.Status = "credential_changed"
							} else {
								v.Status = "connected"
								v.Portfolio = &portfolio
							}
						} else {
							var failure *broker.Error
							if errors.As(e, &failure) {
								v.Status = failure.Code
								v.RetryAfter = failure.RetryAfter
							} else {
								v.Status = "unavailable"
							}
						}
					}
				}
			}
		}
		// Preserve a timeout observation even after the outbound deadline expires.
		saveCtx, stop := context.WithTimeout(context.WithoutCancel(r.Context()), 3*time.Second)
		defer stop()
		out, e = s.Store.SaveBrokerSync(saveCtx, project, key, v)
		return e
	})
	if err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	if out.Status == "rate_limited" {
		w.Header().Set("Retry-After", timeUntilBrokerRetry(out))
	}
	write(w, 200, map[string]any{"sync": out, "cached": cached})
}
func (s *Server) disconnectBroker(w http.ResponseWriter, r *http.Request) {
	if !validMarketKey(r) {
		s.respond(w, r, nil, state.ErrInvalid, 0)
		return
	}
	ctx := r.Context()
	project, id := r.PathValue("id"), r.PathValue("connection")
	if _, err := s.Store.BrokerConnection(ctx, project, id); err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	var c state.BrokerConnection
	err := s.Store.WithBrokerLock(ctx, id, func() error {
		var e error
		c, e = s.Store.DisconnectBroker(ctx, project, id, r.Header.Get("Idempotency-Key"))
		return e
	})
	s.respond(w, r, c, err, 200)
}

func timeUntilBrokerRetry(v *state.BrokerSync) string {
	n := int(time.Until(v.CheckedAt.Add(time.Duration(v.RetryAfter)*time.Second)).Seconds()) + 1
	if n < 1 {
		n = 1
	}
	return strconv.Itoa(n)
}

// Generic vault rotation also supports broker pairs, without accepting a
// malformed replacement or displaying the end of the JSON as a key suffix.
func credentialLastFour(provider, secret string) (string, error) {
	if strings.HasPrefix(provider, "broker-") {
		var keys broker.Keys
		if json.Unmarshal([]byte(secret), &keys) != nil || !keys.Valid() {
			return "", state.ErrInvalid
		}
		return lastFour(keys.APIKey), nil
	}
	return lastFour(secret), nil
}
