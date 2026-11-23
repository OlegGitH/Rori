package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	cg "paro/internal/cyberguard"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestCollectorResumesUnacknowledgedDelivery(t *testing.T) {
	dir := t.TempDir()
	tokenFile := filepath.Join(dir, "token")
	_ = os.WriteFile(tokenFile, []byte("jv_col_fixture"), 0600)
	source := filepath.Join(dir, "source.jsonl")
	o := cg.ObservationInput{SourceID: "fixture", Kind: "auth.failed", OccurredAt: time.Now().UTC(), Severity: "medium", Summary: "Synthetic", Synthetic: true, Attributes: map[string]string{}}
	raw, _ := json.Marshal(o)
	_ = os.WriteFile(source, append(raw, '\n'), 0600)
	attempts := 0
	delivered := map[string]string{}
	sequence := int64(0)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer jv_col_fixture" {
			t.Error("missing scoped credential")
		}
		if strings.HasSuffix(r.URL.Path, "identity") {
			_ = json.NewEncoder(w).Encode(cg.Collector{ID: "collector", CollectorInput: cg.CollectorInput{AssetID: "asset", Vendor: "application"}, LastSequence: sequence})
			return
		}
		var b cg.Batch
		if e := json.NewDecoder(r.Body).Decode(&b); e != nil {
			t.Error(e)
		}
		hash := cg.Digest(b)
		if old, ok := delivered[b.Key]; ok && old != hash {
			t.Error("redelivery changed checkpoint")
		}
		delivered[b.Key] = hash
		sequence = b.Sequence
		attempts++
		if attempts == 1 {
			w.WriteHeader(503)
			return
		}
		_ = json.NewEncoder(w).Encode(cg.Acknowledgement{CollectorID: "collector", Sequence: b.Sequence, EventIDs: []string{"observation"}, Duplicate: true})
	}))
	defer server.Close()
	conf := config{APIURL: server.URL, TokenFile: tokenFile, StateFile: filepath.Join(dir, "journal.json"), AssetID: "asset", SourceFile: source, Synthetic: true}
	configFile := filepath.Join(dir, "config.json")
	raw, _ = json.Marshal(conf)
	_ = os.WriteFile(configFile, raw, 0600)
	if e := run(t.Context(), "collect", configFile, false); e == nil {
		t.Fatal("ambiguous delivery reported success")
	}
	var j journal
	raw, _ = os.ReadFile(conf.StateFile)
	_ = json.Unmarshal(raw, &j)
	if j.Offset != 0 || j.Pending == nil {
		t.Fatal("unacknowledged cursor advanced")
	}
	if e := run(t.Context(), "collect", configFile, false); e != nil {
		t.Fatal(e)
	}
	raw, _ = os.ReadFile(conf.StateFile)
	j = journal{}
	_ = json.Unmarshal(raw, &j)
	if j.Offset <= 0 || j.Pending != nil || len(delivered) != 1 || attempts != 2 {
		t.Fatal("checkpoint recovery", j, len(delivered), attempts)
	}
	_ = os.Remove(conf.StateFile)
	if e := run(t.Context(), "collect", configFile, false); e == nil {
		t.Fatal("missing journal reset acknowledged source")
	}
}
func TestPrivateConfigurationRejectsBroadPermissions(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows ACL setup is administered outside Go file mode bits")
	}
	path := filepath.Join(t.TempDir(), "config")
	_ = os.WriteFile(path, []byte("{}"), 0644)
	if _, e := privateFile(path); e == nil {
		t.Fatal("world-readable configuration accepted")
	}
}
func TestJournalIsAtomicPrivateAndRecoverable(t *testing.T) {
	path := filepath.Join(t.TempDir(), "private", "journal.json")
	if e := save(path, journal{CollectorID: "one", Sequence: 12}); e != nil {
		t.Fatal(e)
	}
	raw, e := privateFile(path)
	if e != nil {
		t.Fatal(e)
	}
	var j journal
	if e = json.Unmarshal(raw, &j); e != nil || j.Sequence != 12 {
		t.Fatal("journal content lost", e)
	}
}
func TestReachabilityProbeIsBoundedAndDistinctFromProtection(t *testing.T) {
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/health" {
			t.Error("wrong configured path")
		}
		w.WriteHeader(204)
	}))
	defer target.Close()
	var saved cg.Batch
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if e := json.NewDecoder(r.Body).Decode(&saved); e != nil {
			t.Error(e)
		}
		_ = json.NewEncoder(w).Encode(cg.Acknowledgement{CollectorID: "collector", Sequence: saved.Sequence, EventIDs: []string{"event"}})
	}))
	defer api.Close()
	dir := t.TempDir()
	j := journal{CollectorID: "collector"}
	conf := config{Target: target.URL, ProbePath: "/api/health", StateFile: filepath.Join(dir, "probe.json"), Synthetic: true}
	e := probe(t.Context(), cg.ProtocolClient{Origin: api.URL, Token: "jv_col_fixture"}, cg.Collector{ID: "collector"}, conf, &j)
	if e != nil || len(saved.Events) != 1 || saved.Events[0].Kind != "source.health" || saved.Events[0].Attributes["http_status"] != "204" || !saved.Events[0].Synthetic {
		t.Fatal(saved, e)
	}
	if j.Pending != nil || j.Sequence != 1 {
		t.Fatal("probe cursor not acknowledged")
	}
}
func TestWatchingCollectorWaitsThroughInfrastructureFailure(t *testing.T) {
	dir := t.TempDir()
	source := filepath.Join(dir, "source.jsonl")
	event := cg.ObservationInput{SourceID: "fixture", Kind: "auth.failed", OccurredAt: time.Now().UTC(), Severity: "medium", Synthetic: true}
	raw, _ := json.Marshal(event)
	_ = os.WriteFile(source, append(raw, '\n'), 0600)
	conf := config{SourceFile: source, StateFile: filepath.Join(dir, "journal.json")}
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	attempts := 0
	digests := []string{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var b cg.Batch
		_ = json.NewDecoder(r.Body).Decode(&b)
		attempts++
		digests = append(digests, cg.Digest(b))
		if attempts == 1 {
			w.WriteHeader(503)
			return
		}
		_ = json.NewEncoder(w).Encode(cg.Acknowledgement{CollectorID: "collector", Sequence: b.Sequence, EventIDs: func() []string {
			if len(b.Events) == 0 {
				return []string{}
			}
			return []string{"saved"}
		}()})
	}))
	defer server.Close()
	j := journal{CollectorID: "collector"}
	e := runSource(ctx, cg.ProtocolClient{Origin: server.URL, Token: "jv_col_fixture"}, cg.Collector{ID: "collector", CollectorInput: cg.CollectorInput{Vendor: "application", HeartbeatSeconds: 1}}, conf, &j, "collect", true)
	if !errors.Is(e, context.DeadlineExceeded) {
		t.Fatal("watch stopped before its context", e)
	}
	if attempts < 2 || len(digests) < 2 || digests[0] != digests[1] {
		t.Fatal("unacknowledged batch was not retried unchanged", attempts, digests)
	}
}
