package device

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
)

// AllowCommands turns configured executables into the executor's allowlist.
// An entry is either a bare name ("git"), resolved through the trusted PATH for
// every job, or an absolute path ("/opt/tools/lint"), which permits exactly that
// file. Anything else is refused: its meaning would depend on the working
// directory, which jobs can write to. The valid entries are returned together
// with the error so a running device keeps the commands it can enforce.
func AllowCommands(values []string) (map[string]bool, error) {
	allowed := make(map[string]bool, len(values))
	var problems []error
	for _, value := range values {
		value = strings.TrimSpace(value)
		switch {
		case value == "":
		case filepath.IsAbs(value):
			allowed[commandKey(filepath.Clean(value))] = true
		case bareCommand(value):
			allowed[commandKey(value)] = true
		default:
			problems = append(problems, fmt.Errorf("allowed command %q is a relative path; use a bare name such as %q or an absolute path", value, filepath.Base(value)))
		}
	}
	return allowed, errors.Join(problems...)
}

// commandKey folds case where the file system does.
func commandKey(value string) string {
	if runtime.GOOS == "windows" {
		return strings.ToLower(value)
	}
	return value
}

func bareCommand(value string) bool {
	if value == "" || value == "." || value == ".." || strings.ContainsRune(value, '/') || strings.ContainsRune(value, filepath.Separator) {
		return false
	}
	// "C:git" is relative to the current directory of drive C, and
	// "git:stream" names an alternate data stream.
	return runtime.GOOS != "windows" || !strings.ContainsRune(value, ':')
}

// executable resolves argv[0] to the one file the allowlist permits.
func (e *Executor) executable(requested, searchPath string) (string, error) {
	if filepath.IsAbs(requested) {
		if requested != filepath.Clean(requested) || !e.AllowedCommands[commandKey(requested)] {
			return "", fmt.Errorf("command path %q is not in the device allowlist; a path must be allowed exactly as written", requested)
		}
		return e.trustedExecutable(requested)
	}
	if !bareCommand(requested) {
		return "", fmt.Errorf("command %q is a relative path; use an allowed name or an allowed absolute path", requested)
	}
	if e.AllowedCommands[commandKey(requested)] {
		for _, directory := range filepath.SplitList(searchPath) {
			if found, err := exec.LookPath(filepath.Join(directory, requested)); err == nil {
				return e.trustedExecutable(found)
			}
		}
		return "", fmt.Errorf("command %q was not found in the device PATH; relative entries and entries inside the workspace are ignored", requested)
	}
	// An allowed absolute path may be requested by its name, which then means
	// that file and never another program with the same name in PATH.
	var matches []string
	for allowed := range e.AllowedCommands {
		if filepath.IsAbs(allowed) && filepath.Base(allowed) == commandKey(requested) {
			matches = append(matches, allowed)
		}
	}
	switch len(matches) {
	case 0:
		return "", fmt.Errorf("command %q is not in the device allowlist", requested)
	case 1:
		return e.trustedExecutable(matches[0])
	default:
		sort.Strings(matches)
		return "", fmt.Errorf("command %q is ambiguous; request one of %s", requested, strings.Join(matches, ", "))
	}
}

// trustedExecutable refuses files a job could have written: anything located
// in the workspace, directly or through a link.
func (e *Executor) trustedExecutable(path string) (string, error) {
	found, err := exec.LookPath(path)
	if err != nil {
		return "", fmt.Errorf("allowed command %q cannot be executed: %w", path, err)
	}
	resolved, err := filepath.EvalSymlinks(found)
	if err != nil {
		return "", fmt.Errorf("allowed command %q cannot be resolved: %w", path, err)
	}
	for _, candidate := range []string{found, resolved} {
		inside, err := e.insideWorkspace(candidate)
		if err != nil {
			return "", err
		}
		if inside {
			return "", fmt.Errorf("command %q is inside the device workspace, where jobs can replace it", path)
		}
	}
	return found, nil
}

// insideWorkspace compares directories by identity, so links, bind mounts and
// case-insensitive file systems cannot disguise the workspace.
func (e *Executor) insideWorkspace(path string) (bool, error) {
	root, err := os.Stat(e.Workspace)
	if err != nil {
		return false, fmt.Errorf("workspace unavailable: %w", err)
	}
	for directory := path; ; directory = filepath.Dir(directory) {
		if info, err := os.Stat(directory); err == nil && os.SameFile(info, root) {
			return true, nil
		}
		if directory == filepath.Dir(directory) {
			return false, nil
		}
	}
}

// trustedPath drops the PATH entries a job could influence: relative and empty
// entries, which follow the working directory, and anything in the workspace.
func (e *Executor) trustedPath(value string) string {
	var entries []string
	for _, entry := range filepath.SplitList(value) {
		if !filepath.IsAbs(entry) || strings.ContainsRune(entry, os.PathListSeparator) {
			continue // a quoted separator would split into new entries
		}
		candidates := []string{entry}
		if resolved, err := filepath.EvalSymlinks(entry); err == nil {
			candidates = append(candidates, resolved)
		}
		trusted := true
		for _, candidate := range candidates {
			if inside, err := e.insideWorkspace(candidate); err != nil || inside {
				trusted = false
			}
		}
		if trusted {
			entries = append(entries, entry)
		}
	}
	return strings.Join(entries, string(os.PathListSeparator))
}

// checkBatchArguments covers a Windows peculiarity: cmd.exe parses the
// arguments of .bat and .cmd files again, so shell syntax in an argument would
// start another program.
func checkBatchArguments(executable string, arguments []string) error {
	extension := strings.ToLower(filepath.Ext(executable))
	if runtime.GOOS != "windows" || (extension != ".bat" && extension != ".cmd") {
		return nil
	}
	for _, argument := range arguments {
		if strings.ContainsAny(argument, "\"%!^&|<>()\r\n") {
			return errors.New("arguments of a batch file must not contain shell syntax")
		}
	}
	return nil
}
