package main

import (
	"testing"

	"github.com/OlegGitH/Rori/internal/modelcatalog"
)

func TestLocalModelServerConfiguration(t *testing.T) {
	load := func(environment, endpoint string) error {
		values := map[string]string{"RORI_ENV": environment, "DATABASE_URL": "postgres://db", "RORI_LOCAL_MODEL_URL": endpoint}
		_, err := loadStartupConfig([]string{"rorid", "worker"}, func(key string) string { return values[key] })
		return err
	}
	for _, endpoint := range []string{"", "http://local-model:11434/v1/responses", "http://127.0.0.1:11434/v1/responses"} {
		if err := load("development", endpoint); err != nil {
			t.Errorf("refused %q: %v", endpoint, err)
		}
	}
	// A private address or a dotted name would widen what model calls may
	// reach; the operator maps such a host to a single-word name instead.
	for _, endpoint := range []string{"http://192.168.1.20:11434/v1/responses", "http://169.254.169.254/v1/responses", "http://models.example.com/v1/responses", "http://local-model:11434"} {
		if err := load("development", endpoint); err == nil {
			t.Errorf("accepted %q", endpoint)
		}
	}
}

func TestLocalModelsAreFreeAndCanUseTools(t *testing.T) {
	lookup := func(key string) string {
		return map[string]string{"RORI_LOCAL_MODEL_URL": "http://local-model:11434/v1/responses"}[key]
	}
	if providers := environmentProviders(lookup); len(providers) != 1 || !providers["local"] {
		t.Errorf("providers = %v", providers)
	}
	// The name of a paid model must not give a local copy its price.
	for _, reference := range []string{"local::qwen3:8b", "ollama::gpt-4.1"} {
		if price, ok := modelcatalog.Lookup(reference); !ok || price.Cost(1_000_000, 1_000_000) != 0 {
			t.Errorf("%s price = %v, %v", reference, price, ok)
		}
	}
	if !modelcatalog.FunctionTools("local") {
		t.Error("a local model cannot act as the executive")
	}
}
