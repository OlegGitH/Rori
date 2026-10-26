package state

import "testing"

func TestEvidenceKindRequiresBothGrantedSearchAndURL(t *testing.T) {
	tools := []byte(`["perplexity.web_search"]`)
	if got := evidenceKind("NIST — https://www.nist.gov/example", tools); got != "provider_retrieved_unverified" {
		t.Fatalf("grounded evidence kind = %q", got)
	}
	if got := evidenceKind("No source URL", tools); got != "unverified_model_knowledge" {
		t.Fatalf("unsourced evidence kind = %q", got)
	}
	if got := evidenceKind("https://www.nist.gov/example", []byte(`[]`)); got != "unverified_model_knowledge" {
		t.Fatalf("ungranted URL kind = %q", got)
	}
}
