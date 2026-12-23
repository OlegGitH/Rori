package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/OlegGitH/Rori/internal/connector"
)

// All filesystem inputs are synthetic. No test admits a supervisor or invokes a
// known provider runtime. Tests that replace process globals must remain serial.
func captureOutput(t *testing.T, fn func() error) (string, error) {
	t.Helper()
	f, err := os.CreateTemp(t.TempDir(), "stdout")
	if err != nil {
		t.Fatal(err)
	}
	old := os.Stdout
	os.Stdout = f
	defer func() { os.Stdout = old; f.Close() }()
	callErr := fn()
	data, err := os.ReadFile(f.Name())
	if err != nil {
		t.Fatal(err)
	}
	return string(data), callErr
}

func TestRunParsing(t *testing.T) {
	cases := []struct {
		name string
		args []string
		want string
		help bool
	}{
		{"unknown command", []string{"unexpected"}, "unknown command", false},
		{"unknown flag", []string{"init", "--no-such-flag"}, "flag provided but not defined", false},
		{"missing flag value", []string{"init", "--workspace"}, "flag needs an argument", false},
		{"invalid integer", []string{"init", "--hours=one"}, "invalid value", false},
		{"invalid boolean", []string{"run", "--once=perhaps"}, "invalid boolean value", false},
		{"missing init arguments", []string{"init"}, "config, workspace and token-file are required", false},
		{"help", []string{"init", "--help"}, "", true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := run(context.Background(), tc.args)
			if tc.help {
				if !errors.Is(err, flag.ErrHelp) {
					t.Fatalf("got %v, want ErrHelp", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("got %v, want error containing %q", err, tc.want)
			}
		})
	}
}

func TestRunUsage(t *testing.T) {
	out, err := captureOutput(t, func() error { return run(context.Background(), nil) })
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"doctor", "init --config", "run --config", "register paused"} {
		if !strings.Contains(out, want) {
			t.Errorf("usage missing %q", want)
		}
	}
}

func initFixture(t *testing.T) (string, string, string) {
	t.Helper()
	root := t.TempDir()
	workspace := filepath.Join(root, "workspace")
	if err := os.Mkdir(workspace, 0700); err != nil {
		t.Fatal(err)
	}
	// UserHomeDir only resolves this synthetic path; no real home is inspected.
	t.Setenv("HOME", filepath.Join(root, "home"))
	return filepath.Join(root, "config.json"), workspace, filepath.Join(root, "synthetic-token")
}

func initArgs(config, workspace, token string) []string {
	return []string{"init", "--config", config, "--workspace", workspace, "--token-file", token, "--runtime", "codex"}
}

func TestInitRejectsInvalidConfiguration(t *testing.T) {
	cases := []struct{ name, flag, value, want string }{
		{"runtime", "runtime", "unknown-provider", "invalid worker identity or runtime"},
		{"missing runtime", "runtime", "", "invalid worker identity or runtime"},
		{"mode", "mode", "unrestricted", "invalid worker identity or runtime"},
		{"account", "account", "alias with spaces", "invalid worker identity or runtime"},
		{"remote http", "server", "http://example.invalid", "require HTTPS"},
		{"server credentials", "server", "https://user:synthetic@example.invalid", "origin without credentials"},
		{"server path", "server", "https://example.invalid/api", "origin without credentials"},
		{"server query", "server", "https://example.invalid?x=1", "origin without credentials"},
		{"server fragment", "server", "https://example.invalid#x", "origin without credentials"},
		{"server missing host", "server", "https://", "origin without credentials"},
		{"model newline", "model", "model\nname", "invalid model name"},
		{"hours low", "hours", "0", "invalid finite worker policy"},
		{"hours high", "hours", "8", "invalid finite worker policy"},
		{"tasks low", "max-tasks", "0", "invalid finite worker policy"},
		{"tasks high", "max-tasks", "51", "invalid finite worker policy"},
		{"chunks low", "max-chunks", "0", "invalid finite worker policy"},
		{"chunks high", "max-chunks", "21", "invalid finite worker policy"},
		{"minutes low", "chunk-minutes", "0", "invalid finite worker policy"},
		{"minutes high", "chunk-minutes", "61", "invalid finite worker policy"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			config, workspace, token := initFixture(t)
			args := append(initArgs(config, workspace, token), "--"+tc.flag, tc.value)
			err := run(context.Background(), args)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("got %v, want %q", err, tc.want)
			}
			if _, err := os.Lstat(config); !os.IsNotExist(err) {
				t.Fatalf("invalid init created config: %v", err)
			}
		})
	}
}

func TestInitPathBoundaries(t *testing.T) {
	for _, name := range []string{"missing workspace", "file workspace", "token inside workspace", "token equals workspace", "state inside workspace"} {
		t.Run(name, func(t *testing.T) {
			config, workspace, token := initFixture(t)
			switch name {
			case "missing workspace":
				workspace = filepath.Join(workspace, "missing")
			case "file workspace":
				workspace = filepath.Join(workspace, "file")
				if err := os.WriteFile(workspace, []byte("synthetic"), 0600); err != nil {
					t.Fatal(err)
				}
			case "token inside workspace":
				token = filepath.Join(workspace, "token")
			case "token equals workspace":
				token = workspace
			case "state inside workspace":
				t.Setenv("HOME", workspace)
			}
			if err := run(context.Background(), initArgs(config, workspace, token)); err == nil {
				t.Fatal("unsafe init succeeded")
			}
			if _, err := os.Lstat(config); !os.IsNotExist(err) {
				t.Fatalf("unsafe init created config: %v", err)
			}
		})
	}
}

