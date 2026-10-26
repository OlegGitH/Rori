package api

import (
	"context"
	"errors"
	"testing"
	"time"
)

type cleanupRadarStore struct {
	t   *testing.T
	key any
}

func (s cleanupRadarStore) FailRadarRefresh(ctx context.Context, id, reason string) error {
	s.t.Helper()
	if ctx.Err() != nil {
		s.t.Fatal("cleanup inherited expired search context")
	}
	if ctx.Value(s.key) != "organization" {
		s.t.Fatal("cleanup lost authenticated scope")
	}
	deadline, ok := ctx.Deadline()
	if !ok || time.Until(deadline) > 3*time.Second || time.Until(deadline) <= 0 {
		s.t.Fatal("cleanup must have a fresh bounded deadline")
	}
	if id != "refresh" || reason != "deadline" {
		s.t.Fatal("cleanup changed failure identity")
	}
	return errors.New("storage failure")
}
func TestRadarRefreshCleanupSurvivesExpiredContext(t *testing.T) {
	type scopeKey struct{}
	key := scopeKey{}
	ctx, cancel := context.WithCancel(context.WithValue(context.Background(), key, "organization"))
	cancel()
	if err := failRadarRefresh(ctx, cleanupRadarStore{t, key}, "refresh", "deadline"); err == nil {
		t.Fatal("storage error was hidden")
	}
}
