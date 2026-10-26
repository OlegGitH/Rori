package state

import (
	"errors"
	"reflect"
	"testing"
)

func TestValidateEnrollmentInput(t *testing.T) {
	valid := CreateDeviceEnrollment{Name: "Build Mac", Capabilities: []string{"workspace.read", "system.info", "system.info"}, Workspace: "/work", ServerURL: "https://jarvis.example", ExpiresMinutes: 15}
	got, err := validateEnrollmentInput(valid)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"system.info", "workspace.read"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("capabilities = %v; want %v", got, want)
	}

	for _, mutate := range []func(*CreateDeviceEnrollment){
		func(in *CreateDeviceEnrollment) { in.Name = "" },
		func(in *CreateDeviceEnrollment) { in.Workspace = "" },
		func(in *CreateDeviceEnrollment) { in.ServerURL = "ftp://jarvis.example" },
		func(in *CreateDeviceEnrollment) { in.ServerURL = "https://user@jarvis.example" },
		func(in *CreateDeviceEnrollment) { in.ServerURL = "https://jarvis.example/api" },
		func(in *CreateDeviceEnrollment) { in.ServerURL = "https://jarvis.example?token=x" },
		func(in *CreateDeviceEnrollment) { in.ExpiresMinutes = 4 },
		func(in *CreateDeviceEnrollment) { in.ExpiresMinutes = 61 },
		func(in *CreateDeviceEnrollment) { in.Capabilities = []string{"filesystem.root"} },
	} {
		input := valid
		mutate(&input)
		if _, err := validateEnrollmentInput(input); !errors.Is(err, ErrInvalid) {
			t.Errorf("input %#v error = %v; want ErrInvalid", input, err)
		}
	}
}

func TestValidateEnrollmentDefaultsExpiry(t *testing.T) {
	_, err := validateEnrollmentInput(CreateDeviceEnrollment{Name: "Linux Worker", Capabilities: []string{"system.info"}, Workspace: "/work", ServerURL: "http://127.0.0.1:8080"})
	if err != nil {
		t.Fatalf("default expiry was rejected: %v", err)
	}
}
