package integration

import (
	"agentreconcile/internal/domain"
	"agentreconcile/internal/lab"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

// buildBinary compiles the real CLI once per test run.
func buildBinary(t *testing.T) string {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "agentreconcile")
	cmd := exec.Command("go", "build", "-o", bin, "./cmd/agentreconcile")
	cmd.Dir = "../.."
	cmd.Env = append(os.Environ(), "CGO_ENABLED=0")
	if out, e := cmd.CombinedOutput(); e != nil {
		t.Fatalf("build: %v\n%s", e, out)
	}
	return bin
}

func workerEnv(h *lab.Harness) []string {
	return append(os.Environ(),
		"AR_DATABASE_URL="+os.Getenv("AR_TEST_DATABASE_URL"),
		"AR_TICKET_URL="+h.Tickets.URL,
		"AR_TICKET_TOKEN="+h.LabToken,
		"AR_WORKER_TENANT="+h.Tenant,
		"AR_WORKER_LEASE=2s",
		"AR_PROVIDER_TIMEOUT=1s",
		"AR_WORKER_BACKOFF=20ms",
		"AR_WORKER_POLL=20ms",
		"AR_WORKER_CONCURRENCY=2",
		"AR_ALLOW_FAULTS=true",
		"AR_LOG_LEVEL=warn",
	)
}

func waitFor(t *testing.T, h *lab.Harness, id string, done func(domain.Operation) bool) domain.Operation {
	t.Helper()
	deadline := time.Now().Add(30 * time.Second)
	for time.Now().Before(deadline) {
		o, e := h.Get(context.Background(), id)
		if e == nil && done(o) {
			return o
		}
		time.Sleep(50 * time.Millisecond)
	}
	o, _ := h.Get(context.Background(), id)
	t.Fatalf("operation did not reach expected state; last %s", o.State)
	return o
}

// TestWorkerProcessCrashRecovery kills a real worker process at a precise
// boundary, starts a fresh process, and checks the recovered outcome and the
// provider's actual side-effect count.
func TestWorkerProcessCrashRecovery(t *testing.T) {
	if os.Getenv("AR_TEST_DATABASE_URL") == "" {
		t.Skip("AR_TEST_DATABASE_URL required")
	}
	bin := buildBinary(t)
	for _, tc := range []struct {
		name, provider, crashAt string
		want                    domain.State
		effects, attempts       int
	}{
		// The provider committed but the process died before recording the response.
		{"plain_after_commit", "plain", "after_execute", domain.Completed, 1, 1},
		// Dispatch intent is durable but no request was sent. Without native
		// idempotency or proof, the intent must not be replayed blindly.
		{"plain_before_dispatch", "plain", "before_execute", domain.Manual, 0, 1},
		// With native idempotency the same crash recovers by retrying safely.
		{"native_before_dispatch", "native", "before_execute", domain.Completed, 1, 2},
		// The process died after verification but before persisting the decision.
		{"plain_after_verify", "plain", "after_verify", domain.Completed, 1, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := setup(t)
			ctx := context.Background()
			in := lab.Input(tc.provider)
			in.Policy.MaxChecks = 3
			o, e := h.Register(ctx, in)
			if e != nil {
				t.Fatal(e)
			}
			crashed := exec.Command(bin, "worker", "--crash-at="+tc.crashAt)
			crashed.Env = workerEnv(h)
			var stderr bytes.Buffer
			crashed.Stderr = &stderr
			e = crashed.Run()
			var exit *exec.ExitError
			if !errors.As(e, &exit) || exit.ExitCode() != 86 {
				t.Fatalf("worker did not crash at %s: %v\n%s", tc.crashAt, e, stderr.String())
			}
			mid, _ := h.Get(ctx, o.ID)
			if domain.Settled(mid.State) {
				t.Fatalf("crash left a settled state %s", mid.State)
			}
			recovered := exec.Command(bin, "worker")
			recovered.Env = workerEnv(h)
			recovered.Stderr = &stderr
			if e = recovered.Start(); e != nil {
				t.Fatal(e)
			}
			final := waitFor(t, h, o.ID, func(o domain.Operation) bool { return domain.Settled(o.State) })
			_ = recovered.Process.Signal(syscall.SIGTERM)
			if e = recovered.Wait(); e != nil {
				t.Fatalf("graceful shutdown failed: %v\n%s", e, stderr.String())
			}
			effects, e := h.Count(ctx, o.ID)
			if e != nil || final.State != tc.want || effects != tc.effects || final.Attempts != tc.attempts {
				t.Fatalf("want %s effects=%d attempts=%d; got %s effects=%d attempts=%d", tc.want, tc.effects, tc.attempts, final.State, effects, final.Attempts)
			}
			if tc.crashAt == "after_execute" || tc.crashAt == "before_execute" {
				attempts, _ := h.Store.Attempts(ctx, h.Tenant, o.ID)
				if attempts[0].State != "abandoned" || attempts[0].Transport != domain.TransportAmbiguous {
					t.Fatalf("interrupted attempt not preserved as ambiguous: %+v", attempts[0])
				}
			}
		})
	}
}

// TestAPIProcessRestartPreservesHistory restarts the real API process and
// reads the same journal back through the new process.
func TestAPIProcessRestartPreservesHistory(t *testing.T) {
	if os.Getenv("AR_TEST_DATABASE_URL") == "" {
		t.Skip("AR_TEST_DATABASE_URL required")
	}
	bin := buildBinary(t)
	h := setup(t)
	ctx := context.Background()
	o, e := h.Register(ctx, lab.Input("plain"))
	if e != nil {
		t.Fatal(e)
	}
	if o, e = h.Drain(ctx, o.ID); e != nil || o.State != domain.Completed {
		t.Fatal(o, e)
	}
	listener, e := net.Listen("tcp", "127.0.0.1:0")
	if e != nil {
		t.Fatal(e)
	}
	addr := listener.Addr().String()
	listener.Close()
	sum := sha256.Sum256([]byte(h.Token))
	credentials, _ := json.Marshal([]map[string]any{{"tenant_id": h.Tenant, "token_sha256": hex.EncodeToString(sum[:]), "scopes": []string{"read"}}})
	env := append(workerEnv(h), "AR_LISTEN="+addr, "AR_CREDENTIALS_JSON="+string(credentials))
	read := func() (domain.Operation, []domain.Audit) {
		var saved domain.Operation
		var events []domain.Audit
		client := *h.Client
		client.BaseURL = "http://" + addr
		for i := 0; i < 100; i++ {
			if e = client.Do(ctx, "GET", "/v1/operations/"+o.ID, nil, &saved); e == nil {
				break
			}
			time.Sleep(50 * time.Millisecond)
		}
		if e != nil {
			t.Fatal(e)
		}
		if e = client.Do(ctx, "GET", "/v1/operations/"+o.ID+"/events", nil, &events); e != nil {
			t.Fatal(e)
		}
		return saved, events
	}
	var before []domain.Audit
	for round := 0; round < 2; round++ {
		api := exec.Command(bin, "serve")
		api.Env = env
		if e = api.Start(); e != nil {
			t.Fatal(e)
		}
		saved, events := read()
		_ = api.Process.Kill()
		_ = api.Wait()
		if saved.State != domain.Completed || saved.Version != o.Version {
			t.Fatalf("round %d: %+v", round, saved)
		}
		if round == 1 && len(events) != len(before) {
			t.Fatalf("audit history changed across restart: %d vs %d", len(events), len(before))
		}
		before = events
	}
}
