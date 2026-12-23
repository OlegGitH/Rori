package state

import (
	"fmt"
	"strings"
	"testing"
)

// Existing installations already recorded these versions as applied for
// migrations that no longer ship. A new migration that reused one of the
// numbers would run on a fresh database and be skipped silently on theirs.
var retiredMigrations = []int{11, 12, 27, 31, 37, 38, 41, 44, 50, 51}

func TestRetiredMigrationNumbersAreNotReused(t *testing.T) {
	entries, err := migrations.ReadDir("migrations")
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		for _, version := range retiredMigrations {
			if strings.HasPrefix(entry.Name(), fmt.Sprintf("%05d_", version)) {
				t.Errorf("%s reuses a retired migration number; use one above %d", entry.Name(), retiredMigrations[len(retiredMigrations)-1])
			}
		}
	}
}
