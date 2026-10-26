package connector

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
)

// A coordination identifier, not hardware attestation. It stays outside model
// workspaces and is shared by official-runtime supervisors for this OS user.
func localHostReference(home string) (string, error) {
	dir := filepath.Join(home, ".rori")
	if err := os.MkdirAll(dir, 0700); err != nil {
		return "", err
	}
	path := filepath.Join(dir, "connector-host-id")
	// Publish a complete file atomically. Concurrent runtime startup must not
	// observe the empty file between O_EXCL creation and its first write.
	file, err := os.CreateTemp(dir, ".connector-host-*")
	if err != nil {
		return "", err
	}
	defer os.Remove(file.Name())
	value := NewID()
	_, err = file.WriteString(value)
	if closeErr := file.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return "", err
	}
	if err = os.Link(file.Name(), path); err == nil {
		return value, nil
	}
	if !os.IsExist(err) {
		return "", err
	}
	raw, err := os.ReadFile(path)
	value = strings.TrimSpace(string(raw))
	if err != nil || len(value) != 32 {
		return "", errors.New("invalid local connector host reference")
	}
	return value, nil
}
