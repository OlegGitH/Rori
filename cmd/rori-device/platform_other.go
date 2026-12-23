//go:build !windows

package main

import (
	"context"
	"encoding/base64"
	"os"
	"path/filepath"
)

func windowsDataDir() string { return "" }

func installedBinaryPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".local", "bin", "jarvis-device"), nil
}

func encodePrivateKey(private []byte) (string, error) {
	return base64.RawStdEncoding.EncodeToString(private), nil
}

func decodePrivateKey(encoded string) ([]byte, error) {
	return base64.RawStdEncoding.DecodeString(encoded)
}

func pendingReceiptPath(configPath string) string {
	return filepath.Join(filepath.Dir(configPath), "pending-receipt.json")
}

func installWindowsService(context.Context, string, string, string) error { return nil }
func runWindowsService(string) (bool, error)                              { return false, nil }
