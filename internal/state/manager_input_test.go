package state

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/OlegGitH/Rori/internal/model"
)

func TestBoundedManagerInputRetainsRequestAndStableReferences(t *testing.T) {
	request := "CURRENT REQUEST " + strings.Repeat("x", 30<<10)
	initial := []json.RawMessage{model.Message("user", "old context"), model.Message("user", request)}
	saved := make([]savedManagerOutput, 0, 16)
	for index := range 16 {
		value := map[string]any{
			"work": map[string]any{
				"job_id":       fmt.Sprintf("job-%02d", index),
				"job_ref":      fmt.Sprintf("JOB-%03d", index),
				"result_id":    fmt.Sprintf("result-%02d", index),
				"evidence_ids": []string{fmt.Sprintf("evidence-%02d", index)},
				"report": map[string]any{
					"summary":  strings.Repeat("summary ", 3000),
					"findings": []string{strings.Repeat("finding ", 1000)},
				},
			},
		}
		encoded, err := json.Marshal(value)
		if err != nil {
			t.Fatal(err)
		}
		saved = append(saved, savedManagerOutput{CallID: fmt.Sprintf("call-%02d", index), Output: string(encoded)})
	}

	input := boundedManagerInput(initial, saved)
	if size := inputBytes(input); size > maxManagerInputBytes {
		t.Fatalf("bounded input = %d bytes, want <= %d", size, maxManagerInputBytes)
	}
	encoded, err := json.Marshal(input)
	if err != nil {
		t.Fatal(err)
	}
	text := string(encoded)
	if !strings.Contains(text, "CURRENT REQUEST") {
		t.Fatal("latest request was not retained")
	}
	if !strings.Contains(text, "JOB-000") || !strings.Contains(text, "JOB-015") {
		t.Fatal("stable job references were not retained")
	}
	if !strings.Contains(text, "omitted") && !strings.Contains(text, "truncated") {
		t.Fatal("package does not disclose omitted details")
	}
}
