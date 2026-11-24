package manuscript

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// The lab's browser fixture and preview tests render this parse. Keeping it
// generated from the real parser pins the JSON contract between Go and the
// TypeScript renderer. Regenerate with UPDATE_FIXTURES=1 go test.
func TestPreviewFixtureMatchesParser(t *testing.T) {
	dir := filepath.Join("..", "..", "..", "web", "scientist-lab", "tests", "fixture")
	source, err := os.ReadFile(filepath.Join(dir, "article.md"))
	if err != nil {
		t.Skip("lab fixture not present")
	}
	doc := ParseMarkdown(string(source), Known{Keys: map[string]bool{"smith2020": true}, Files: map[string]bool{"figures/result.png": true}})
	if len(doc.Diagnostics) != 0 {
		t.Fatalf("fixture article has problems: %+v", doc.Diagnostics)
	}
	want, err := json.MarshalIndent(doc, "", " ")
	if err != nil {
		t.Fatal(err)
	}
	want = append(want, '\n')
	path := filepath.Join(dir, "article.document.json")
	if os.Getenv("UPDATE_FIXTURES") == "1" {
		if err := os.WriteFile(path, want, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	got, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(got, want) {
		t.Fatal("article.document.json is stale; run UPDATE_FIXTURES=1 go test ./internal/science/manuscript")
	}
}
