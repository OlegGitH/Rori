package api

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"github.com/OlegGitH/Rori/internal/notify"
	"github.com/OlegGitH/Rori/internal/state"
)

// Default minimum seconds between two messages of a channel, by kind. Mail and
// chat are for people, so they are batched; machine endpoints are not delayed.
var defaultChannelInterval = map[string]int{state.ChannelEmail: 300, state.ChannelTelegram: 60, state.ChannelWebhook: 0, state.ChannelAPICall: 0}

// channelView is a channel as the API shows it: where it delivers, never the
// credential it uses.
type channelView struct {
	state.NotificationChannel
	Target string `json:"target"`
}

func viewChannel(c state.NotificationChannel) channelView {
	view := channelView{NotificationChannel: c}
	if config, err := notify.ParseConfig(c.Kind, c.Config); err == nil {
		view.Target = config.Target(c.Kind)
	}
	return view
}

// notificationChannels lists a project's channels together with what this
// installation can deliver and the categories a channel can subscribe to.
func (s *Server) notificationChannels(w http.ResponseWriter, r *http.Request) {
	channels, err := s.Store.NotificationChannels(r.Context(), r.PathValue("id"))
	if err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	views := make([]channelView, 0, len(channels))
	for _, c := range channels {
		views = append(views, viewChannel(c))
	}
	write(w, http.StatusOK, map[string]any{"channels": views, "kinds": s.Notifier.Kinds(), "categories": state.NotificationCategories(),
		"default_categories": state.DefaultChannelCategories, "default_intervals": defaultChannelInterval})
}

func (s *Server) createNotificationChannel(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Kind               string          `json:"kind"`
		Name               string          `json:"name"`
		Config             json.RawMessage `json:"config"`
		Secret             string          `json:"secret"`
		Categories         []string        `json:"categories"`
		MinIntervalSeconds *int            `json:"min_interval_seconds"`
	}
	if err := decode(w, r, &in); err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	ctx := r.Context()
	if s.Notifier == nil {
		s.respond(w, r, nil, fmt.Errorf("%w: notifications are not enabled on this installation", state.ErrInvalid), 0)
		return
	}
	if !stringIn(s.Notifier.Kinds(), in.Kind) {
		message := "unknown channel kind"
		if in.Kind == state.ChannelEmail {
			message = "email is not available: this installation has no outgoing mail server (RORI_SMTP_*)"
		}
		s.respond(w, r, nil, fmt.Errorf("%w: %s", state.ErrInvalid, message), 0)
		return
	}
	name := strings.TrimSpace(in.Name)
	if name == "" || len(name) > 120 {
		s.respond(w, r, nil, fmt.Errorf("%w: name needs 1 to 120 characters", state.ErrInvalid), 0)
		return
	}
	config, err := notify.ParseConfig(in.Kind, in.Config)
	if err == nil {
		err = notify.ValidateSecret(in.Kind, config, in.Secret)
	}
	if err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	categories := in.Categories
	if categories == nil {
		categories = state.DefaultChannelCategories
	}
	if !state.ValidChannelCategories(categories) {
		s.respond(w, r, nil, fmt.Errorf("%w: choose at least one known category", state.ErrInvalid), 0)
		return
	}
	interval := defaultChannelInterval[in.Kind]
	if in.MinIntervalSeconds != nil {
		interval = *in.MinIntervalSeconds
	}
	if interval < 0 || interval > 86400 {
		s.respond(w, r, nil, fmt.Errorf("%w: min_interval_seconds must be between 0 and 86400", state.ErrInvalid), 0)
		return
	}
	// Refuse a destination the network rules already forbid, so the problem is
	// reported now and not as a silent delivery failure later.
	if host := s.Notifier.Host(in.Kind, config); host != "" {
		if err = s.Store.CheckEgress(ctx, host); err != nil {
			s.respond(w, r, nil, err, 0)
			return
		}
	}
	secret, generated := in.Secret, ""
	if in.Kind == state.ChannelWebhook {
		raw := make([]byte, 32)
		if _, err = rand.Read(raw); err != nil {
			s.respond(w, r, nil, err, 0)
			return
		}
		secret = "whsec_" + hex.EncodeToString(raw)
		generated = secret
	}
	id := state.ID()
	input := state.NotificationChannelInput{ID: id, Kind: in.Kind, Name: name, Config: json.RawMessage(mustJSON(config)), Categories: categories, MinIntervalSeconds: interval}
	if secret != "" {
		if s.Vault == nil {
			s.respond(w, r, nil, fmt.Errorf("%w: the credential vault is not configured", state.ErrInvalid), 0)
			return
		}
		if input.Ciphertext, input.Nonce, err = s.Vault.Seal(id, "notification", secret); err != nil {
			s.respond(w, r, nil, err, 0)
			return
		}
	}
	channel, err := s.Store.CreateNotificationChannel(ctx, r.PathValue("id"), input)
	if err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	out := map[string]any{"channel": viewChannel(channel)}
	if generated != "" {
		// The signing secret is shown once; only its ciphertext is stored.
		out["secret"] = generated
	}
	write(w, http.StatusCreated, out)
}

func (s *Server) updateNotificationChannel(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Name               *string  `json:"name"`
		Categories         []string `json:"categories"`
		Status             *string  `json:"status"`
		MinIntervalSeconds *int     `json:"min_interval_seconds"`
	}
	if err := decode(w, r, &in); err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	channel, err := s.Store.UpdateNotificationChannel(r.Context(), r.PathValue("id"), r.PathValue("channel"),
		state.NotificationChannelPatch{Name: in.Name, Categories: in.Categories, Status: in.Status, MinIntervalSeconds: in.MinIntervalSeconds})
	if err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	write(w, http.StatusOK, map[string]any{"channel": viewChannel(channel)})
}

func (s *Server) deleteNotificationChannel(w http.ResponseWriter, r *http.Request) {
	err := s.Store.DeleteNotificationChannel(r.Context(), r.PathValue("id"), r.PathValue("channel"))
	s.respond(w, r, map[string]string{"id": r.PathValue("channel"), "status": "deleted"}, err, http.StatusOK)
}

// testNotificationChannel sends one test message now, so an administrator can
// see that the destination works. It changes neither the cursor nor the
// channel's status.
func (s *Server) testNotificationChannel(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	channel, err := s.Store.NotificationChannel(ctx, r.PathValue("id"), r.PathValue("channel"))
	if err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	secret := ""
	if len(channel.Ciphertext) > 0 {
		if s.Vault == nil {
			s.respond(w, r, nil, fmt.Errorf("%w: the credential vault is not configured", state.ErrInvalid), 0)
			return
		}
		if secret, err = s.Vault.Open(channel.ID, "notification", channel.Ciphertext, channel.Nonce); err != nil {
			s.respond(w, r, nil, err, 0)
			return
		}
	}
	if s.Notifier == nil {
		s.respond(w, r, nil, fmt.Errorf("%w: notifications are not enabled on this installation", state.ErrInvalid), 0)
		return
	}
	status, sendErr := s.Notifier.Send(ctx, notify.Delivery{Channel: channel, Secret: secret, OrganizationID: state.OrganizationID(ctx), Test: true})
	write(w, http.StatusOK, map[string]any{"ok": sendErr == nil, "status": status})
}

func stringIn(values []string, value string) bool {
	for _, v := range values {
		if v == value {
			return true
		}
	}
	return false
}
