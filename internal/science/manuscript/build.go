package manuscript

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"paro/internal/science"
)

// Builder compiles main.tex with latexmk (TeX Live, MacTeX) or tectonic.
type Builder struct {
	Kind    string `json:"kind"`
	Path    string `json:"-"`
	Offline bool   `json:"offline"`
	Cache   string `json:"-"`
}

// FindBuilder reads RORI_SCIENCE_LATEX: "off", an absolute path to latexmk
// or tectonic, or empty to look for either on PATH and in the usual places.
func FindBuilder(getenv func(string) string, look func(string) (string, error)) (Builder, bool) {
	setting := strings.TrimSpace(getenv("RORI_SCIENCE_LATEX"))
	if strings.EqualFold(setting, "off") || !science.ProcessContainmentSupported {
		return Builder{}, false
	}
	candidates := []string{}
	if setting != "" {
		if !filepath.IsAbs(setting) {
			return Builder{}, false
		}
		candidates = append(candidates, setting)
	} else {
		for _, name := range []string{"latexmk", "tectonic"} {
			if path, err := look(name); err == nil && filepath.IsAbs(path) {
				candidates = append(candidates, path)
			}
		}
		candidates = append(candidates, "/Library/TeX/texbin/latexmk", "/opt/homebrew/bin/tectonic", "/usr/local/bin/tectonic")
	}
	for _, path := range candidates {
		info, err := os.Stat(path)
		if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0o111 == 0 {
			continue
		}
		kind := filepath.Base(path)
		if kind != "latexmk" && kind != "tectonic" {
			continue
		}
		cache := getenv("RORI_SCIENCE_TECTONIC_CACHE")
		if cache == "" {
			if dir, err := os.UserCacheDir(); err == nil {
				cache = filepath.Join(dir, "rori-tectonic")
			}
		}
		offline, _ := strconv.ParseBool(getenv("RORI_SCIENCE_LATEX_OFFLINE"))
		return Builder{Kind: kind, Path: path, Offline: offline, Cache: cache}, true
	}
	return Builder{}, false
}

// BuildResult is what a build leaves behind. Log holds the tail of the TeX
// log so the author can find the failing line.
type BuildResult struct {
	PDF      []byte
	Log      string
	Duration time.Duration
}

var ErrBuildFailed = errors.New("LaTeX build failed")

const (
	maxPDFBytes = 50 << 20
	maxLogBytes = 24 << 10
)

// tail keeps the last n bytes written to it.
type tail struct {
	n   int
	buf []byte
}

func (t *tail) Write(p []byte) (int, error) {
	t.buf = append(t.buf, p...)
	if len(t.buf) > t.n {
		t.buf = append([]byte(nil), t.buf[len(t.buf)-t.n:]...)
	}
	return len(p), nil
}

// Build compiles main.tex in a fresh folder that holds only files. TeX runs
// with shell escape off and paranoid file access (no absolute paths, no
// parent folders, no hidden files), a clean environment, and in its own
// process group so the deadline stops it and every child.
// SOURCE_DATE_EPOCH makes the PDF reproducible for the same inputs.
func (b Builder) Build(ctx context.Context, files []File, engine string, epoch time.Time) (BuildResult, error) {
	started := time.Now()
	result := BuildResult{}
	dir, err := os.MkdirTemp("", "rori-science-tex-")
	if err != nil {
		return result, err
	}
	defer os.RemoveAll(dir)
	src, home := filepath.Join(dir, "src"), filepath.Join(dir, "home")
	for _, d := range []string{src, home} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			return result, err
		}
	}
	for _, f := range files {
		if f.Path != "main.tex" && f.Path != "references.bib" && !ValidPath(f.Path) {
			return result, fmt.Errorf("refusing build file %q", f.Path)
		}
		full := filepath.Join(src, filepath.FromSlash(f.Path))
		if err := os.MkdirAll(filepath.Dir(full), 0o700); err != nil {
			return result, err
		}
		if err := os.WriteFile(full, f.Data, 0o600); err != nil {
			return result, err
		}
	}
	var args []string
	switch b.Kind {
	case "latexmk":
		mode := "-pdf"
		if engine == "xelatex" {
			mode = "-pdfxe"
		}
		args = []string{"-norc", mode, "-interaction=nonstopmode", "-halt-on-error", "-file-line-error", "main.tex"}
	case "tectonic":
		args = []string{"--untrusted", "--keep-logs", "--chatter", "minimal"}
		if b.Offline {
			args = append(args, "--only-cached")
		}
		args = append(args, "main.tex")
	default:
		return result, errors.New("no LaTeX builder is configured")
	}
	cmd := exec.CommandContext(ctx, b.Path, args...)
	cmd.Dir = src
	science.ContainProcess(cmd)
	cmd.WaitDelay = time.Second
	paths := []string{filepath.Dir(b.Path), "/Library/TeX/texbin", "/usr/local/bin", "/opt/homebrew/bin", "/usr/bin", "/bin"}
	cmd.Env = []string{
		"PATH=" + strings.Join(paths, string(os.PathListSeparator)),
		"HOME=" + home, "TMPDIR=" + home, "LANG=en_US.UTF-8",
		"TEXMFHOME=" + filepath.Join(home, "texmf"), "TEXMFVAR=" + filepath.Join(home, "texmf-var"), "TEXMFCONFIG=" + filepath.Join(home, "texmf-config"),
		"openin_any=p", "openout_any=p", "shell_escape=f", "parse_first_line=f",
		"SOURCE_DATE_EPOCH=" + strconv.FormatInt(epoch.Unix(), 10), "FORCE_SOURCE_DATE=1",
	}
	if b.Kind == "tectonic" && b.Cache != "" {
		cmd.Env = append(cmd.Env, "TECTONIC_CACHE_DIR="+b.Cache)
	}
	output := &tail{n: maxLogBytes}
	cmd.Stdout, cmd.Stderr = output, output
	runErr := cmd.Run()
	result.Duration = time.Since(started)
	result.Log = string(output.buf)
	if log, err := readTail(filepath.Join(src, "main.log"), maxLogBytes); err == nil && log != "" {
		result.Log = log
	}
	if ctx.Err() != nil {
		return result, fmt.Errorf("%w: the build took longer than allowed", ErrBuildFailed)
	}
	info, statErr := os.Stat(filepath.Join(src, "main.pdf"))
	if runErr != nil || statErr != nil {
		return result, fmt.Errorf("%w: see the log for the first error", ErrBuildFailed)
	}
	if info.Size() > maxPDFBytes {
		return result, fmt.Errorf("%w: the PDF is larger than 50 MiB", ErrBuildFailed)
	}
	result.PDF, err = os.ReadFile(filepath.Join(src, "main.pdf"))
	return result, err
}

func readTail(path string, n int64) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return "", err
	}
	start := max(0, info.Size()-n)
	buf := make([]byte, info.Size()-start)
	if _, err = f.ReadAt(buf, start); err != nil {
		return "", err
	}
	return string(buf), nil
}
