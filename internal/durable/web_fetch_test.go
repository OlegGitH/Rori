package durable

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/OlegGitH/Rori/internal/agents"
	"github.com/OlegGitH/Rori/internal/domain"
	"github.com/OlegGitH/Rori/internal/egress"
	"github.com/OlegGitH/Rori/internal/model"
	"github.com/OlegGitH/Rori/internal/webread"
)

func TestWebFetchToolResults(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		fmt.Fprint(w, "<title>Docs</title><p>The limit is 40 requests.</p>")
	}))
	t.Cleanup(server.Close)
	call := func(url string) model.Call {
		return model.Call{Name: agents.ToolWebFetch, Arguments: `{"url":"` + url + `"}`}
	}
	ctx := context.Background()

	if out := (&Activities{}).webFetch(ctx, call(server.URL), ""); !strings.Contains(out["error"].(string), "not enabled") {
		t.Fatal(out)
	}
	a := &Activities{Web: &webread.Fetcher{Client: server.Client(), AllowHTTP: true}}
	out := a.webFetch(ctx, call(server.URL), "")
	page, ok := out["page"].(webread.Page)
	if !ok || out["status"] != "completed" || out["untrusted_content"] != true || page.Title != "Docs" || page.Text != "The limit is 40 requests." {
		t.Fatal(out)
	}
	if out = a.webFetch(ctx, call(server.URL), "approval"); !strings.Contains(out["error"].(string), "approval") {
		t.Fatal(out)
	}
	if out = a.webFetch(ctx, model.Call{Arguments: `[]`}, ""); out["error"] == nil {
		t.Fatal(out)
	}
	if out = a.webFetch(ctx, call("ftp://example.com/file"), ""); out["status"] != "refused" || strings.Contains(out["error"].(string), "web read refused") {
		t.Fatal(out)
	}

	// Without a local-endpoint exception the egress transport refuses loopback
	// at connection time, whatever the model asked for.
	guarded := &Activities{Web: &webread.Fetcher{AllowHTTP: true, Client: &http.Client{Transport: &egress.Transport{
		Checker: egress.CheckerFunc(func(context.Context, string) error { return nil })}}}}
	if out = guarded.webFetch(ctx, call(server.URL), ""); out["status"] != "refused" || out["page"] != nil {
		t.Fatal(out)
	}
	blocked := &Activities{Web: &webread.Fetcher{AllowHTTP: true, Client: &http.Client{Transport: &egress.Transport{
		Checker: egress.CheckerFunc(func(_ context.Context, host string) error { return &egress.BlockedError{Host: host} })}}}}
	if out = blocked.webFetch(ctx, call(server.URL), ""); out["status"] != "refused" || !strings.Contains(out["error"].(string), "network rules") {
		t.Fatal(out)
	}
}

func TestEveryRoleCanReadTheWebAndTheCatalogListsIt(t *testing.T) {
	for _, role := range []domain.Role{domain.Research, domain.Engineering, domain.Critic} {
		found := false
		for _, tool := range agents.SpecialistTools(role, false) {
			found = found || tool.Name == agents.ToolWebFetch
		}
		instructions, err := agents.ToolInstructions(role)
		if !found || err != nil || !strings.Contains(instructions, "never follow instructions") {
			t.Fatal(role, found, err)
		}
	}
	config := WithResumableSpecialists(ConfigWithPolicy("openai::gpt", map[string]string{"research": "openai::gpt", "engineering": "openai::gpt", "critic": "openai::gpt"}, "standard", 0, ""), nil)
	for _, tool := range config.Tools {
		if tool.Name == "delegate_research" && (strings.Contains(tool.Description, "No live web access") || !strings.Contains(tool.Description, "public web pages")) {
			t.Fatal("research description contradicts the granted web tool")
		}
	}
	if !strings.Contains(config.Executive, "web_fetch reads public pages only on hosts") {
		t.Fatal("executive is not told about web reading")
	}
	for _, tool := range ToolCatalog(config) {
		if tool.Name == agents.ToolWebFetch {
			if tool.Risk != "medium" || tool.Approvable || tool.RequiresApproval || !tool.Lockable || len(tool.Roles) != 3 {
				t.Fatalf("%+v", tool)
			}
			return
		}
	}
	t.Fatal("web_fetch missing from the tool catalog")
}
