package integration

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"syscall"
	"testing"
	"time"
)

// This file owns the build and process lifecycle of the real-binary tests.
// A cold `go build` can take minutes in a fresh container, so the build is
// shared by the whole run, bounded by an explicit budget, and reported as a
// build problem instead of surfacing as a package-wide test timeout.

const (
	// defaultBuildTimeout covers a cold compile in a clean Linux container
	// (about 3m44s was measured) with headroom. Raise it with
	// AR_TEST_BUILD_TIMEOUT, or skip the build with AR_TEST_BINARY.
	defaultBuildTimeout = 6 * time.Minute
	minBuildTimeout     = 10 * time.Second
	maxBuildTimeout     = 30 * time.Minute
	// crashWindow bounds a worker started with --crash-at; it must exit at once.
	crashWindow = 60 * time.Second
)

var errTimedOut = errors.New("timed out")

// runBounded runs cmd to completion within limit and returns its combined
// output. On expiry the whole process group is killed, so compiler and linker
// children cannot outlive the test, and the error wraps errTimedOut.
func runBounded(cmd *exec.Cmd, limit time.Duration) ([]byte, error) {
	var out lockedBuffer
	cmd.Stdout, cmd.Stderr = &out, &out
	// If a grandchild keeps the pipes open after the group is killed, Wait
	// stops waiting for output instead of hanging.
	cmd.WaitDelay = 5 * time.Second
	ownProcessGroup(cmd)
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	timer := time.NewTimer(limit)
	defer timer.Stop()
	select {
	case err := <-done:
		return out.Bytes(), err
	case <-timer.C:
		killGroup(cmd)
		<-done
		return out.Bytes(), fmt.Errorf("%w after %s", errTimedOut, limit)
	}
}

// lockedBuffer is a bytes.Buffer that is safe to read while a process is
// still writing to it, which a failing test does when it prints diagnostics.
type lockedBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (l *lockedBuffer) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.Write(p)
}

func (l *lockedBuffer) Bytes() []byte {
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]byte(nil), l.b.Bytes()...)
}

func (l *lockedBuffer) String() string { return string(l.Bytes()) }

// buildResult is the outcome of compiling the CLI once.
type buildResult struct {
	path string
	took time.Duration
	err  error
}

// buildTimeout reads AR_TEST_BUILD_TIMEOUT. An unusable value falls back to
// the default rather than silently disabling the bound.
func buildTimeout(value string) time.Duration {
	if value == "" {
		return defaultBuildTimeout
	}
	d, err := time.ParseDuration(value)
	if err != nil || d < minBuildTimeout || d > maxBuildTimeout {
		return defaultBuildTimeout
	}
	return d
}

// buildCLI compiles with the command that newCommand returns, within limit,
// and checks that a binary really exists afterwards.
func buildCLI(dir string, limit time.Duration, newCommand func(output string) *exec.Cmd) buildResult {
	started := time.Now()
	bin := filepath.Join(dir, "agentreconcile")
	out, err := runBounded(newCommand(bin), limit)
	took := time.Since(started)
	switch {
	case errors.Is(err, errTimedOut):
		return buildResult{took: took, err: fmt.Errorf("build of the CLI %w; the compile did not finish in time. Raise AR_TEST_BUILD_TIMEOUT, or point AR_TEST_BINARY at a prebuilt binary\n%s", err, out)}
	case err != nil:
		return buildResult{took: took, err: fmt.Errorf("build of the CLI failed: %w\n%s", err, out)}
	}
	if info, statErr := os.Stat(bin); statErr != nil || info.IsDir() {
		return buildResult{took: took, err: fmt.Errorf("build of the CLI reported success but produced no binary at %s", bin)}
	}
	return buildResult{path: bin, took: took}
}

func goBuildCommand(output string) *exec.Cmd {
	cmd := exec.Command("go", "build", "-o", output, "./cmd/agentreconcile")
	cmd.Dir = "../.."
	cmd.Env = append(os.Environ(), "CGO_ENABLED=0")
	return cmd
}

