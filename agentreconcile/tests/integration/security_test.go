package integration

import (
	"agentreconcile/internal/domain"
	"agentreconcile/internal/httpapi"
	"agentreconcile/internal/lab"
	"agentreconcile/internal/telemetry"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"github.com/google/uuid"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"
)

func setup(t *testing.T) *lab.Harness {
	t.Helper()
	u := os.Getenv("AR_TEST_DATABASE_URL")
	if u == "" {
		t.Skip("AR_TEST_DATABASE_URL required")
	}
	h, e := lab.New(context.Background(), u)
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(h.Close)
	return h
}
func TestTenantAndCredentialIsolation(t *testing.T) {
	h := setup(t)
	ctx := context.Background()
	o, e := h.Register(ctx, lab.Input("plain"))
	if e != nil {
		t.Fatal(e)
	}
	token := uuid.NewString()
	hash := sha256.Sum256([]byte(token))
	api := &httpapi.API{Store: h.Store, Providers: map[string]bool{"plain": true}, Credentials: []httpapi.Credential{{TenantID: "other-tenant", SHA256: hex.EncodeToString(hash[:]), Scopes: []string{"read", "write", "approve"}}}, Metrics: http.NotFoundHandler()}
	server := httptest.NewServer(api.Handler())
	defer server.Close()
	for _, suffix := range []string{"", "/attempts", "/observations", "/events", "/decisions", "/reconcile", "/cancel", "/approve"} {
		method := "GET"
		body := ""
		if suffix == "/reconcile" || suffix == "/cancel" {
			method, body = "POST", `{}`
		}
		if suffix == "/approve" {
			method, body = "POST", `{"action":"recheck","expected_version":1}`
		}
		req, _ := http.NewRequest(method, server.URL+"/v1/operations/"+o.ID+suffix, strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+token)
		response, e := http.DefaultClient.Do(req)
		if e != nil {
			t.Fatal(e)
		}
		response.Body.Close()
		if response.StatusCode != 404 {
			t.Fatalf("cross-tenant %s got %d", suffix, response.StatusCode)
		}
	}
	for _, body := range []string{`{"tenant_id":"` + h.Tenant + `","provider":"plain"}`, `{"provider_url":"http://internal/secret"}`, strings.Repeat("x", 40000), `{} {}`} {
		req, _ := http.NewRequest("POST", server.URL+"/v1/operations", strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+token)
		r, e := http.DefaultClient.Do(req)
		if e != nil {
			t.Fatal(e)
		}
		r.Body.Close()
		if r.StatusCode != 400 && r.StatusCode != 404 {
			t.Fatal(r.StatusCode)
		}
	}
	readToken := uuid.NewString()
	rh := sha256.Sum256([]byte(readToken))
	api.Credentials = append(api.Credentials, httpapi.Credential{TenantID: h.Tenant, SHA256: hex.EncodeToString(rh[:]), Scopes: []string{"read"}})
	for _, path := range []string{"/v1/operations/" + o.ID + "/approve", "/metrics"} {
		method := "POST"
		if path == "/metrics" {
			method = "GET"
		}
		req, _ := http.NewRequest(method, server.URL+path, strings.NewReader(`{"action":"recheck","expected_version":1}`))
		req.Header.Set("Authorization", "Bearer "+readToken)
		r, e := http.DefaultClient.Do(req)
		if e != nil {
			t.Fatal(e)
		}
		r.Body.Close()
		if r.StatusCode != 401 {
			t.Fatal("read token exercised privileged scope")
		}
	}
}
func TestApprovalBoundToVersionAndReadOnly(t *testing.T) {
	h := setup(t)
	ctx := context.Background()
	in := lab.Input("opaque")
	if e := h.Fault(ctx, in, "lost_response", 1); e != nil {
		t.Fatal(e)
	}
	o, e := h.Register(ctx, in)
	if e != nil {
		t.Fatal(e)
	}
	o, e = h.Drain(ctx, o.ID)
	if e != nil || o.State != domain.Manual {
		t.Fatal(o, e)
	}
	version := o.Version
	if e = h.Store.Control(ctx, h.Tenant, o.ID, "approver", "approve", version-1); !errors.Is(e, domain.ErrStale) {
		t.Fatal("stale approval accepted", e)
	}
	if e = h.Store.Control(ctx, h.Tenant, o.ID, "approver", "approve", version); e != nil {
		t.Fatal(e)
	}
	if e = h.Store.Control(ctx, h.Tenant, o.ID, "approver", "approve", version); !errors.Is(e, domain.ErrStale) {
		t.Fatal("approval redelivery changed work", e)
	}
	o, e = h.Drain(ctx, o.ID)
	if e != nil || o.Attempts != 1 || !o.RecheckOnly {
		t.Fatal("read approval granted execution", o, e)
	}
	effects, _ := h.Count(ctx, o.ID)
	if effects != 1 {
		t.Fatal(effects)
	}
}
func TestCancellationBeforeDispatchAndAuditImmutability(t *testing.T) {
	h := setup(t)
	ctx := context.Background()
	o, e := h.Register(ctx, lab.Input("plain"))
	if e != nil {
		t.Fatal(e)
	}
	if e = h.Store.Control(ctx, h.Tenant, o.ID, "operator", "cancel", 0); e != nil {
		t.Fatal(e)
	}
	did, e := h.Worker.Step(ctx)
	if e != nil || did {
		t.Fatal(did, e)
	}
	o, _ = h.Get(ctx, o.ID)
	effects, _ := h.Count(ctx, o.ID)
	if o.State != domain.Cancelled || effects != 0 {
		t.Fatal(o, effects)
	}
	_, e = h.Store.Pool.Exec(ctx, `UPDATE audit_events SET actor='forged' WHERE tenant_id=$1`, h.Tenant)
	if e == nil {
		t.Fatal("audit update accepted")
	}
	_, e = h.Store.Pool.Exec(ctx, `DELETE FROM audit_events WHERE tenant_id=$1`, h.Tenant)
	if e == nil {
		t.Fatal("audit deletion accepted")
	}
}
func TestTelemetryAndReadiness(t *testing.T) {
	h := setup(t)
	ctx := context.Background()
	i, e := telemetry.New(ctx, h.Store)
	if e != nil {
		t.Fatal(e)
	}
	defer i.Close(ctx)
	hash := sha256.Sum256([]byte(h.Token))
	handler := (&httpapi.API{Store: h.Store, Providers: map[string]bool{"plain": true}, Metrics: i.Handler, Credentials: []httpapi.Credential{{TenantID: h.Tenant, SHA256: hex.EncodeToString(hash[:]), Scopes: []string{"metrics"}}}}).Handler()
	for _, path := range []string{"/healthz", "/readyz", "/metrics"} {
		req := httptest.NewRequest("GET", path, nil)
		req.Header.Set("Authorization", "Bearer "+h.Token)
		r := httptest.NewRecorder()
		handler.ServeHTTP(r, req)
		if r.Code != 200 {
			t.Fatalf("%s: %d %s", path, r.Code, r.Body.String())
		}
		if path == "/metrics" {
			body := r.Body.String()
			if !strings.Contains(body, "agentreconcile_operations_total") || strings.Contains(body, "tenant_id=") || strings.Contains(body, "operation_id=") {
				t.Fatal("metric contract violated")
			}
		}
	}
	timeout, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()
	_ = timeout
}
func TestCommittedOutcomeHasAtomicRecords(t *testing.T) {
	h := setup(t)
	ctx := context.Background()
	o, e := h.Register(ctx, lab.Input("plain"))
	if e != nil {
		t.Fatal(e)
	}
	o, e = h.Drain(ctx, o.ID)
	if e != nil {
		t.Fatal(e)
	}
	obs, e := h.Store.Observations(ctx, h.Tenant, o.ID)
	if e != nil || len(obs) != 1 || obs[0].Verification != "confirm_completed" || obs[0].Digest != domain.Digest(obs[0].Evidence) {
		t.Fatal(obs, e)
	}
	decisions, e := h.Store.Decisions(ctx, h.Tenant, o.ID)
	if e != nil || len(decisions) != 1 || decisions[0].State != domain.Completed {
		t.Fatal(decisions, e)
	}
	attempts, e := h.Store.Attempts(ctx, h.Tenant, o.ID)
	if e != nil || len(attempts) != 1 || attempts[0].State != "finished" {
		t.Fatal(attempts, e)
	}
	audit, e := h.Store.Audit(ctx, h.Tenant, o.ID)
	if e != nil || len(audit) < 5 {
		t.Fatal(audit, e)
	}
	for _, event := range audit {
		if !json.Valid(event.Data) {
			t.Fatal(event)
		}
	}
}

