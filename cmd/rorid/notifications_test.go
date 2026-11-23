package main

import (
	"os"
	"path/filepath"
	"testing"
)

func lookupFrom(values map[string]string) environmentLookup {
	return func(key string) string { return values[key] }
}

func TestLoadMailConfig(t *testing.T) {
	if config, err := loadMailConfig(lookupFrom(nil), true); err != nil || config != nil {
		t.Fatalf("no host must leave email unavailable: %v %v", config, err)
	}
	passwordFile := filepath.Join(t.TempDir(), "smtp-password")
	if err := os.WriteFile(passwordFile, []byte("from-file\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	good := map[string]string{"RORI_SMTP_HOST": "smtp.example.com", "RORI_SMTP_FROM": "Rori <rori@example.com>", "RORI_SMTP_USERNAME": "rori", "RORI_SMTP_PASSWORD_FILE": passwordFile}
	config, err := loadMailConfig(lookupFrom(good), true)
	if err != nil || config.Port != 587 || config.Security != "starttls" || config.Password != "from-file" {
		t.Fatalf("config = %+v err=%v", config, err)
	}
	for name, change := range map[string]map[string]string{
		"bad port":         {"RORI_SMTP_PORT": "smtp"},
		"unreadable file":  {"RORI_SMTP_PASSWORD_FILE": filepath.Join(t.TempDir(), "missing")},
		"missing from":     {"RORI_SMTP_FROM": ""},
		"plain production": {"RORI_SMTP_SECURITY": "none"},
		"unknown security": {"RORI_SMTP_SECURITY": "ssl"},
	} {
		values := map[string]string{}
		for k, v := range good {
			values[k] = v
		}
		for k, v := range change {
			values[k] = v
		}
		if _, err := loadMailConfig(lookupFrom(values), true); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
	values := map[string]string{"RORI_SMTP_HOST": "127.0.0.1", "RORI_SMTP_PORT": "1025", "RORI_SMTP_FROM": "rori@example.com", "RORI_SMTP_SECURITY": "none"}
	if _, err := loadMailConfig(lookupFrom(values), false); err != nil {
		t.Errorf("development plain mail: %v", err)
	}
}
