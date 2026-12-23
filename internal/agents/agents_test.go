package agents

import (
	"strings"
	"testing"

	"github.com/OlegGitH/Rori/internal/domain"
)

func TestInstructionsCoverEveryRoleAndEnforceBoundaries(t *testing.T) {
	for _, role := range []domain.Role{domain.Research, domain.Engineering, domain.Critic} {
		instruction, err := Instructions(role)
		if err != nil {
			t.Fatalf("%s: %v", role, err)
		}
		for _, required := range []string{"NO executable tools", "untrusted data", "structured report", "Do not claim"} {
			if !strings.Contains(instruction, required) {
				t.Errorf("%s instruction is missing %q", role, required)
			}
		}
	}
	if _, err := Instructions("administrator"); err == nil {
		t.Fatal("unknown role accepted")
	}
	if !strings.Contains(Executive, "latest 12 successful conversation turns") || !strings.Contains(Executive, "NO browser") {
		t.Fatal("executive safety and memory boundaries are missing")
	}
}

func TestToolContractsAreStrictAndUnique(t *testing.T) {
	tools := Tools()
	if len(tools) != 3 {
		t.Fatalf("tools = %d", len(tools))
	}
	seen := map[string]bool{}
	for _, tool := range tools {
		if tool.Type != "function" || !tool.Strict || tool.Name == "" || seen[tool.Name] {
			t.Fatalf("invalid tool contract: %+v", tool)
		}
		seen[tool.Name] = true
		if tool.Parameters["type"] != "object" || tool.Parameters["additionalProperties"] != false {
			t.Fatalf("tool %s is not a closed object", tool.Name)
		}
		required, ok := tool.Parameters["required"].([]string)
		if !ok || len(required) != 4 {
			t.Fatalf("tool %s required = %#v", tool.Name, tool.Parameters["required"])
		}
		properties, ok := tool.Parameters["properties"].(map[string]any)
		if !ok || len(properties) != 4 {
			t.Fatalf("tool %s properties = %#v", tool.Name, tool.Parameters["properties"])
		}
	}
	for _, name := range []string{"delegate_research", "delegate_engineering", "review_work"} {
		if !seen[name] {
			t.Errorf("missing tool %s", name)
		}
	}
}

func TestReportFormatRequiresEveryTypedField(t *testing.T) {
	format := ReportFormat()
	if format.Type != "json_schema" || format.Name != "specialist_report" || !format.Strict {
		t.Fatalf("format = %+v", format)
	}
	if format.Schema["additionalProperties"] != false {
		t.Fatal("report schema permits unknown fields")
	}
	required, ok := format.Schema["required"].([]string)
	if !ok || len(required) != 5 {
		t.Fatalf("required = %#v", format.Schema["required"])
	}
	properties := format.Schema["properties"].(map[string]any)
	for _, name := range []string{"summary", "findings", "evidence", "uncertainties", "follow_ups"} {
		if properties[name] == nil {
			t.Errorf("missing report field %s", name)
		}
	}
}
