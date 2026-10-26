package api

import "testing"

func TestDeviceBinaryNameAllowsOnlySupportedTargets(t *testing.T) {
	tests := []struct {
		os, arch, want string
		valid          bool
	}{
		{"darwin", "arm64", "jarvis-device-darwin-arm64", true},
		{"linux", "amd64", "jarvis-device-linux-amd64", true},
		{"windows", "amd64", "jarvis-device-windows-amd64.exe", true},
		{"windows", "arm64", "jarvis-device-windows-arm64.exe", true},
		{"windows", "386", "", false},
		{"../windows", "amd64", "", false},
	}
	for _, test := range tests {
		t.Run(test.os+"-"+test.arch, func(t *testing.T) {
			got, valid := deviceBinaryName(test.os, test.arch)
			if got != test.want || valid != test.valid {
				t.Fatalf("deviceBinaryName(%q, %q) = %q, %v; want %q, %v", test.os, test.arch, got, valid, test.want, test.valid)
			}
		})
	}
}
