package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"paro/internal/model"
)

func env(key, fallback string) string {
	if configured := os.Getenv(key); configured != "" {
		return configured
	}
	return fallback
}

type credentialClient struct {
	model.Client
	credentialID string
}

func (c credentialClient) CredentialID() string { return c.credentialID }

func main() {
	log := slog.New(slog.NewJSONHandler(os.Stderr, nil))
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, log); err != nil {
		log.Error("service.failed", "error", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, log *slog.Logger) error {
	config, err := loadStartupConfig(os.Args, os.Getenv)
	if err != nil {
		return err
	}
	return runService(ctx, log, config, os.Getenv, defaultServiceDependencies())
}
