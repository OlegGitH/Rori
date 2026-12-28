package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"sync/atomic"
	"time"
)

type servicePhase int32

const (
	phaseStarting servicePhase = iota
	phaseReady
	phaseStopping
	phaseStopped
)

type readinessState struct{ phase atomic.Int32 }

func newReadinessState() *readinessState {
	state := &readinessState{}
	state.phase.Store(int32(phaseStarting))
	return state
}

func (s *readinessState) set(phase servicePhase) { s.phase.Store(int32(phase)) }
func (s *readinessState) current() servicePhase  { return servicePhase(s.phase.Load()) }

func readinessHandler(next http.Handler, state *readinessState, probe func(context.Context) error) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/readyz" {
			next.ServeHTTP(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		if state.current() != phaseReady {
			w.WriteHeader(http.StatusServiceUnavailable)
			_, _ = w.Write([]byte(`{"status":"not ready"}`))
			return
		}
		if probe != nil {
			ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
			defer cancel()
			if err := probe(ctx); err != nil {
				w.WriteHeader(http.StatusServiceUnavailable)
				_, _ = w.Write([]byte(`{"status":"dependency unavailable"}`))
				return
			}
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"status":"ready"}`))
	})
}

type httpLifecycle interface {
	ListenAndServe() error
	Shutdown(context.Context) error
}

func serveAPI(ctx context.Context, server httpLifecycle, dispatch func(context.Context), state *readinessState, shutdownTimeout time.Duration) error {
	serviceCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	dispatchDone := make(chan struct{})
	go func() {
		defer close(dispatchDone)
		dispatch(serviceCtx)
	}()
	shutdownDone := make(chan error, 1)
	// serviceCtx has ended by the time shutdown starts, so it needs a fresh context.
	go func() { // #nosec G118
		<-serviceCtx.Done()
		state.set(phaseStopping)
		shutdownCtx, stop := context.WithTimeout(context.Background(), shutdownTimeout)
		defer stop()
		shutdownDone <- server.Shutdown(shutdownCtx)
	}()
	state.set(phaseReady)
	serveErr := server.ListenAndServe()
	cancel()
	<-dispatchDone
	shutdownErr := <-shutdownDone
	state.set(phaseStopped)
	if serveErr != nil && !errors.Is(serveErr, http.ErrServerClosed) {
		return serveErr
	}
	if shutdownErr != nil && !errors.Is(shutdownErr, http.ErrServerClosed) {
		return fmt.Errorf("HTTP shutdown: %w", shutdownErr)
	}
	return nil
}

type workerLifecycle interface {
	Start() error
	Stop()
}

func serveWorker(ctx context.Context, instance workerLifecycle, state *readinessState, shutdownTimeout time.Duration) error {
	select {
	case <-ctx.Done():
		state.set(phaseStopped)
		return nil
	default:
	}
	if err := instance.Start(); err != nil {
		state.set(phaseStopped)
		return err
	}
	state.set(phaseReady)
	<-ctx.Done()
	state.set(phaseStopping)
	stopped := make(chan struct{})
	go func() {
		defer close(stopped)
		instance.Stop()
	}()
	select {
	case <-stopped:
		state.set(phaseStopped)
		return nil
	case <-time.After(shutdownTimeout):
		return errors.New("worker shutdown timed out")
	}
}
