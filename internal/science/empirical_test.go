package science

import (
	"context"
	"os"
	"testing"
)

func TestEmpiricalWorkerHelper(t *testing.T) {
	for i, arg := range os.Args {
		if arg == "--" && len(os.Args) == i+5 && os.Args[i+1] == "worker" {
			if e := EmpiricalWorker(os.Args[i+2], os.Args[i+3], os.Args[i+4]); e != nil {
				os.Exit(1)
			}
			os.Exit(0)
		}
	}
}
func TestEmpiricalActualKillRestartAndHash(t *testing.T) {
	binary, e := os.Executable()
	if e != nil {
		t.Fatal(e)
	}
	out, e := runEmpirical(t.Context(), binary, []string{"-test.run=TestEmpiricalWorkerHelper", "--"})
	if e != nil {
		t.Fatal(e)
	}
	if len(out.Trials) != 4 || out.Hash != EmpiricalHash(out) {
		t.Fatal("incomplete measured artifact")
	}
	for _, trial := range out.Trials {
		effects := trial.Output["observed_effects"].(int)
		expected := 1
		if trial.Condition == "volatile" && trial.Scenario == "after_commit" {
			expected = 2
		}
		if effects != expected || trial.LatencyMS == nil || *trial.LatencyMS <= 0 {
			t.Fatal("measurement", trial)
		}
		if trial.Input["terminated_pid"] == trial.Input["restart_pid"] {
			t.Fatal("process was not replaced")
		}
	}
	out.Trials[0].Outcome = "changed"
	if out.Hash == EmpiricalHash(out) {
		t.Fatal("integrity failed")
	}
}
func TestEmpiricalCancellationAndInvalidCondition(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	binary, _ := os.Executable()
	if _, e := RunEmpirical(ctx, binary); e == nil {
		t.Fatal("cancellation ignored")
	}
	if EmpiricalWorker(t.TempDir(), "arbitrary", "finish") == nil {
		t.Fatal("arbitrary condition accepted")
	}
}
