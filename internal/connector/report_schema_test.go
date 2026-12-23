package connector

import (
	"encoding/json"
	rp "github.com/OlegGitH/Rori/internal/runtimeprotocol"
	"os"
	"path/filepath"
	"testing"
)

func TestRuntimeFinalReportSchemaKeepsArtifactBounds(t *testing.T) {
	for _, kind := range []string{"codex", "claude"} {
		t.Run(kind, func(t *testing.T) {
			c := fixtureConfig(t, kind)
			spec, err := BuildCommand(c, rp.Worker{AllowedMode: "read-only", PolicyVersion: 1}, nil, "Review the scoped snapshot")
			if err != nil {
				t.Fatal(err)
			}
			flag := "--json-schema"
			if kind == "codex" {
				flag = "--output-schema"
			}
			var raw []byte
			for i, arg := range spec.Args {
				if arg != flag || i+1 >= len(spec.Args) {
					continue
				}
				raw = []byte(spec.Args[i+1])
				if kind == "codex" {
					if filepath.Dir(string(raw)) != c.StateDir {
						t.Fatal("schema file must stay in supervisor storage")
					}
					info, err := os.Stat(string(raw))
					if err != nil {
						t.Fatal(err)
					}
					if info.Mode().Perm()&0077 != 0 {
						t.Fatal("schema file is not private")
					}
					raw, err = os.ReadFile(string(raw))
					if err != nil {
						t.Fatal(err)
					}
				}
			}
			if len(raw) == 0 {
				t.Fatalf("%s has no structured report constraint", kind)
			}
			var schema struct {
				AdditionalProperties bool     `json:"additionalProperties"`
				Required             []string `json:"required"`
				Properties           map[string]struct {
					MaxItems int `json:"maxItems"`
				} `json:"properties"`
			}
			if err := json.Unmarshal(raw, &schema); err != nil {
				t.Fatal(err)
			}
			if schema.AdditionalProperties || len(schema.Required) != 5 || schema.Properties["artifacts"].MaxItems != 20 || schema.Properties["tests"].MaxItems != 20 {
				t.Fatal("runtime schema does not match the bounded handoff contract")
			}
		})
	}
}
