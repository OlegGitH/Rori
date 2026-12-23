package main

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/OlegGitH/Rori/internal/terminal"
)

func TestCLIHelpAndValidation(t *testing.T) {
	t.Setenv("RORI_API_TOKEN", "")
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"-help"}, ""},
		{[]string{"-prompt", "hi"}, "RORI_API_TOKEN is required"},
		{[]string{"-timeout", "0"}, "timeout must be positive"},
		{[]string{"unexpected"}, "unexpected arguments"},
	} {
		var out, errOut bytes.Buffer
		err := run(context.Background(), tc.args, strings.NewReader(""), &out, &errOut)
		if tc.want == "" {
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(errOut.String(), "-prompt") {
				t.Error("missing usage")
			}
		} else if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Fatalf("got %v, want %s", err, tc.want)
		}
	}
}

func TestLocalChatCommands(t *testing.T) {
	t.Setenv("RORI_API_TOKEN", "test-token")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/jobs" {
			_, _ = w.Write([]byte(`[]`))
			return
		}
		if r.URL.Path == "/v1/sessions" && r.Method == "POST" {
			_, _ = w.Write([]byte(`{"id":"session"}`))
			return
		}
		t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
	}))
	defer server.Close()
	var out, errOut bytes.Buffer
	err := run(context.Background(), []string{"-server", server.URL}, strings.NewReader("/jobs\n/new\n/quit\n"), &out, &errOut)
	if err != nil {
		t.Fatal(err)
	}
	if out.String() != "[]\n" || !strings.Contains(errOut.String(), "Session:") {
		t.Fatalf("out %q, stderr %q", out.String(), errOut.String())
	}
}

func TestRecordCommandsUseTypedHTTPContracts(t *testing.T) {
	t.Setenv("RORI_API_TOKEN", "test-token")
	type request struct{ method, path string }
	requests := make([]request, 0, 6)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests = append(requests, request{r.Method, r.URL.Path})
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer server.Close()
	client, err := terminal.New(server.URL, "test-token")
	if err != nil {
		t.Fatal(err)
	}
	var output bytes.Buffer
	for _, test := range []struct{ table, verb, payload string }{
		{"projects", "", ""},
		{"projects", "get", "PRJ/001"},
		{"projects", "create", `{"title":"Quality"}`},
		{"projects", "update", `PRJ-001 {"status":"active"}`},
		{"decisions", "propose", `{"title":"Gate"}`},
		{"decisions", "accept", "ADR-001"},
	} {
		if err = recordCommand(client, t.Context(), test.table, test.verb, test.payload, &output); err != nil {
			t.Fatalf("%s %s: %v", test.table, test.verb, err)
		}
	}
	want := []request{
		{http.MethodGet, "/v1/projects"},
		{http.MethodGet, "/v1/projects/PRJ/001"},
		{http.MethodPost, "/v1/projects"},
		{http.MethodPatch, "/v1/projects/PRJ-001"},
		{http.MethodPost, "/v1/decisions"},
		{http.MethodPost, "/v1/decisions/ADR-001/accept"},
	}
	if len(requests) != len(want) {
		t.Fatalf("requests = %#v", requests)
	}
	for index := range want {
		if requests[index] != want[index] {
			t.Fatalf("request %d = %#v, want %#v", index, requests[index], want[index])
		}
	}
	if strings.Count(output.String(), `"ok": true`) != len(want) {
		t.Fatalf("formatted output = %q", output.String())
	}
}

func TestRecordCommandRejectsInvalidOperationsBeforeNetwork(t *testing.T) {
	client, err := terminal.New("http://127.0.0.1:1", "test-token")
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct{ table, verb, payload string }{
		{"projects", "get", ""},
		{"decisions", "create", `{}`},
		{"projects", "propose", `{}`},
		{"projects", "create", `invalid`},
		{"projects", "update", `PRJ-001 invalid`},
		{"decisions", "update", `ADR-001 {}`},
		{"projects", "accept", "PRJ-001"},
		{"projects", "unknown", ""},
	} {
		if err = recordCommand(client, t.Context(), test.table, test.verb, test.payload, &bytes.Buffer{}); err == nil {
			t.Fatalf("accepted invalid command %#v", test)
		}
	}
}
