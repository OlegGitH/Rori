package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"os/exec"
	"paro/internal/science"
	"paro/internal/state"
	"path/filepath"
	"time"
)

func scienceRunnerPath() string {
	binary, e := os.Executable()
	if e != nil {
		return ""
	}
	return filepath.Join(filepath.Dir(binary), "science-runner")
}
func scienceRunnerAvailable() bool {
	info, e := os.Stat(scienceRunnerPath())
	return science.ProcessContainmentSupported && e == nil && info.Mode().IsRegular() && info.Mode().Perm()&0111 != 0
}

type boundedScienceOutput struct{ bytes.Buffer }

func (b *boundedScienceOutput) Write(p []byte) (int, error) {
	if b.Len()+len(p) > 64000 {
		return 0, errors.New("measurement output too large")
	}
	return b.Buffer.Write(p)
}

var scienceMeasurementSlots = make(chan struct{}, 2)

func acquireScienceMeasurement() (func(), bool) {
	select {
	case scienceMeasurementSlots <- struct{}{}:
		return func() { <-scienceMeasurementSlots }, true
	default:
		return nil, false
	}
}
func (s *Server) scienceMeasured(w http.ResponseWriter, r *http.Request) {
	if !scienceRunnerAvailable() {
		write(w, 503, map[string]string{"error": "Install the versioned science-runner beside jarvisd before measuring."})
		return
	}
	var in state.ScienceFixtureInput
	if e := decode(w, r, &in); e != nil {
		s.respond(w, r, nil, e, 0)
		return
	}
	release, ok := acquireScienceMeasurement()
	if !ok {
		w.Header().Set("Retry-After", "5")
		write(w, 429, map[string]string{"error": "Two measurements are already running. Retry the same operation shortly."})
		return
	}
	defer release()
	in.Key = r.Header.Get("Idempotency-Key")
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	out, e := s.Store.RunScienceMeasurement(ctx, r.PathValue("id"), r.PathValue("record"), in, func(ctx context.Context) (science.EmpiricalResult, error) {
		workspace, e := os.MkdirTemp("", "rori-science-measurement-")
		if e != nil {
			return science.EmpiricalResult{}, e
		}
		defer os.RemoveAll(workspace)
		command := exec.CommandContext(ctx, scienceRunnerPath(), "measure", workspace)
		science.ContainProcess(command)
		command.Env = []string{}
		command.WaitDelay = time.Second
		var b boundedScienceOutput
		command.Stdout = &b
		command.Stderr = nil
		if e := command.Run(); e != nil {
			return science.EmpiricalResult{}, errors.New("measured process experiment failed; no result committed")
		}
		var result science.EmpiricalResult
		if e := json.Unmarshal(b.Bytes(), &result); e != nil {
			return result, errors.New("invalid measurement artifact")
		}
		return result, nil
	})
	s.respond(w, r, out, e, 201)
}
func (s *Server) scienceMeasuredIntegrity(w http.ResponseWriter, r *http.Request) {
	out, e := s.Store.VerifyScienceMeasurement(r.Context(), r.PathValue("id"), r.PathValue("record"))
	s.respond(w, r, out, e, 200)
}
