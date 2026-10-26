package api

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestHistoryRejectsInvalidParametersBeforeQuery(t *testing.T) {
	for _, query := range []string{"limit=101", "limit=0", "limit=wat", "offset=100", "organization_id=other", "query=a&query=b", "limit=1&limit=2"} {
		t.Run(query, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodGet, "/v1/record-history/projects?"+query, nil)
			request.SetPathValue("resource", "projects")
			response := httptest.NewRecorder()
			(&Server{}).recordHistory(response, request)
			if response.Code != 400 {
				t.Fatalf("%d %s", response.Code, response.Body.String())
			}
		})
	}
}
