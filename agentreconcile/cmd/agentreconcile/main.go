package main

import (
	"agentreconcile/internal/domain"
	"agentreconcile/internal/engine"
	"agentreconcile/internal/httpapi"
	"agentreconcile/internal/lab"
	"agentreconcile/internal/postgres"
	"agentreconcile/internal/provider"
	"agentreconcile/internal/telemetry"
	"agentreconcile/migrations"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"github.com/google/uuid"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"time"
)

const version = "0.2.0"

const usage = `agentreconcile — verified business actions for AI agents

Usage:
  agentreconcile serve                      run the HTTP API
  agentreconcile worker [--crash-at=STAGE]  run the execution/verification worker
  agentreconcile migrate up                 apply forward-only migrations
  agentreconcile mock-ticket                run the synthetic ticket provider (lab)
  agentreconcile demo [--scenario=NAME]     run success, lost_response, unknown and eventual scenarios
  agentreconcile operations list [--state=STATE]
  agentreconcile operations inspect ID      operation plus attempts, evidence, decisions and audit events
  agentreconcile operations reconcile ID    request a read-only verification now
  agentreconcile operations cancel ID       stop future dispatch (an in-flight effect is still verified)
  agentreconcile operations approve ID --action=recheck|retry|attest_completed|attest_not_applied --version=N [--reason=TEXT] [--entity=ID]
  agentreconcile test-failures [--scenario=NAME]  run the fault matrix against AR_TEST_DATABASE_URL
  agentreconcile probe URL                  exit 0 when URL returns HTTP 200 (container health checks)
  agentreconcile version

Configuration is read from AR_* environment variables; see docs/operations.md.
Machine-readable results are written to stdout as JSON; logs go to stderr.
`

func output(v any) error { return json.NewEncoder(os.Stdout).Encode(v) }
func main() {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stderr, &slog.HandlerOptions{Level: logLevel()})))
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if e := run(ctx, os.Args[1:]); e != nil {
		fmt.Fprintln(os.Stderr, "agentreconcile:", e)
		os.Exit(1)
	}
}
func logLevel() slog.Level {
	var level slog.Level
	if level.UnmarshalText([]byte(os.Getenv("AR_LOG_LEVEL"))) != nil {
		return slog.LevelInfo
	}
	return level
}
func envDuration(name string, fallback, low, high time.Duration) (time.Duration, error) {
	raw := os.Getenv(name)
	if raw == "" {
		return fallback, nil
	}
	d, e := time.ParseDuration(raw)
	if e != nil || d < low || d > high {
		return 0, fmt.Errorf("%s must be a duration between %s and %s", name, low, high)
	}
	return d, nil
}
func envInt(name string, fallback, low, high int) (int, error) {
	raw := os.Getenv(name)
	if raw == "" {
		return fallback, nil
	}
	n, e := strconv.Atoi(raw)
	if e != nil || n < low || n > high {
		return 0, fmt.Errorf("%s must be an integer between %d and %d", name, low, high)
	}
	return n, nil
}