func TestApprovalEndpointContract(t *testing.T) {
	h := setup(t)
	ctx := context.Background()
	in := lab.Input("opaque")
	if e := h.Fault(ctx, in, "lost_response", 1); e != nil {
		t.Fatal(e)
	}
	o, e := h.Register(ctx, in)
	if e != nil {
		t.Fatal(e)
	}
	post := func(body string) int {
		req, _ := http.NewRequest("POST", h.API.URL+"/v1/operations/"+o.ID+"/approve", strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+h.Token)
		r, e := http.DefaultClient.Do(req)
		if e != nil {
			t.Fatal(e)
		}
		r.Body.Close()
		return r.StatusCode
	}
	if got := post(`{"action":"retry","expected_version":1,"reason":"too early"}`); got != 409 {
		t.Fatal("approval outside MANUAL_REVIEW", got)
	}
	o, e = h.Drain(ctx, o.ID)
	if e != nil || o.State != domain.Manual {
		t.Fatal(o, e)
	}
	for body, want := range map[string]int{
		`{"action":"execute_now","expected_version":1}`:                                                                         400,
		`{"action":"retry","expected_version":` + strconv.FormatInt(o.Version, 10) + `}`:                                        400,
		`{"action":"attest_completed","expected_version":` + strconv.FormatInt(o.Version, 10) + `,"reason":"seen"}`:             400,
		`{"action":"retry","expected_version":` + strconv.FormatInt(o.Version-1, 10) + `,"reason":"stale view"}`:                409,
		`{"action":"retry","expected_version":` + strconv.FormatInt(o.Version, 10) + `,"reason":"x","provider_url":"http://x"}`: 400,
	} {
		if got := post(body); got != want {
			t.Fatalf("%s: want %d got %d", body, want, got)
		}
	}
	if got := post(`{"action":"attest_not_applied","expected_version":` + strconv.FormatInt(o.Version, 10) + `,"reason":"provider audit log shows no ticket"}`); got != 202 {
		t.Fatal(got)
	}
	final, _ := h.Get(ctx, o.ID)
	events, _ := h.Store.Audit(ctx, h.Tenant, o.ID)
	last := events[len(events)-1]
	if final.State != domain.NotApplied || last.Type != "operation_reconciled" || !strings.HasPrefix(events[len(events)-2].Actor, "credential:") {
		t.Fatal(final.State, last, events[len(events)-2].Actor)
	}
}
func TestListFilterByState(t *testing.T) {
	h := setup(t)
	ctx := context.Background()
	if _, e := h.Register(ctx, lab.Input("plain")); e != nil {
		t.Fatal(e)
	}
	var ready, manual []domain.Operation
	if e := h.Client.Do(ctx, "GET", "/v1/operations?state=READY", nil, &ready); e != nil || len(ready) != 1 {
		t.Fatal(ready, e)
	}
	if e := h.Client.Do(ctx, "GET", "/v1/operations?state=MANUAL_REVIEW", nil, &manual); e != nil || len(manual) != 0 {
		t.Fatal(manual, e)
	}
	if e := h.Client.Do(ctx, "GET", "/v1/operations?state=DROP_TABLE", nil, &manual); e == nil {
		t.Fatal("unknown state filter accepted")
	}
}
