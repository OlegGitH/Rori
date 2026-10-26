package providercontrol

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
)

func testControl(t *testing.T, organizationLimit, globalLimit int) (*RedisControl, *miniredis.Miniredis) {
	t.Helper()
	server := miniredis.RunT(t)
	control, err := New("redis://"+server.Addr()+"/0", organizationLimit, globalLimit)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = control.Close() })
	return control, server
}

func TestNewValidatesConfiguration(t *testing.T) {
	if _, err := New("://bad", 1, 1); err == nil {
		t.Fatal("invalid Redis URL accepted")
	}
	if _, err := New("redis://127.0.0.1:6379", 0, 1); err == nil {
		t.Fatal("zero organization limit accepted")
	}
}

func TestAcquireEnforcesOrganizationAndGlobalLimits(t *testing.T) {
	ctx := context.Background()
	control, _ := testControl(t, 1, 2)
	if err := control.Ping(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := control.Acquire(ctx, "", "credential", "openai", "model"); err == nil {
		t.Fatal("missing identity accepted")
	}
	first, err := control.Acquire(ctx, "org-a", "credential-a", "openai", "model")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = control.Acquire(ctx, "org-a", "credential-a", "openai", "model"); err == nil {
		t.Fatal("organization concurrency limit was not enforced")
	} else {
		var wait *BackpressureError
		if !errors.As(err, &wait) || wait.RetryAfter() <= 0 || !wait.Temporary() {
			t.Fatalf("backpressure error = %T %v", err, err)
		}
	}
	second, err := control.Acquire(ctx, "org-b", "credential-b", "openai", "model")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = control.Acquire(ctx, "org-c", "credential-c", "openai", "model"); err == nil {
		t.Fatal("global concurrency limit was not enforced")
	}
	first.Release(ctx)
	second.Release(ctx)
	third, err := control.Acquire(ctx, "org-a", "credential-a", "openai", "model")
	if err != nil {
		t.Fatalf("released lease was not reusable: %v", err)
	}
	third.Release(ctx)
}

func TestCircuitOpensAndAllowsSingleHalfOpenProbe(t *testing.T) {
	ctx := context.Background()
	control, server := testControl(t, 5, 20)
	for range 5 {
		lease, err := control.Acquire(ctx, "org-a", "credential-a", "openai", "model")
		if err != nil {
			t.Fatal(err)
		}
		lease.Record(ctx, true)
		lease.Release(ctx)
	}
	if _, err := control.Acquire(ctx, "org-a", "credential-a", "openai", "model"); err == nil {
		t.Fatal("circuit did not open after five transient failures")
	}
	server.FastForward(61 * time.Second)
	probe, err := control.Acquire(ctx, "org-a", "credential-a", "openai", "model")
	if err != nil {
		t.Fatalf("half-open probe was not allowed: %v", err)
	}
	if _, err = control.Acquire(ctx, "org-b", "credential-b", "openai", "model"); err == nil {
		t.Fatal("second half-open probe was allowed")
	}
	probe.Record(ctx, false)
	probe.Release(ctx)
	lease, err := control.Acquire(ctx, "org-b", "credential-b", "openai", "model")
	if err != nil {
		t.Fatalf("successful probe did not close circuit: %v", err)
	}
	lease.Release(ctx)
}

func TestAPINexPacingSharedAcrossModelsAndWorkers(t *testing.T) {
	ctx := context.Background()
	control, server := testControl(t, 5, 20)
	second, err := New("redis://"+server.Addr()+"/0", 5, 20)
	if err != nil {
		t.Fatal(err)
	}
	defer second.Close()
	first, err := control.Acquire(ctx, "org-a", "key-a", "apinex", "free/model-one")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = second.Acquire(ctx, "org-a", "key-a", "apinex", "free/model-two"); err == nil {
		t.Fatal("parallel gateway calls allowed")
	}
	server.FastForward(20 * time.Second)
	first.Release(ctx)
	if _, err = second.Acquire(ctx, "org-a", "key-a", "apinex", "free/model-two"); err == nil {
		t.Fatal("model change bypassed shared pacing")
	} else {
		var wait *BackpressureError
		if !errors.As(err, &wait) || wait.Delay < 12*time.Second {
			t.Fatal(err)
		}
	}
	unrelated, err := second.Acquire(ctx, "org-b", "key-b", "apinex", "free/model-two")
	if err != nil {
		t.Fatal("cross-org interference", err)
	}
	unrelated.Release(ctx)
	server.FastForward(14 * time.Second)
	next, err := second.Acquire(ctx, "org-a", "key-a", "apinex", "free/model-two")
	if err != nil {
		t.Fatal("pacing never recovered", err)
	}
	next.Release(ctx)
	server.Close()
	if _, err = control.Acquire(ctx, "org-a", "key-a", "apinex", "free/model-three"); err == nil {
		t.Fatal("Redis outage failed open")
	}
}
