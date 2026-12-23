package envcompat

import (
	"reflect"
	"testing"
)

func TestRenamedHonoursLegacyOnlySettings(t *testing.T) {
	got := Renamed([]string{"JARVIS_ENV=production", "JARVIS_WEB_READ=open", "RORI_WEB_READ=off", "JARVIS_=x", "PATH=/bin", "JARVIS_EMPTY="})
	want := map[string]string{"RORI_ENV": "production", "RORI_EMPTY": ""}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("renamed = %v, want %v", got, want)
	}
}

func TestApplySetsCurrentNamesAndReportsLegacyOnes(t *testing.T) {
	t.Setenv("JARVIS_COMPAT_PROBE", "value")
	t.Setenv("JARVIS_COMPAT_KEPT", "old")
	t.Setenv("RORI_COMPAT_KEPT", "new")
	legacy := Apply()
	found := false
	for _, name := range legacy {
		found = found || name == "JARVIS_COMPAT_PROBE"
		if name == "JARVIS_COMPAT_KEPT" {
			t.Fatal("a setting present under both names was reported as legacy")
		}
	}
	if !found {
		t.Fatalf("legacy names = %v", legacy)
	}
	t.Setenv("RORI_COMPAT_PROBE", "value") // registers cleanup for the variable Apply created
}
