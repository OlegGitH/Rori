package main

import (
	"errors"
	"os"
	"strconv"
	"strings"

	"github.com/OlegGitH/Rori/internal/notify"
)

// loadMailConfig reads the outgoing mail server from RORI_SMTP_*. Without
// RORI_SMTP_HOST email channels are unavailable and every other kind works.
func loadMailConfig(lookup environmentLookup, production bool) (*notify.MailConfig, error) {
	host := strings.TrimSpace(lookup("RORI_SMTP_HOST"))
	if host == "" {
		return nil, nil
	}
	port := 587
	if raw := strings.TrimSpace(lookup("RORI_SMTP_PORT")); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil {
			return nil, errors.New("RORI_SMTP_PORT must be a port number")
		}
		port = parsed
	}
	password := lookup("RORI_SMTP_PASSWORD")
	if path := lookup("RORI_SMTP_PASSWORD_FILE"); path != "" {
		raw, err := os.ReadFile(path)
		if err != nil {
			return nil, errors.New("RORI_SMTP_PASSWORD_FILE could not be read")
		}
		password = strings.TrimSpace(string(raw))
	}
	config := notify.MailConfig{Host: host, Port: port, Username: lookup("RORI_SMTP_USERNAME"), Password: password,
		From: strings.TrimSpace(lookup("RORI_SMTP_FROM")), Security: value(lookup, "RORI_SMTP_SECURITY", notify.SecurityStartTLS)}
	if err := config.Validate(production); err != nil {
		return nil, err
	}
	return &config, nil
}