// sharedBuild makes every test in a run reuse one build. The first caller pays
// for it; the others get the same result, including a failure.
type sharedBuild struct {
	once sync.Once
	res  buildResult
}

func (s *sharedBuild) get(build func() buildResult) buildResult {
	s.once.Do(func() { s.res = build() })
	return s.res
}

// resolvePrebuilt validates AR_TEST_BINARY.
func resolvePrebuilt(path string) (string, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	info, err := os.Stat(abs)
	switch {
	case err != nil:
		return "", fmt.Errorf("AR_TEST_BINARY %s: %w", path, err)
	case info.IsDir() || info.Mode()&0o111 == 0:
		return "", fmt.Errorf("AR_TEST_BINARY %s is not an executable file", path)
	}
	return abs, nil
}

var (
	cliBuild    sharedBuild
	cliBuildDir string
	cliDirOnce  sync.Once
)

// TestMain removes the shared build directory once the whole run is over.
func TestMain(m *testing.M) {
	code := m.Run()
	if cliBuildDir != "" {
		_ = os.RemoveAll(cliBuildDir)
	}
	os.Exit(code)
}

// testBinary returns the CLI under test: AR_TEST_BINARY when set, otherwise a
// single build shared by every test in this run.
func testBinary(t *testing.T) string {
	t.Helper()
	if prebuilt := os.Getenv("AR_TEST_BINARY"); prebuilt != "" {
		path, err := resolvePrebuilt(prebuilt)
		if err != nil {
			t.Fatal(err)
		}
		return path
	}
	res := cliBuild.get(func() buildResult {
		dir, err := os.MkdirTemp("", "agentreconcile-itest-")
		if err != nil {
			return buildResult{err: err}
		}
		cliDirOnce.Do(func() { cliBuildDir = dir })
		return buildCLI(dir, buildTimeout(os.Getenv("AR_TEST_BUILD_TIMEOUT")), goBuildCommand)
	})
	if res.err != nil {
		t.Fatal(res.err)
	}
	t.Logf("CLI built in %s and shared by every test in this run", res.took.Round(time.Millisecond))
	return res.path
}

// managedProcess is a long-running child that the test always cleans up, even
// when it fails half way, so no worker or API process outlives the test.
type managedProcess struct {
	cmd    *exec.Cmd
	out    *lockedBuffer
	exited chan struct{}
	err    error
}

func startProcess(t *testing.T, bin string, env []string, args ...string) *managedProcess {
	t.Helper()
	cmd := exec.Command(bin, args...)
	cmd.Env = env
	p := &managedProcess{cmd: cmd, out: &lockedBuffer{}, exited: make(chan struct{})}
	cmd.Stdout, cmd.Stderr = p.out, p.out
	cmd.WaitDelay = 5 * time.Second
	ownProcessGroup(cmd)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	go func() {
		p.err = cmd.Wait()
		close(p.exited)
	}()
	t.Cleanup(p.kill)
	return p
}

// kill ends the process group at once and waits a bounded time for the exit.
func (p *managedProcess) kill() {
	select {
	case <-p.exited:
		return
	default:
	}
	killGroup(p.cmd)
	select {
	case <-p.exited:
	case <-time.After(15 * time.Second):
	}
}

// stop asks for a graceful shutdown and kills the group if it does not finish
// within grace. A forced kill is reported as an error.
func (p *managedProcess) stop(grace time.Duration) error {
	select {
	case <-p.exited:
		return p.err
	default:
	}
	if err := p.cmd.Process.Signal(syscall.SIGTERM); err != nil {
		p.kill()
		return fmt.Errorf("could not signal the process: %w", err)
	}
	select {
	case <-p.exited:
		return p.err
	case <-time.After(grace):
		p.kill()
		return fmt.Errorf("did not stop within %s and was killed", grace)
	}
}
