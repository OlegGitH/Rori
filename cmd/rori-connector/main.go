package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"github.com/OlegGitH/Rori/internal/connector"
	"github.com/OlegGitH/Rori/internal/envcompat"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
)

func main() {
	envcompat.Apply()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, connector.SafeError(err))
		os.Exit(1)
	}
}
func run(ctx context.Context, args []string) error {
	if len(args) == 0 {
		fmt.Println("rori-connector doctor [--runtime codex|claude|gemini]\nrori-connector init --config FILE --runtime NAME --workspace DIR --token-file FILE [--server URL]\nrori-connector run --config FILE [--once]\nSign in with the official CLI; use a scoped Alien token for Rori. New workers register paused.")
		return nil
	}
	flags := flag.NewFlagSet(args[0], flag.ContinueOnError)
	kind := flags.String("runtime", "", "codex, claude or gemini")
	file := flags.String("config", "", "private configuration file")
	workspace := flags.String("workspace", "", "existing workspace directory")
	token := flags.String("token-file", "", "private file containing a scoped Alien token")
	server := flags.String("server", "http://127.0.0.1:8080", "control plane origin")
	account := flags.String("account", "default", "stable account alias; same account must use the same alias")
	hours := flags.Int("hours", 1, "admission window1–7 hours")
	tasks := flags.Int("max-tasks", 3, "finite assigned task count1–50")
	chunks := flags.Int("max-chunks", 3, "maximum chunks per assignment1–20")
	minutes := flags.Int("chunk-minutes", 15, "one chunk1–60 minutes")
	mode := flags.String("mode", "read-only", "read-only or workspace-write; Rori must separately allow edits")
	model := flags.String("model", "", "optional model supported by the signed-in client")
	once := flags.Bool("once", false, "exit after one admitted chunk")
	if err := flags.Parse(args[1:]); err != nil {
		return err
	}
	switch args[0] {
	case "doctor":
		kinds := []string{*kind}
		if *kind == "" {
			kinds = []string{"codex", "claude", "gemini"}
		}
		out := []connector.DoctorResult{}
		for _, k := range kinds {
			out = append(out, connector.Doctor(ctx, k))
		}
		return json.NewEncoder(os.Stdout).Encode(out)
	case "init":
		if *file == "" || *workspace == "" || *token == "" {
			return fmt.Errorf("config, workspace and token-file are required")
		}
		if _, err := os.Lstat(*file); !os.IsNotExist(err) {
			return fmt.Errorf("configuration already exists or is inaccessible; it was not overwritten")
		}
		home, err := os.UserHomeDir()
		if err != nil {
			return err
		}
		root, err := filepath.EvalSymlinks(*workspace)
		if err != nil {
			return err
		}
		root, err = filepath.Abs(root)
		if err != nil {
			return err
		}
		secret, err := filepath.Abs(*token)
		if err != nil {
			return err
		}
		c := connector.Config{ID: connector.NewID(), Server: strings.TrimRight(*server, "/"), Runtime: *kind, AccountRef: *account, Workspace: root, TokenFile: secret, StateDir: filepath.Join(home, ".rori", "connectors", connector.NewID()), Mode: *mode, Model: *model, Hours: *hours, MaxTasks: *tasks, MaxChunks: *chunks, ChunkMinutes: *minutes, Resume: true}
		if err = c.Validate(); err != nil {
			return err
		}
		if err = connector.PrivateJSON(*file, c); err != nil {
			return err
		}
		fmt.Println("Saved private configuration. Sign in locally, run the connector, then enable its registered worker in Rori → Alien Agents.")
		return nil
	case "run":
		c, err := connector.ReadConfig(*file)
		if err != nil {
			return err
		}
		secret, err := connector.ReadToken(c.TokenFile)
		if err != nil {
			return err
		}
		api, err := connector.NewClient(c.Server, secret)
		if err != nil {
			return err
		}
		supervisor := connector.Supervisor{Config: c, API: api, Once: *once, Log: func(message string) { fmt.Println(message) }}
		return supervisor.Run(ctx)
	default:
		return fmt.Errorf("unknown command: use doctor, init or run")
	}
}
