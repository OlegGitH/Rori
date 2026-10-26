package main

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestReadinessHandlerTracksLifecycle(t *testing.T) {
	state := newReadinessState()
	next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })
	handler := readinessHandler(next, state, nil)
	request := httptest.NewRequest(http.MethodGet, "/readyz", nil)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusServiceUnavailable {
		t.Fatalf("starting readiness = %d", response.Code)
	}
	state.set(phaseReady)
	response = httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusOK || response.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("ready response = %d %#v", response.Code, response.Header())
	}
	response = httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	if response.Code != http.StatusNoContent {
		t.Fatalf("delegated response = %d", response.Code)
	}
}

type fakeHTTPServer struct {
	started       chan struct{}
	stopped       chan struct{}
	serveErr      error
	shutdownErr   error
	shutdownBlock bool
	once          sync.Once
}

func newFakeHTTPServer() *fakeHTTPServer {
	return &fakeHTTPServer{started: make(chan struct{}), stopped: make(chan struct{})}
}

func (s *fakeHTTPServer) ListenAndServe() error {
	close(s.started)
	if s.serveErr != nil {
		return s.serveErr
	}
	<-s.stopped
	return http.ErrServerClosed
}

func (s *fakeHTTPServer) Shutdown(ctx context.Context) error {
	if s.shutdownBlock {
		<-ctx.Done()
		s.once.Do(func() { close(s.stopped) })
		return ctx.Err()
	}
	s.once.Do(func() { close(s.stopped) })
	return s.shutdownErr
}

func TestServeAPIStopsDispatcherAndServer(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	server := newFakeHTTPServer()
	state := newReadinessState()
	dispatchStopped := make(chan struct{})
	result := make(chan error, 1)
	go func() {
		result <- serveAPI(ctx, server, func(ctx context.Context) { <-ctx.Done(); close(dispatchStopped) }, state, time.Second)
	}()
	<-server.started
	if state.current() != phaseReady {
		t.Fatalf("phase = %v", state.current())
	}
	cancel()
	if err := <-result; err != nil {
		t.Fatal(err)
	}
	if state.current() != phaseStopped {
		t.Fatalf("phase = %v", state.current())
	}
	select {
	case <-dispatchStopped:
	default:
		t.Fatal("dispatcher did not stop")
	}
}

func TestServeAPIReportsServeAndShutdownFailures(t *testing.T) {
	serveFailure := errors.New("listen failed")
	server := newFakeHTTPServer()
	server.serveErr = serveFailure
	if err := serveAPI(context.Background(), server, func(ctx context.Context) { <-ctx.Done() }, newReadinessState(), time.Second); !errors.Is(err, serveFailure) {
		t.Fatalf("serve error = %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	server = newFakeHTTPServer()
	server.shutdownBlock = true
	result := make(chan error, 1)
	go func() {
		result <- serveAPI(ctx, server, func(ctx context.Context) { <-ctx.Done() }, newReadinessState(), time.Millisecond)
	}()
	<-server.started
	cancel()
	if err := <-result; err == nil || !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("shutdown error = %v", err)
	}
}

type fakeWorker struct {
	startErr error
	started  atomic.Bool
	stopped  chan struct{}
	block    bool
	release  chan struct{}
}

func (w *fakeWorker) Start() error { w.started.Store(true); return w.startErr }
func (w *fakeWorker) Stop() {
	if w.block {
		<-w.release
	}
	close(w.stopped)
}

func TestServeWorkerLifecycle(t *testing.T) {
	state := newReadinessState()
	failed := &fakeWorker{startErr: errors.New("start failed"), stopped: make(chan struct{})}
	if err := serveWorker(context.Background(), failed, state, time.Second); !errors.Is(err, failed.startErr) || state.current() != phaseStopped {
		t.Fatalf("start failure = %v phase=%v", err, state.current())
	}
	canceled, cancelCanceled := context.WithCancel(context.Background())
	cancelCanceled()
	notStarted := &fakeWorker{stopped: make(chan struct{})}
	if err := serveWorker(canceled, notStarted, newReadinessState(), time.Second); err != nil || notStarted.started.Load() {
		t.Fatalf("pre-canceled worker err=%v started=%v", err, notStarted.started.Load())
	}
	ctx, cancel := context.WithCancel(context.Background())
	worker := &fakeWorker{stopped: make(chan struct{})}
	result := make(chan error, 1)
	go func() { result <- serveWorker(ctx, worker, state, time.Second) }()
	for !worker.started.Load() {
		time.Sleep(time.Millisecond)
	}
	cancel()
	if err := <-result; err != nil || state.current() != phaseStopped {
		t.Fatalf("worker result=%v phase=%v", err, state.current())
	}
	select {
	case <-worker.stopped:
	default:
		t.Fatal("worker did not stop")
	}
}

func TestServeWorkerShutdownTimeout(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	worker := &fakeWorker{stopped: make(chan struct{}), block: true, release: make(chan struct{})}
	result := make(chan error, 1)
	go func() { result <- serveWorker(ctx, worker, newReadinessState(), time.Millisecond) }()
	for !worker.started.Load() {
		time.Sleep(time.Millisecond)
	}
	cancel()
	if err := <-result; err == nil || err.Error() != "worker shutdown timed out" {
		t.Fatalf("timeout error = %v", err)
	}
	close(worker.release)
}

func TestReadinessRejectsDependencyFailureAndRecovers(t *testing.T) {
	state := newReadinessState()
	var unavailable atomic.Bool
	unavailable.Store(true)
	calls := 0
	handler := readinessHandler(http.NotFoundHandler(), state, func(ctx context.Context) error {
		calls++
		deadline, ok := ctx.Deadline()
		if !ok || time.Until(deadline) > 2*time.Second {
			t.Error("readiness probe is not bounded")
		}
		if unavailable.Load() {
			return errors.New("private database credential must never be returned")
		}
		return nil
	})
	request := httptest.NewRequest(http.MethodGet, "/readyz", nil)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != 503 || calls != 0 {
		t.Fatal("starting service probed dependencies", response.Code, calls)
	}
	state.set(phaseReady)
	response = httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != 503 || response.Body.String() != `{"status":"dependency unavailable"}` || response.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("dependency outage was reported ready", response.Code, response.Body.String())
	}
	unavailable.Store(false)
	response = httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != 200 {
		t.Fatal("readiness did not recover", response.Code)
	}
	state.set(phaseStopping)
	response = httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != 503 || calls != 2 {
		t.Fatal("stopping service accepted traffic", response.Code, calls)
	}
	response = httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/other", nil))
	if response.Code != 404 || calls != 2 {
		t.Fatal("non-readiness path invoked probe")
	}
}

func TestReadinessPropagatesRequestCancellation(t *testing.T) {
	state := newReadinessState()
	state.set(phaseReady)
	handler := readinessHandler(http.NotFoundHandler(), state, func(ctx context.Context) error { <-ctx.Done(); return ctx.Err() })
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/readyz", nil).WithContext(ctx))
	if response.Code != 503 {
		t.Fatal("canceled readiness returned success", response.Code)
	}
}
