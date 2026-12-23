package connector

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	rp "github.com/OlegGitH/Rori/internal/runtimeprotocol"
)

const Version = "0.2.22"

func NewID() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b[:])
}
func Digest(value string) string {
	sum := sha256.Sum256([]byte(value))
	return hex.EncodeToString(sum[:])
}

type Config struct {
	ID           string `json:"id"`
	Server       string `json:"server"`
	Runtime      string `json:"runtime"`
	AccountRef   string `json:"account_ref"`
	Workspace    string `json:"workspace"`
	TokenFile    string `json:"token_file"`
	StateDir     string `json:"state_dir"`
	Mode         string `json:"mode"`
	Model        string `json:"model,omitempty"`
	Hours        int    `json:"hours"`
	MaxTasks     int    `json:"max_tasks"`
	MaxChunks    int    `json:"max_chunks"`
	ChunkMinutes int    `json:"chunk_minutes"`
	Resume       bool   `json:"resume"`
}

func (c Config) Validate() error {
	if err := ValidateOrigin(c.Server); err != nil {
		return err
	}
	test := rp.Registration{ID: c.ID, Runtime: c.Runtime, AccountRef: c.AccountRef, WorkspaceRef: Digest(c.Workspace), RequestedMode: c.Mode, Hours: c.Hours, MaxTasks: c.MaxTasks, MaxChunks: c.MaxChunks, ChunkMinutes: c.ChunkMinutes, Instance: "validation", AuthState: "ready"}
	if err := test.Validate(); err != nil {
		return err
	}
	if len(c.Model) > 128 || strings.ContainsAny(c.Model, "\x00\r\n") {
		return errors.New("invalid model name")
	}
	for _, path := range []string{c.Workspace, c.TokenFile, c.StateDir} {
		if !filepath.IsAbs(path) {
			return errors.New("workspace, token file and state directory must be absolute paths")
		}
	}
	stat, err := os.Stat(c.Workspace)
	if err != nil || !stat.IsDir() {
		return errors.New("workspace must be an existing local directory")
	}
	workspace, err := filepath.EvalSymlinks(c.Workspace)
	if err != nil {
		return errors.New("workspace path cannot be resolved safely")
	}
	for _, private := range []string{c.TokenFile, c.StateDir} {
		resolved, err := resolvePrivatePath(private)
		if err != nil {
			return errors.New("token or state path cannot be resolved safely")
		}
		if pathWithin(c.Workspace, private) || pathWithin(workspace, resolved) {
			return errors.New("token file and supervisor state must stay outside the model workspace")
		}
	}
	return nil
}

func pathWithin(root, path string) bool {
	relative, err := filepath.Rel(root, path)
	return err == nil && relative != ".." && !strings.HasPrefix(relative, ".."+string(filepath.Separator))
}

// Resolve existing ancestors before appending not-yet-created token/state paths.
// This covers platform aliases and symlinked parents without requiring init to
// create credentials or supervisor state merely to validate their locations.
func resolvePrivatePath(path string) (string, error) {
	prefix := filepath.Clean(path)
	var missing []string
	for {
		_, err := os.Lstat(prefix)
		if err == nil {
			resolved, err := filepath.EvalSymlinks(prefix)
			if err != nil {
				return "", err
			}
			for i := len(missing) - 1; i >= 0; i-- {
				resolved = filepath.Join(resolved, missing[i])
			}
			return resolved, nil
		}
		if !os.IsNotExist(err) || filepath.Dir(prefix) == prefix {
			return "", err
		}
		missing = append(missing, filepath.Base(prefix))
		prefix = filepath.Dir(prefix)
	}
}
func ValidateOrigin(base string) error {
	u, err := url.Parse(base)
	if err != nil || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || (u.Path != "" && u.Path != "/") {
		return errors.New("server must be an origin without credentials, path or query")
	}
	if u.Scheme != "https" && !(u.Scheme == "http" && (u.Hostname() == "localhost" || u.Hostname() == "127.0.0.1" || u.Hostname() == "::1")) {
		return errors.New("remote control plane connections require HTTPS")
	}
	return nil
}
func ReadConfig(path string) (Config, error) {
	var c Config
	data, err := os.ReadFile(path)
	if err != nil {
		return c, err
	}
	if len(data) > 16000 {
		return c, errors.New("configuration exceeds 16KiB")
	}
	if err = json.Unmarshal(data, &c); err != nil {
		return c, err
	}
	return c, c.Validate()
}
func ReadToken(path string) (string, error) {
	stat, err := os.Lstat(path)
	if err != nil {
		return "", errors.New("cannot read scoped token file")
	}
	if !stat.Mode().IsRegular() || stat.Size() > 1024 {
		return "", errors.New("token must be a small regular file")
	}
	if runtime.GOOS != "windows" && stat.Mode().Perm()&0077 != 0 {
		return "", errors.New("token file must be private: chmod 600")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return "", errors.New("cannot read scoped token file")
	}
	token := strings.TrimSpace(string(data))
	if !strings.HasPrefix(token, "jv_alien_") || strings.ContainsAny(token, " \r\n\t") || len(token) > 256 {
		return "", errors.New("a scoped Alien token is required, not an administrator token")
	}
	return token, nil
}
func PrivateJSON(path string, value any) error {
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	file, err := os.CreateTemp(filepath.Dir(path), ".rori-")
	if err != nil {
		return err
	}
	name := file.Name()
	defer os.Remove(name)
	if err = file.Chmod(0600); err == nil {
		_, err = file.Write(data)
	}
	if err == nil {
		err = file.Sync()
	}
	closeErr := file.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(name, path)
}
func SafeError(err error) string {
	var api *APIError
	if errors.As(err, &api) {
		return fmt.Sprintf("control plane HTTP %d", api.Status)
	}
	return "connector operation failed; inspect local setup and saved task state"
}