func TestInitRequiresEachPath(t *testing.T) {
	for _, missing := range []string{"config", "workspace", "token-file"} {
		t.Run(missing, func(t *testing.T) {
			config, workspace, token := initFixture(t)
			args := append(initArgs(config, workspace, token), "--"+missing, "")
			err := run(context.Background(), args)
			if err == nil || !strings.Contains(err.Error(), "are required") {
				t.Fatalf("got %v", err)
			}
		})
	}
}

func TestInitRefusesExistingConfiguration(t *testing.T) {
	for _, kind := range []string{"file", "directory", "dangling symlink"} {
		t.Run(kind, func(t *testing.T) {
			config, workspace, token := initFixture(t)
			sentinel := []byte("synthetic existing config; preserve exactly")
			var err error
			switch kind {
			case "file":
				err = os.WriteFile(config, sentinel, 0600)
			case "directory":
				err = os.Mkdir(config, 0700)
			case "dangling symlink":
				err = os.Symlink(filepath.Join(t.TempDir(), "absent"), config)
			}
			if err != nil {
				t.Fatal(err)
			}
			before, err := os.Lstat(config)
			if err != nil {
				t.Fatal(err)
			}
			err = run(context.Background(), initArgs(config, workspace, token))
			if err == nil || !strings.Contains(err.Error(), "not overwritten") {
				t.Fatalf("got %v", err)
			}
			after, err := os.Lstat(config)
			if err != nil {
				t.Fatal(err)
			}
			if !os.SameFile(before, after) {
				t.Fatal("existing configuration replaced")
			}
			if kind == "file" {
				data, err := os.ReadFile(config)
				if err != nil || string(data) != string(sentinel) {
					t.Fatalf("existing content changed: %v", err)
				}
			}
		})
	}
}

func TestInitPersistsNormalizedPrivateConfig(t *testing.T) {
	config, workspace, token := initFixture(t)
	args := append(initArgs(config, workspace, token), "--server", "https://example.invalid/", "--account", "synthetic-account", "--mode", "workspace-write", "--hours", "7", "--max-tasks", "50", "--max-chunks", "20", "--chunk-minutes", "60")
	_, err := captureOutput(t, func() error { return run(context.Background(), args) })
	if err != nil {
		t.Fatal(err)
	}
	c, err := connector.ReadConfig(config)
	if err != nil {
		t.Fatal(err)
	}
	canonicalWorkspace, err := filepath.EvalSymlinks(workspace)
	if err != nil {
		t.Fatal(err)
	}
	if c.Server != "https://example.invalid" || c.Workspace != canonicalWorkspace || c.TokenFile != token || c.AccountRef != "synthetic-account" || c.Mode != "workspace-write" || !c.Resume {
		t.Fatalf("unexpected persisted configuration: %+v", c)
	}
	if c.Hours != 7 || c.MaxTasks != 50 || c.MaxChunks != 20 || c.ChunkMinutes != 60 {
		t.Fatal("finite policy flags were not persisted")
	}
	info, err := os.Stat(config)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0600 {
		t.Fatalf("config permissions: %o", info.Mode().Perm())
	}
	if _, err := os.Stat(token); !os.IsNotExist(err) {
		t.Fatalf("init unexpectedly created token: %v", err)
	}
	// Missing synthetic token stops run before any client or API is constructed.
	err = run(context.Background(), []string{"run", "--config", config, "--once"})
	if err == nil || !strings.Contains(err.Error(), "cannot read scoped token file") {
		t.Fatalf("got %v", err)
	}
}

func TestRunRejectsMissingAndMalformedConfig(t *testing.T) {
	for _, malformed := range []bool{false, true} {
		config := filepath.Join(t.TempDir(), "config.json")
		if malformed {
			if err := os.WriteFile(config, []byte("{invalid"), 0600); err != nil {
				t.Fatal(err)
			}
		}
		if err := run(context.Background(), []string{"run", "--config", config}); err == nil {
			t.Fatalf("accepted config (malformed=%v)", malformed)
		}
	}
}

func TestDoctorUnknownRuntimeDoesNotInvokeClient(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	t.Setenv("HOME", t.TempDir())
	out, err := captureOutput(t, func() error { return run(context.Background(), []string{"doctor", "--runtime", "synthetic-unknown"}) })
	if err != nil {
		t.Fatal(err)
	}
	var results []connector.DoctorResult
	if err := json.Unmarshal([]byte(out), &results); err != nil {
		t.Fatal(err)
	}
	if len(results) != 1 {
		t.Fatalf("got %d results", len(results))
	}
	r := results[0]
	if r.Runtime != "synthetic-unknown" || r.Detail != "Unknown runtime" || r.Version != "" || r.SignIn != "" {
		t.Fatalf("unexpected doctor result: %+v", r)
	}
}
