package science

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

const EmpiricalSuite = "process-checkpoint-v1"
const EmpiricalLimitations = "Measured local child-process termination and restart, using a toy file effect and atomic rename. This does not measure LLM quality, production Temporal recovery, database crash recovery, machine/power loss, concurrent filesystem writers or real external transactions. Four deliberately selected cases are not independent random samples. No statistical confidence or generalization is claimed."

type EmpiricalResult struct {
	BinarySHA256 string    `json:"binary_sha256"`
	Suite        string    `json:"suite"`
	Environment  string    `json:"environment"`
	StartedAt    time.Time `json:"started_at"`
	CompletedAt  time.Time `json:"completed_at"`
	Trials       []Trial   `json:"trials"`
	Hash         string    `json:"hash"`
	Limitations  string    `json:"limitations"`
}
type processState struct {
	Effects int  `json:"effects"`
	Applied bool `json:"applied"`
}

func readProcessState(dir string) (processState, error) {
	var state processState
	raw, e := os.ReadFile(filepath.Join(dir, "state.json"))
	if errors.Is(e, os.ErrNotExist) {
		return state, nil
	}
	if e != nil {
		return state, e
	}
	e = json.Unmarshal(raw, &state)
	return state, e
}

// EmpiricalWorker only mutates its parent's private temporary directory. The
// acknowledged boundary lets the parent kill exactly its own child, not a host service.
func EmpiricalWorker(dir, condition, cut string) error {
	if (condition != "volatile" && condition != "atomic_checkpoint") || (cut != "before_commit" && cut != "after_commit" && cut != "finish") {
		return errors.New("invalid experiment condition")
	}
	if cut == "before_commit" {
		fmt.Println("boundary:before_commit")
		_, e := io.Copy(io.Discard, os.Stdin)
		return e
	}
	state, e := readProcessState(dir)
	if e != nil {
		return e
	}
	if condition != "atomic_checkpoint" || !state.Applied {
		state.Effects++
		state.Applied = condition == "atomic_checkpoint"
		raw, _ := json.Marshal(state)
		f, e := os.CreateTemp(dir, ".checkpoint-")
		if e != nil {
			return e
		}
		name := f.Name()
		defer os.Remove(name)
		if _, e = f.Write(raw); e == nil {
			e = f.Sync()
		}
		closeErr := f.Close()
		if e != nil {
			return e
		}
		if closeErr != nil {
			return closeErr
		}
		if e = os.Rename(name, filepath.Join(dir, "state.json")); e != nil {
			return e
		}
	}
	if cut == "after_commit" {
		fmt.Println("boundary:after_commit")
		_, e = io.Copy(io.Discard, os.Stdin)
		return e
	}
	fmt.Println("completed")
	return nil
}
func RunEmpirical(ctx context.Context, binary string) (EmpiricalResult, error) {
	return runEmpirical(ctx, binary, nil)
}
func RunEmpiricalIn(ctx context.Context, binary, root string) (EmpiricalResult, error) {
	return runEmpiricalIn(ctx, binary, nil, root)
}
func runEmpirical(ctx context.Context, binary string, prefix []string) (EmpiricalResult, error) {
	return runEmpiricalIn(ctx, binary, prefix, "")
}
func runEmpiricalIn(ctx context.Context, binary string, prefix []string, root string) (EmpiricalResult, error) {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	f, e := os.Open(binary)
	if e != nil {
		return EmpiricalResult{}, e
	}
	digest := sha256.New()
	_, e = io.Copy(digest, f)
	f.Close()
	if e != nil {
		return EmpiricalResult{}, e
	}
	out := EmpiricalResult{BinarySHA256: hex.EncodeToString(digest.Sum(nil)), Suite: EmpiricalSuite, Environment: runtime.GOOS + "/" + runtime.GOARCH + "; " + runtime.Version() + "; " + EmpiricalSuite, StartedAt: time.Now().UTC(), Trials: []Trial{}, Limitations: EmpiricalLimitations}
	for _, condition := range []string{"volatile", "atomic_checkpoint"} {
		for _, cut := range []string{"before_commit", "after_commit"} {
			dir, e := os.MkdirTemp(root, "rori-science-process-")
			if e != nil {
				return out, e
			}
			trial, e := measureProcessTrial(ctx, binary, prefix, dir, condition, cut)
			os.RemoveAll(dir)
			if e != nil {
				return out, e
			}
			out.Trials = append(out.Trials, trial)
		}
	}
	out.CompletedAt = time.Now().UTC()
	out.Hash = EmpiricalHash(out)
	return out, nil
}
func EmpiricalHash(out EmpiricalResult) string { out.Hash = ""; return Hash(out) }
func measureProcessTrial(ctx context.Context, binary string, prefix []string, dir, condition, cut string) (Trial, error) {
	start := time.Now()
	args := append(append([]string{}, prefix...), "worker", dir, condition, cut)
	child := exec.CommandContext(ctx, binary, args...)
	child.Env = []string{}
	stdout, e := child.StdoutPipe()
	if e != nil {
		return Trial{}, e
	}
	stdin, e := child.StdinPipe()
	if e != nil {
		return Trial{}, e
	}
	defer stdin.Close()
	if e = child.Start(); e != nil {
		return Trial{}, e
	}
	pid := child.Process.Pid
	// CommandContext guarantees a canceled experiment kills this child. Workers
	// never create descendants, so there are no untracked subprocesses to escape.
	boundary, e := bufio.NewReader(stdout).ReadString('\n')
	if e != nil || strings.TrimSpace(boundary) != "boundary:"+cut {
		child.Process.Kill()
		child.Wait()
		return Trial{}, errors.New("worker did not reach the requested crash boundary")
	}
	if e = child.Process.Kill(); e != nil {
		child.Wait()
		return Trial{}, e
	}
	crash := child.Wait()
	if crash == nil {
		return Trial{}, errors.New("worker was not terminated")
	}
	before, e := readProcessState(dir)
	if e != nil {
		return Trial{}, e
	}
	restart := exec.CommandContext(ctx, binary, append(append([]string{}, prefix...), "worker", dir, condition, "finish")...)
	restart.Env = []string{}
	if e = restart.Run(); e != nil {
		return Trial{}, errors.New("checkpoint recovery failed")
	}
	after, e := readProcessState(dir)
	if e != nil {
		return Trial{}, e
	}
	latency := float64(time.Since(start).Microseconds()) / 1000
	outcome := "exactly_one_local_effect"
	if after.Effects != 1 {
		outcome = "duplicate_local_effect"
	}
	return Trial{TrialID: condition + "-" + cut, AgentID: "local-process-worker", Model: "none", ModelVersion: "none", PromptVersion: "none", EnvironmentVersion: EmpiricalSuite, Condition: condition, Scenario: cut, Decision: "terminate_owned_child_then_restart", Input: map[string]any{"terminated_pid": pid, "restart_pid": restart.Process.Pid, "boundary": cut}, Output: map[string]any{"observed_effects": after.Effects}, StateBefore: map[string]any{"effects": before.Effects, "checkpoint": before.Applied}, StateAfter: map[string]any{"effects": after.Effects, "checkpoint": after.Applied}, LatencyMS: &latency, TokenCount: 0, ToolCall: "owned_child_process", ToolResult: "OS termination observed; restart exited successfully", Outcome: outcome, Steps: []string{"Create private experiment directory", "Start child and observe the requested boundary", "Kill owned child and wait for its exit", "Restart a fresh child from saved state", "Read effect count and checkpoint"}}, nil
}
