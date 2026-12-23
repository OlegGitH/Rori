package ratelimit

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
)

func TestMemoryTokenBucketAndHeaders(t *testing.T) {
	limiter := newMemoryLimiter()
	policy := Policy{Name: "test", Limit: 2, Window: time.Minute}
	first, err := limiter.Allow(context.Background(), "subject", policy)
	if err != nil || !first.Allowed || first.Remaining != 1 {
		t.Fatalf("first=%+v err=%v", first, err)
	}
	second, _ := limiter.Allow(context.Background(), "subject", policy)
	if !second.Allowed || second.Remaining != 0 {
		t.Fatalf("second=%+v", second)
	}
	third, _ := limiter.Allow(context.Background(), "subject", policy)
	if third.Allowed || third.RetryAfter <= 0 {
		t.Fatalf("third=%+v", third)
	}
	headers := Headers(third)
	for _, name := range []string{"RateLimit-Limit", "RateLimit-Remaining", "RateLimit-Reset", "Retry-After"} {
		if headers[name] == "" {
			t.Fatalf("missing %s", name)
		}
	}
}

func TestRedisTokenBucketIsAtomic(t *testing.T) {
	server := miniredis.RunT(t)
	limiter, err := NewRedis("redis://" + server.Addr() + "/0")
	if err != nil {
		t.Fatal(err)
	}
	defer limiter.Close()
	if err = limiter.Ping(context.Background()); err != nil {
		t.Fatal(err)
	}
	policy := Policy{Name: "submission", Limit: 2, Window: time.Minute}
	for index := range 3 {
		result, allowErr := limiter.Allow(context.Background(), "org-a", policy)
		if allowErr != nil {
			t.Fatal(allowErr)
		}
		if result.Allowed != (index < 2) {
			t.Fatalf("request %d allowed=%v", index+1, result.Allowed)
		}
		if index == 2 && result.RetryAfter < time.Second {
			t.Fatalf("retry delay = %s", result.RetryAfter)
		}
	}
	other, err := limiter.Allow(context.Background(), "org-b", policy)
	if err != nil || !other.Allowed {
		t.Fatalf("independent organization result=%+v err=%v", other, err)
	}
	if _, err = limiter.Allow(context.Background(), "", policy); err == nil {
		t.Fatal("empty rate-limit key accepted")
	}
	if _, err = NewRedis("://bad"); err == nil {
		t.Fatal("invalid Redis URL accepted")
	}
}
func TestRedisOutagePolicy(t *testing.T) {
	limiter, err := NewRedis("redis://127.0.0.1:1/0")
	if err != nil {
		t.Fatal(err)
	}
	defer limiter.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	read, resultErr := limiter.Allow(ctx, "reader", Policy{Name: "read", Limit: 10, Window: time.Minute, FailOpenRead: true})
	if resultErr != nil || !read.Fallback || !read.Allowed {
		t.Fatalf("read=%+v err=%v", read, resultErr)
	}
	ctx2, cancel2 := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel2()
	_, mutationErr := limiter.Allow(ctx2, "writer", Policy{Name: "write", Limit: 10, Window: time.Minute})
	if !errors.Is(mutationErr, ErrUnavailable) {
		t.Fatalf("mutation err=%v", mutationErr)
	}
}
