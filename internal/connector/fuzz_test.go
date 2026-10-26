package connector

import "testing"

func FuzzDecodeReport(f *testing.F) {
	f.Add(`{"status":"completed","summary":"Observed a file","next_steps":"","tests":[],"artifacts":[]}`)
	f.Add("not JSON")
	f.Add(`{"status":"checkpoint","summary":"partial","next_steps":"step2"}`)
	f.Fuzz(func(t *testing.T, input string) {
		if len(input) > 65536 {
			t.Skip()
		}
		report, err := DecodeReport(input)
		if err == nil && !report.Validate() {
			t.Fatal("decoder accepted an invalid report")
		}
	})
}