// trustedURL accepts HTTPS anywhere and plain HTTP only for loopback or the
// named lab hosts. Provider destinations come from operator configuration,
// never from API requests.
func trustedURL(raw string, labHosts ...string) (string, error) {
	u, e := url.Parse(raw)
	if e != nil || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return "", errors.New("invalid provider URL")
	}
	local := u.Hostname() == "127.0.0.1" || u.Hostname() == "localhost" || u.Hostname() == "::1"
	for _, h := range labHosts {
		local = local || u.Hostname() == h
	}
	if u.Scheme != "https" && !(u.Scheme == "http" && local) {
		return "", errors.New("provider URL must use https (http is allowed only for loopback lab hosts)")
	}
	return strings.TrimRight(raw, "/"), nil
}
func providerClient(timeout time.Duration) *http.Client {
	return &http.Client{Timeout: timeout, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
}

var githubRepo = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,100}/[A-Za-z0-9_.-]{1,100}$`)
var stripeKey = regexp.MustCompile(`^(sk|rk)_(test|live)_[A-Za-z0-9]{16,250}$`)

// registry builds the explicitly configured provider adapters.
func registry(timeout time.Duration) (map[string]provider.Adapter, error) {
	result := map[string]provider.Adapter{}
	if raw := os.Getenv("AR_TICKET_URL"); raw != "" {
		base, e := trustedURL(raw, "ticketlab")
		token := os.Getenv("AR_TICKET_TOKEN")
		if e != nil || len(token) < 24 {
			return nil, errors.New("configure a trusted AR_TICKET_URL and an AR_TICKET_TOKEN of at least 24 characters")
		}
		for _, mode := range []string{"native", "plain", "opaque"} {
			result[mode] = &provider.Ticket{BaseURL: base, Token: token, Mode: mode, Client: providerClient(timeout)}
		}
	}
	if repo := os.Getenv("AR_GITHUB_REPO"); repo != "" {
		api := os.Getenv("AR_GITHUB_API")
		if api == "" {
			api = "https://api.github.com"
		}
		base, e := trustedURL(api)
		token := os.Getenv("AR_GITHUB_TOKEN")
		if e != nil || !githubRepo.MatchString(repo) || len(token) < 20 {
			return nil, errors.New("configure AR_GITHUB_REPO as owner/name, a trusted AR_GITHUB_API and AR_GITHUB_TOKEN")
		}
		result["github"] = &provider.GitHub{BaseURL: base, Repo: repo, Token: token, Client: providerClient(timeout)}
	}
	if key := os.Getenv("AR_STRIPE_KEY"); key != "" {
		api := os.Getenv("AR_STRIPE_API")
		if api == "" {
			api = "https://api.stripe.com"
		}
		base, e := trustedURL(api)
		if e != nil || !stripeKey.MatchString(key) {
			return nil, errors.New("configure AR_STRIPE_KEY as a Stripe secret or restricted key and a trusted AR_STRIPE_API")
		}
		result["stripe"] = &provider.Stripe{BaseURL: base, Key: key, Client: providerClient(timeout)}
	}
	if len(result) == 0 {
		return nil, errors.New("configure at least one provider: AR_TICKET_URL, AR_GITHUB_REPO or AR_STRIPE_KEY")
	}
	return result, nil
}
func server(ctx context.Context, addr string, handler http.Handler) error {
	if addr == "" {
		addr = "127.0.0.1:8091"
	}
	srv := &http.Server{Addr: addr, Handler: handler, ReadHeaderTimeout: 3 * time.Second, ReadTimeout: 10 * time.Second, WriteTimeout: 10 * time.Second, IdleTimeout: 30 * time.Second, MaxHeaderBytes: 16 << 10}
	done := make(chan error, 1)
	go func() { done <- srv.ListenAndServe() }()
	slog.Info("listening", "address", addr)
	select {
	case e := <-done:
		if errors.Is(e, http.ErrServerClosed) {
			return nil
		}
		return errors.New("HTTP listener failed")
	case <-ctx.Done():
		shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		return srv.Shutdown(shutdown)
	}
}
func run(ctx context.Context, args []string) error {
	if len(args) == 0 || args[0] == "help" || args[0] == "-h" || args[0] == "--help" {
		fmt.Print(usage)
		if len(args) == 0 {
			return errors.New("choose a command")
		}
		return nil
	}
	switch args[0] {
	case "version":
		return output(map[string]string{"version": version})
	case "probe":
		return probe(ctx, args[1:])
	case "operations":
		return operations(ctx, args[1:])
	case "demo":
		return demo(ctx, args[1:])
	case "test-failures":
		return testFailures(ctx, args[1:])
	case "migrate", "serve", "worker", "mock-ticket":
	default:
		return fmt.Errorf("unknown command %q; run agentreconcile help", args[0])
	}
	database := os.Getenv("AR_DATABASE_URL")
	if database == "" {
		return errors.New("AR_DATABASE_URL required")
	}
	if args[0] == "migrate" {
		if len(args) != 2 || args[1] != "up" {
			return errors.New("only forward migrate up is supported")
		}
		if e := migrations.Up(ctx, database); e != nil {
			return errors.New("migration failed")
		}
		slog.Info("migrations applied", "version", migrations.Latest())
		return nil
	}
	store, e := postgres.Open(ctx, database)
	if e != nil {
		return errors.New("database unavailable")
	}
	defer store.Close()
	if args[0] == "mock-ticket" {
		if len(os.Getenv("AR_TICKET_TOKEN")) < 24 {
			return errors.New("AR_TICKET_TOKEN of at least 24 characters required")
		}
		addr := os.Getenv("AR_MOCK_LISTEN")
		if addr == "" {
			addr = "127.0.0.1:8092"
		}
		return server(ctx, addr, (&provider.Lab{Pool: store.Pool, Token: os.Getenv("AR_TICKET_TOKEN")}).Handler())
	}
	timeout, e := envDuration("AR_PROVIDER_TIMEOUT", 3*time.Second, 100*time.Millisecond, 2*time.Minute)
	if e != nil {
		return e
	}
	providers, e := registry(timeout)
	if e != nil {
		return e
	}
	journal := store
	if args[0] == "worker" {
		journal = nil
	}
	instruments, e := telemetry.New(ctx, journal)
	if e != nil {
		return errors.New("telemetry initialization failed")
	}
	defer func() {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_ = instruments.Close(ctx)
	}()
	if args[0] == "serve" {
		credentials, e := httpapi.Credentials(os.Getenv("AR_CREDENTIALS_JSON"))
		if e != nil {
			return e
		}
		names, types := map[string]bool{}, map[string][]string{}
		for name, adapter := range providers {
			names[name] = true
			if typed, ok := adapter.(provider.Typed); ok {
				types[name] = typed.OperationTypes()
			}
		}
		return server(ctx, os.Getenv("AR_LISTEN"), (&httpapi.API{Store: store, Credentials: credentials, Providers: names, Types: types, Metrics: instruments.Handler, Log: slog.Default()}).Handler())
	}
	return worker(ctx, store, providers, timeout, instruments, args[1:])
}
func worker(ctx context.Context, store *postgres.Store, providers map[string]provider.Adapter, timeout time.Duration, instruments *telemetry.Instruments, args []string) error {
	lease, e := envDuration("AR_WORKER_LEASE", 15*time.Second, time.Second, 10*time.Minute)
	if e != nil {
		return e
	}
	if timeout*2 > lease {
		return errors.New("AR_PROVIDER_TIMEOUT must be at most half of AR_WORKER_LEASE")
	}
	backoff, e := envDuration("AR_WORKER_BACKOFF", time.Second, 10*time.Millisecond, time.Minute)
	if e != nil {
		return e
	}
	poll, e := envDuration("AR_WORKER_POLL", 200*time.Millisecond, 10*time.Millisecond, 10*time.Second)
	if e != nil {
		return e
	}
	concurrency, e := envInt("AR_WORKER_CONCURRENCY", 4, 1, 64)
	if e != nil {
		return e
	}
	store.TenantFilter = os.Getenv("AR_WORKER_TENANT")
	w := &engine.Worker{Store: store, Providers: providers, Owner: "worker-" + uuid.NewString(), Lease: lease, Timeout: timeout, Backoff: backoff, Poll: poll, Concurrency: concurrency, Counter: instruments.Requests, Latency: instruments.Latency, Log: slog.Default()}
	flags := flag.NewFlagSet("worker", flag.ContinueOnError)
	crashAt := flags.String("crash-at", "", "exit the process at a boundary: before_execute, after_execute, before_verify, after_verify (requires AR_ALLOW_FAULTS=true)")
	if e = flags.Parse(args); e != nil {
		return e
	}
	if *crashAt != "" {
		if os.Getenv("AR_ALLOW_FAULTS") != "true" {
			return errors.New("fault injection requires AR_ALLOW_FAULTS=true")
		}
		switch *crashAt {
		case "before_execute", "after_execute", "before_verify", "after_verify":
		default:
			return errors.New("unknown crash boundary")
		}
		// A real process exit: no deferred cleanup, no lease release, no journal write.
		w.Hook = func(at string, c domain.Claim) error {
			if at == *crashAt {
				slog.Warn("injected crash", "stage", at, "operation_id", c.Operation.ID)
				os.Exit(86)
			}
			return nil
		}
	}
	if addr := os.Getenv("AR_METRICS_LISTEN"); addr != "" {
		credentials, e := httpapi.Credentials(os.Getenv("AR_CREDENTIALS_JSON"))
		if e != nil {
			return errors.New("AR_METRICS_LISTEN requires AR_CREDENTIALS_JSON with a metrics-scoped credential")
		}
		metricsCtx, stopMetrics := context.WithCancel(context.WithoutCancel(ctx))
		defer stopMetrics()
		go func() {
			if e := server(metricsCtx, addr, httpapi.MetricsHandler(credentials, instruments.Handler)); e != nil {
				slog.Error("worker metrics listener stopped", "error", e.Error())
			}
		}()
	}
	slog.Info("worker started", "owner", w.Owner, "concurrency", concurrency, "lease", lease.String(), "tenant_filter", store.TenantFilter != "")
	e = w.Run(ctx)
	slog.Info("worker stopped")
	return e
}
func probe(ctx context.Context, args []string) error {
	if len(args) != 1 {
		return errors.New("probe URL")
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	req, e := http.NewRequestWithContext(ctx, "GET", args[0], nil)
	if e != nil {
		return e
	}
	r, e := http.DefaultClient.Do(req)
	if e != nil {
		return errors.New("probe failed")
	}
	r.Body.Close()
	if r.StatusCode != 200 {
		return fmt.Errorf("probe returned HTTP %d", r.StatusCode)
	}
	return nil
}
func testFailures(ctx context.Context, args []string) error {
	flags := flag.NewFlagSet("test-failures", flag.ContinueOnError)
	scenario := flags.String("scenario", "", "run one scenario")
	if e := flags.Parse(args); e != nil {
		return e
	}
	names := lab.Scenarios
	if *scenario != "" {
		names = []string{*scenario}
	}
	database := os.Getenv("AR_TEST_DATABASE_URL")
	if e := migrations.Up(ctx, database); e != nil {
		return errors.New("test database migration failed")
	}
	results := lab.Run(ctx, database, names)
	failed := 0
	for _, r := range results {
		_ = output(r)
		if !r.Passed {
			failed++
		}
	}
	fmt.Fprintf(os.Stderr, "%d/%d fault scenarios passed\n", len(results)-failed, len(results))
	if failed > 0 {
		return errors.New("fault matrix failed")
	}
	return nil
}
