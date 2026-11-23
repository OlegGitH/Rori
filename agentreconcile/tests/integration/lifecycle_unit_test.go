package integration

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"
)

// These tests need no database, network or compiler. The test binary runs
// itself as a controllable fake child (see TestHelperProcess), so the build and
// process lifecycle is checked in milliseconds.

func helperCommand(mode string, env ...string) *exec.Cmd {
	cmd := exec.Command(os.Args[0], "-test.run=^TestHelperProcess$")
	cmd.Env = append(append(os.Environ(), "AR_HELPER_MODE="+mode), env...)
	return cmd
}

// TestHelperProcess is the fake child. It does nothing in a normal test run.
func TestHelperProcess(t *testing.T) {
	mode := os.Getenv("AR_HELPER_MODE")
	if mode == "" {
		return
	}
	switch mode {
	case "ok":
		fmt.Print("compiled")
		os.Exit(0)
	case "fail":
		fmt.Fprint(os.Stderr, "boom: undefined: x")
		os.Exit(3)
	case "write":
		if err := os.WriteFile(os.Getenv("AR_HELPER_OUT"), []byte("binary"), 0o755); err != nil {
			os.Exit(4)
		}
		os.Exit(0)
	case "hang":
		time.Sleep(time.Hour)
	case "hang-with-child":
		child := helperCommand("hang")
		if err := child.Start(); err != nil {
			os.Exit(5)
		}
		_ = os.WriteFile(os.Getenv("AR_HELPER_PID"), []byte(strconv.Itoa(child.Process.Pid)), 0o600)
		time.Sleep(time.Hour)
	case "graceful":
		stop := make(chan os.Signal, 1)
		signal.Notify(stop, syscall.SIGTERM)
		fmt.Println("ready")
		<-stop
		os.Exit(0)
	case "ignore-term":
		signal.Ignore(syscall.SIGTERM)
		fmt.Println("ready")
		time.Sleep(time.Hour)
	}
}

func TestRunBoundedReturnsOutputAndExitStatus(t *testing.T) {
	out, err := runBounded(helperCommand("ok"), 30*time.Second)
	if err != nil || string(out) != "compiled" {
		t.Fatalf("success: %q %v", out, err)
	}
	out, err = runBounded(helperCommand("fail"), 30*time.Second)
	var exit *exec.ExitError
	if !errors.As(err, &exit) || exit.ExitCode() != 3 || !strings.Contains(string(out), "undefined: x") {
		t.Fatalf("failure should keep the exit code and output: %q %v", out, err)
	}
	if errors.Is(err, errTimedOut) {
		t.Fatal("a failing command must not be reported as a timeout")
	}
}

func TestRunBoundedStopsAHungCommandPromptly(t *testing.T) {
	started := time.Now()
	_, err := runBounded(helperCommand("hang"), 400*time.Millisecond)
	if !errors.Is(err, errTimedOut) {
		t.Fatalf("want a timeout, got %v", err)
	}
	if elapsed := time.Since(started); elapsed > 15*time.Second {
		t.Fatalf("the hung command was not stopped promptly: %s", elapsed)
	}
}

func TestBuildCLIReportsFailureTimeoutAndMissingBinary(t *testing.T) {
	dir := t.TempDir()

	res := buildCLI(dir, 30*time.Second, func(string) *exec.Cmd { return helperCommand("fail") })
	if res.err == nil || res.path != "" || !strings.Contains(res.err.Error(), "failed") || !strings.Contains(res.err.Error(), "undefined: x") {
		t.Fatalf("a failed compile must say so and include the compiler output: %+v", res)
	}

	res = buildCLI(dir, 400*time.Millisecond, func(string) *exec.Cmd { return helperCommand("hang") })
	if !errors.Is(res.err, errTimedOut) || !strings.Contains(res.err.Error(), "AR_TEST_BUILD_TIMEOUT") || !strings.Contains(res.err.Error(), "AR_TEST_BINARY") {
		t.Fatalf("a slow compile must be a build timeout that names both remedies: %v", res.err)
	}

	res = buildCLI(dir, 30*time.Second, func(string) *exec.Cmd { return helperCommand("ok") })
	if res.err == nil || !strings.Contains(res.err.Error(), "produced no binary") {
		t.Fatalf("success without a binary must be an error: %+v", res)
	}

	res = buildCLI(dir, 30*time.Second, func(out string) *exec.Cmd { return helperCommand("write", "AR_HELPER_OUT="+out) })
	if res.err != nil || res.path != filepath.Join(dir, "agentreconcile") || res.took <= 0 {
		t.Fatalf("a good build returns the binary path and its duration: %+v", res)
	}
}

