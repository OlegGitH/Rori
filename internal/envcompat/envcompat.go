// Package envcompat keeps installations configured before the product was
// renamed working: a setting still supplied under its JARVIS_ name is read as
// the RORI_ setting of the same suffix.
package envcompat

import (
	"os"
	"sort"
	"strings"
)

const legacyPrefix, prefix = "JARVIS_", "RORI_"

// Renamed returns the settings that environ supplies only under a legacy
// name, keyed by the current name. A setting present under both names keeps
// the current one, so a half-migrated file never silently prefers old values.
func Renamed(environ []string) map[string]string {
	present := map[string]bool{}
	for _, item := range environ {
		name, _, _ := strings.Cut(item, "=")
		present[name] = true
	}
	renamed := map[string]string{}
	for _, item := range environ {
		name, value, _ := strings.Cut(item, "=")
		suffix, legacy := strings.CutPrefix(name, legacyPrefix)
		if legacy && suffix != "" && !present[prefix+suffix] {
			renamed[prefix+suffix] = value
		}
	}
	return renamed
}

// Apply sets every legacy-only setting under its current name and returns the
// legacy names it honoured, sorted, so a caller can tell the operator which
// settings to rename. It must run before the process reads its environment.
func Apply() []string {
	var legacy []string
	for name, value := range Renamed(os.Environ()) {
		if os.Setenv(name, value) == nil {
			legacy = append(legacy, legacyPrefix+strings.TrimPrefix(name, prefix))
		}
	}
	sort.Strings(legacy)
	return legacy
}
