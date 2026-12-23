package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/OlegGitH/Rori/internal/state"
)

// Containing a token revokes it permanently, so an operator must not be able
// to use it against an administrator.
func TestOnlyAdministratorsContainTokens(t *testing.T) {
	server := &Server{}
	for name, p := range map[string]*principal{
		"operator":               {User: state.User{Role: "operator"}, Role: "operator", Permissions: []string{"read", "write"}},
		"admin with write scope": {User: state.User{Role: "admin"}, Role: "admin", Permissions: []string{"read", "write"}},
		"nobody":                 nil,
	} {
		request := httptest.NewRequest(http.MethodPost, "/v1/quarantines", strings.NewReader(`{"subject_type":"token","subject_id":"x","reason":"y"}`))
		if p != nil {
			request = request.WithContext(context.WithValue(request.Context(), principalKey{}, *p))
		}
		response := httptest.NewRecorder()
		server.quarantine(response, request)
		if response.Code != http.StatusForbidden {
			t.Errorf("%s: status %d, want 403", name, response.Code)
		}
	}
}