func TestBuildTimeoutOverrideIsBounded(t *testing.T) {
	for value, want := range map[string]time.Duration{
		"":          defaultBuildTimeout,
		"90s":       90 * time.Second,
		"12m":       12 * time.Minute,
		"banana":    defaultBuildTimeout,
		"0s":        defaultBuildTimeout,
		"-5m":       defaultBuildTimeout,
		"1s":        defaultBuildTimeout,
		"999h":      defaultBuildTimeout,
		"30m":       30 * time.Minute,
		"31m":       defaultBuildTimeout,
		"10s":       10 * time.Second,
		"9s":        defaultBuildTimeout,
		"1h30m":     defaultBuildTimeout,
		"6m0s":      6 * time.Minute,
		"  7m":      defaultBuildTimeout,
		"7m  ":      defaultBuildTimeout,
		"7minutes":  defaultBuildTimeout,
		"1e3s":      defaultBuildTimeout,
		"0":         defaultBuildTimeout,
		"100000000": defaultBuildTimeout,
	} {
		if got := buildTimeout(value); got != want {
			t.Errorf("%q: got %s, want %s", value, got, want)
		}
	}
}

func TestSharedBuildRunsOnceForConcurrentTests(t *testing.T) {
	var calls int32
	var shared sharedBuild
	build := func() buildResult {
		atomic.AddInt32(&calls, 1)
		time.Sleep(50 * time.Millisecond)
		return buildResult{path: "/bin/cli", err: errors.New("one failure for everyone")}
	}
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if res := shared.get(build); res.path != "/bin/cli" || res.err == nil {
				t.Errorf("every caller must see the same result: %+v", res)
			}
		}()
	}
	wg.Wait()
	if calls != 1 {
		t.Fatalf("the build ran %d times; it must run once per test run", calls)
	}
}

func TestResolvePrebuiltAcceptsOnlyExecutableFiles(t *testing.T) {
	dir := t.TempDir()
	good := filepath.Join(dir, "cli")
	plain := filepath.Join(dir, "data")
	if err := os.WriteFile(good, []byte("x"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(plain, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got, err := resolvePrebuilt(good); err != nil || got != good {
		t.Fatalf("executable file: %q %v", got, err)
	}
	for name, path := range map[string]string{"missing": filepath.Join(dir, "none"), "directory": dir, "not executable": plain} {
		if _, err := resolvePrebuilt(path); err == nil || !strings.Contains(err.Error(), "AR_TEST_BINARY") {
			t.Errorf("%s should be refused with a message naming AR_TEST_BINARY: %v", name, err)
		}
	}
}

func TestManagedProcessStopsGracefullyAndEscalates(t *testing.T) {
	graceful := startProcessFromCommand(t, helperCommand("graceful"))
	waitReady(t, graceful)
	if err := graceful.stop(10 * time.Second); err != nil {
		t.Fatalf("a process that handles SIGTERM should stop cleanly: %v", err)
	}

	stubborn := startProcessFromCommand(t, helperCommand("ignore-term"))
	waitReady(t, stubborn)
	started := time.Now()
	err := stubborn.stop(300 * time.Millisecond)
	if err == nil || !strings.Contains(err.Error(), "killed") {
		t.Fatalf("a process that ignores SIGTERM must be killed and reported: %v", err)
	}
	if time.Since(started) > 15*time.Second {
		t.Fatal("escalation to a kill took too long")
	}
	select {
	case <-stubborn.exited:
	default:
		t.Fatal("the stubborn process is still running")
	}
}

// startProcessFromCommand is startProcess for a prepared command.
func startProcessFromCommand(t *testing.T, cmd *exec.Cmd) *managedProcess {
	t.Helper()
	return startProcess(t, cmd.Path, cmd.Env, cmd.Args[1:]...)
}

// waitReady waits until the fake child has installed its signal handling, so a
// test never signals it before it is listening.
func waitReady(t *testing.T, p *managedProcess) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for !strings.Contains(p.out.String(), "ready") {
		if time.Now().After(deadline) {
			t.Fatal("the fake child never became ready")
		}
		time.Sleep(10 * time.Millisecond)
	}
}
