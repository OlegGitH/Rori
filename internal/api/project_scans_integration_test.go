package api

import (
	"github.com/OlegGitH/Rori/internal/state"
	"net/http"
	"testing"
)

func TestIntegrationProjectScanAPI(t *testing.T) {
	server, token := integrationServer(t)
	status, project := call(t, server.URL, token, http.MethodPost, "/v1/projects", map[string]string{"title": "Scanner API fixture"}, nil)
	if status != http.StatusCreated {
		t.Fatal(status, project)
	}
	config := state.ProjectScanConfig{Name: "API watcher", Kind: "tasks", ProjectIDs: []string{project["id"].(string)}, IntervalMinutes: 15, LookbackHours: 24, StaleHours: 24, CostThresholdUSD: 10}
	status, agent := call(t, server.URL, token, http.MethodPost, "/v1/project-scans", config, nil)
	if status != http.StatusCreated {
		t.Fatal(status, agent)
	}
	id := agent["id"].(string)
	status, _ = callJSON(t, server.URL, token, http.MethodGet, "/v1/project-scans", nil)
	if status != http.StatusOK {
		t.Fatal(status)
	}
	for i := 0; i < 2; i++ {
		status, result := call(t, server.URL, token, http.MethodPost, "/v1/project-scans/"+id+"/scan", nil, nil)
		if status != http.StatusAccepted || result["status"] != "queued" {
			t.Fatal(status, result)
		}
	}
	config.Kind = "spend"
	status, _ = call(t, server.URL, token, http.MethodPut, "/v1/project-scans/"+id, config, nil)
	if status != http.StatusOK {
		t.Fatal(status)
	}
	status, _ = call(t, server.URL, token, http.MethodPost, "/v1/project-scans", map[string]string{"organization_id": "forged"}, nil)
	if status != http.StatusBadRequest {
		t.Fatalf("organization injection %d", status)
	}
	status, _ = call(t, server.URL, "", http.MethodPost, "/v1/project-scans/"+id+"/scan", nil, nil)
	if status != http.StatusUnauthorized {
		t.Fatal(status)
	}
	req, err := http.NewRequest(http.MethodDelete, server.URL+"/v1/project-scans/"+id, nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+token)
	response, err := server.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	if response.StatusCode != http.StatusNoContent {
		t.Fatal(response.StatusCode)
	}
	status, _ = call(t, server.URL, token, http.MethodPost, "/v1/project-scans/"+id+"/scan", nil, nil)
	if status != http.StatusNotFound {
		t.Fatal(status)
	}
}
