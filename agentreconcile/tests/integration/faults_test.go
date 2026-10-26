package integration

import (
	"agentreconcile/internal/lab"
	"agentreconcile/migrations"
	"context"
	"encoding/json"
	"os"
	"testing"
	"time"
)

func TestPostgreSQLFaultMatrix(t *testing.T) {
	url := os.Getenv("AR_TEST_DATABASE_URL")
	if url == "" {
		t.Skip("set AR_TEST_DATABASE_URL for isolated PostgreSQL fault tests")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	if e := migrations.Up(ctx, url); e != nil {
		t.Fatal(e)
	}
	results := []lab.Result{}
	for _, scenario := range lab.Scenarios {
		t.Run(scenario, func(t *testing.T) {
			r := lab.Run(ctx, url, []string{scenario})[0]
			results = append(results, r)
			if !r.Passed {
				t.Fatalf("%+v", r)
			}
		})
	}
	if path := os.Getenv("AR_FAULT_REPORT"); path != "" {
		b, e := json.MarshalIndent(results, "", "  ")
		if e != nil {
			t.Fatal(e)
		}
		if e = os.WriteFile(path, append(b, '\n'), 0600); e != nil {
			t.Fatal(e)
		}
	}
}
