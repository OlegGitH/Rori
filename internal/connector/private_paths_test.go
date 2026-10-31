package connector

import (
	"os"
	"path/filepath"
	"testing"
)

func TestPrivatePathsCannotEnterWorkspaceThroughAliases(t *testing.T) {
	for _, field := range []string{"token", "state"} {
		t.Run(field, func(t *testing.T) {
			c := fixtureConfig(t, "codex")
			alias := filepath.Join(filepath.Dir(c.Workspace), "workspace-alias")
			if err := os.Symlink(c.Workspace, alias); err != nil {
				t.Skipf("symlinks unavailable: %v", err)
			}
			if field == "token" {
				c.TokenFile = filepath.Join(alias, "not-created-token")
			} else {
				c.StateDir = filepath.Join(alias, "not-created-state", "nested")
			}
			if err := c.Validate(); err == nil {
				t.Fatal("private path physically inside model workspace was accepted")
			}
		})
	}
}
