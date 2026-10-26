package migrations

import "testing"

func TestLatest(t *testing.T) {
	if Latest() != 4 {
		t.Fatal(Latest())
	}
}
