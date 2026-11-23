package state

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"testing"
	"time"

	cg "paro/internal/cyberguard"
)

func TestIntegrationCyberGuardCollectionAndFrozenCases(t *testing.T) {
	admin, app, ctx, other, project, _ := alienIntegration(t)
	asset, err := app.CreateAsset(ctx, AssetInput{Name: "CyberGuard fixture", Kind: "application", Version: "1", Exposure: "private", Telemetry: []string{"application"}})
	if err != nil {
		t.Fatal(err)
	}
	foreign, err := app.CreateAsset(other, AssetInput{Name: "Foreign fixture", Kind: "endpoint", Exposure: "private"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = app.CreateCyberCollector(ctx, cg.CollectorInput{ProjectID: project, AssetID: foreign.ID, Name: "Foreign collector", Vendor: "application"}); !errors.Is(err, ErrNotFound) {
		t.Fatal("foreign collector enrollment", err)
	}
	collector, err := app.CreateCyberCollector(ctx, cg.CollectorInput{ProjectID: project, AssetID: asset.ID, Name: "Application fixture", Vendor: "application"})
	if err != nil {
		t.Fatal(err)
	}
	org, id, err := app.AuthenticateCyberCollector(t.Context(), collector.Token)
	if err != nil || org != OrganizationID(ctx) || id != collector.ID {
		t.Fatal("collector identity", err)
	}
	input := cg.ObservationInput{SourceID: "fixture-1", Kind: "auth.failed", Severity: "medium", Summary: "Synthetic fixture", Synthetic: true, OccurredAt: time.Now().UTC(), Attributes: map[string]string{"address": "192.0.2.10"}}
	batch := cg.Batch{Key: "batch-1", Sequence: 1, Events: []cg.ObservationInput{input}}
	ack, err := app.IngestCyberBatch(ctx, collector.ID, batch)
	if err != nil || len(ack.EventIDs) != 1 {
		t.Fatal(ack, err)
	}
	duplicate, err := app.IngestCyberBatch(ctx, collector.ID, batch)
	if err != nil || !duplicate.Duplicate || duplicate.EventIDs[0] != ack.EventIDs[0] {
		t.Fatal("redelivery", duplicate, err)
	}
	changed := batch
	changed.Events = []cg.ObservationInput{input}
	changed.Events[0].Summary = "changed"
	if _, err = app.IngestCyberBatch(ctx, collector.ID, changed); !errors.Is(err, ErrConflict) {
		t.Fatal("changed delivery", err)
	}
	replay := batch
	replay.Key = "different-key"
	if _, err = app.IngestCyberBatch(ctx, collector.ID, replay); !errors.Is(err, ErrConflict) {
		t.Fatal("stale sequence", err)
	}
	leaked, err := app.CyberObservations(other, project, "", "")
	if err != nil || len(leaked) != 0 {
		t.Fatal("tenant leak", leaked, err)
	}
	caseInput := cg.CaseInput{ProjectID: project, Title: "Synthetic authentication case", AssetIDs: []string{asset.ID}, ObservationIDs: ack.EventIDs, Key: "case-1"}
	saved, err := app.CreateCyberCase(ctx, caseInput)
	if err != nil {
		t.Fatal(err)
	}
	again, err := app.CreateCyberCase(ctx, caseInput)
	if err != nil || again.ID != saved.ID || again.EvidenceID != saved.EvidenceID {
		t.Fatal("case idempotency", again, err)
	}
	evidence, err := app.CyberEvidence(ctx, saved.EvidenceID)
	if err != nil || evidence.Digest != cg.Digest(json.RawMessage(evidence.Content)) {
		t.Fatal("manifest integrity", err)
	}
	if _, err = app.CyberEvidence(other, saved.EvidenceID); !errors.Is(err, ErrNotFound) {
		t.Fatal("foreign evidence", err)
	}
	if _, err = app.UpdateAsset(ctx, asset.ID, AssetInput{Version: "2"}); err != nil {
		t.Fatal(err)
	}
	original, err := app.CyberEvidence(ctx, saved.EvidenceID)
	if err != nil || string(original.Content) != string(evidence.Content) {
		t.Fatal("frozen content changed", err)
	}
	if _, err = admin.Pool.Exec(t.Context(), "UPDATE cg_evidence SET content='{}' WHERE id=$1", saved.EvidenceID); err == nil {
		t.Fatal("manifest could be overwritten")
	}
	if _, err = app.CreateCyberCase(ctx, cg.CaseInput{ProjectID: project, Title: "Foreign assets", AssetIDs: []string{foreign.ID}, Key: "foreign-case"}); !errors.Is(err, ErrNotFound) {
		t.Fatal("foreign case", err)
	}
	pattern, err := app.CreateCyberPattern(ctx, cg.PatternInput{ProjectID: project, Name: "Synthetic authentication fixture", Kind: "auth.failed", Threshold: 1, WindowSeconds: 60, Severity: "medium", Technique: "T1110", Key: "pattern-1"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = app.ReviewCyberPattern(ctx, pattern.ID, "active"); err != nil {
		t.Fatal(err)
	}
	if err = app.EvaluateCyberPatterns(ctx); err != nil {
		t.Fatal(err)
	}
	if err = app.EvaluateCyberPatterns(ctx); err != nil {
		t.Fatal(err)
	}
	findings, err := app.Findings(ctx, FindingFilter{Kinds: []string{"threat"}})
	if err != nil || len(findings) != 1 {
		t.Fatal("pattern finding idempotency", len(findings), err)
	}
	var findingEvidence struct {
		Synthetic bool `json:"synthetic"`
	}
	if err = json.Unmarshal(findings[0].Evidence, &findingEvidence); err != nil || !findingEvidence.Synthetic {
		t.Fatal("synthetic evidence not labelled", err)
	}
	if err = app.RevokeCyberCollector(ctx, collector.ID); err != nil {
		t.Fatal(err)
	}
	if _, _, err = app.AuthenticateCyberCollector(t.Context(), collector.Token); !errors.Is(err, ErrNotFound) {
		t.Fatal("revocation", err)
	}
}

func TestIntegrationCyberGuardApprovedResponseAndReceipts(t *testing.T) {
	admin, app, ctx, other, project, _ := alienIntegration(t)
	asset, e := app.CreateAsset(ctx, AssetInput{Name: "Isolated Shield fixture", Kind: "application", URL: "http://127.0.0.1:1", Exposure: "private"})
	if e != nil {
		t.Fatal(e)
	}
	source, e := app.CreateCyberCollector(ctx, cg.CollectorInput{ProjectID: project, AssetID: asset.ID, Name: "Fixture source", Vendor: "application"})
	if e != nil {
		t.Fatal(e)
	}
	ack, e := app.IngestCyberBatch(ctx, source.ID, cg.Batch{Key: "fixture", Sequence: 1, Events: []cg.ObservationInput{{SourceID: "one", Kind: "auth.failed", OccurredAt: time.Now(), Severity: "medium", Summary: "Synthetic isolated fixture", Synthetic: true}}})
	if e != nil {
		t.Fatal(e)
	}
	c, e := app.CreateCyberCase(ctx, cg.CaseInput{ProjectID: project, Title: "Fixture case", AssetIDs: []string{asset.ID}, ObservationIDs: ack.EventIDs, Key: "fixture"})
	if e != nil {
		t.Fatal(e)
	}
	in := cg.ProposalInput{ProjectID: project, CaseID: c.ID, AssetID: asset.ID, EvidenceID: c.EvidenceID, Action: "block_ip", Address: "192.0.2.10", DurationSeconds: 60, Reason: "Isolated fixture only", Key: "fixture"}
	if _, e = app.CreateCyberResponse(ctx, in); !errors.Is(e, ErrConflict) {
		t.Fatal("response without gateway", e)
	}
	gateway, e := app.CreateCyberCollector(ctx, cg.CollectorInput{ProjectID: project, AssetID: asset.ID, Name: "Fixture gateway", Vendor: "gateway"})
	if e != nil {
		t.Fatal(e)
	}
	verifier, e := app.CreateCyberCollector(ctx, cg.CollectorInput{ProjectID: project, AssetID: asset.ID, Name: "Independent fixture verifier", Vendor: "verifier"})
	if e != nil {
		t.Fatal(e)
	}
	p, e := app.CreateCyberResponse(ctx, in)
	if e != nil {
		t.Fatal(e)
	}
	if !p.Synthetic {
		t.Fatal("synthetic proposal lost provenance")
	}
	again, e := app.CreateCyberResponse(ctx, in)
	if e != nil || again.ID != p.ID {
		t.Fatal("duplicate proposal", e)
	}
	snapshot, e := app.CyberEnforcement(ctx, gateway.ID)
	if e != nil || len(snapshot.Policies) != 0 {
		t.Fatal("executed before approval", e)
	}
	if _, e = app.CyberResponse(other, p.ID); !errors.Is(e, ErrNotFound) {
		t.Fatal("foreign proposal", e)
	}
	if _, e = app.DecideApproval(ctx, p.ApprovalID, "approve"); e != nil {
		t.Fatal(e)
	}
	snapshot, e = app.CyberEnforcement(ctx, gateway.ID)
	if e != nil || len(snapshot.Policies) != 1 {
		t.Fatal("approved policy missing", e)
	}
	until := snapshot.Policies[0].Until
	repeated, e := app.CyberEnforcement(ctx, gateway.ID)
	if e != nil || !repeated.Policies[0].Until.Equal(until) {
		t.Fatal("retry extended authority", e)
	}
	_, key, _ := ed25519.GenerateKey(rand.Reader)
	report := cg.EnforcementReport{ProposalID: p.ID, Hash: p.Hash, Operation: "loaded", ObservedAt: time.Now().UTC().Truncate(time.Microsecond), RequestID: "fixture-loaded"}
	loaded, e := app.RecordCyberEnforcement(ctx, gateway.ID, report, key)
	if e != nil || !cg.VerifyReceipt(loaded) {
		t.Fatal("signed loaded receipt", loaded, e)
	}
	retry, e := app.RecordCyberEnforcement(ctx, gateway.ID, report, key)
	if e != nil || retry.ID != loaded.ID {
		t.Fatal("delivery duplicate", e)
	}
	verify := cg.EnforcementReport{ProposalID: p.ID, Hash: p.Hash, Operation: "verify", Outcome: "restricted", ObservedAt: time.Now().UTC().Truncate(time.Microsecond), RequestID: "fixture-verify", ClientAddress: p.Address, TargetOrigin: asset.URL, ResponseStatus: 403}
	if _, e = app.RecordCyberEnforcement(ctx, gateway.ID, verify, key); !errors.Is(e, ErrConflict) {
		t.Fatal("gateway self-verified", e)
	}
	verified, e := app.RecordCyberEnforcement(ctx, verifier.ID, verify, key)
	if e != nil || !cg.VerifyReceipt(verified) || verified.PreviousHash != loaded.Hash {
		t.Fatal("independent verification chain", verified, e)
	}
	if e = app.RollbackCyberResponse(ctx, p.ID); e != nil {
		t.Fatal(e)
	}
	if snapshot, e = app.CyberEnforcement(ctx, gateway.ID); e != nil || len(snapshot.Policies) != 0 {
		t.Fatal("rollback left active policy", e)
	}
	report.Operation = "removed"
	report.RequestID = "fixture-removed"
	report.ObservedAt = time.Now().UTC().Truncate(time.Microsecond)
	removed, e := app.RecordCyberEnforcement(ctx, gateway.ID, report, key)
	if e != nil || !cg.VerifyReceipt(removed) {
		t.Fatal("rollback receipt", e)
	}
	verify.Operation = "verify_restored"
	verify.Outcome = "allowed"
	verify.ResponseStatus = 204
	verify.RequestID = "fixture-restored"
	verify.ObservedAt = time.Now().UTC().Truncate(time.Microsecond)
	restored, e := app.RecordCyberEnforcement(ctx, verifier.ID, verify, key)
	if e != nil || restored.PreviousHash != removed.Hash || !cg.VerifyReceipt(restored) {
		t.Fatal("restoration verification", restored, e)
	}
	receipts, e := app.CyberReceipts(ctx, p.ID)
	if e != nil || len(receipts) != 4 {
		t.Fatal("wrong durable receipt count", len(receipts), e)
	}
	if _, e = admin.Pool.Exec(t.Context(), "UPDATE cg_receipts SET signature='altered' WHERE id=$1", restored.ID); e == nil {
		t.Fatal("receipt was mutable")
	}
	// Evidence changes invalidate pending approvals before any policy can load.
	in.Key = "stale"
	stale, e := app.CreateCyberResponse(ctx, in)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = app.UpdateCyberCase(ctx, c.ID, "closed", nil); e != nil {
		t.Fatal(e)
	}
	if _, e = app.DecideApproval(ctx, stale.ApprovalID, "approve"); !errors.Is(e, ErrConflict) {
		t.Fatal("stale evidence approved", e)
	}
	var rls int
	if e = admin.Pool.QueryRow(t.Context(), "SELECT count(*) FROM pg_class WHERE relname LIKE 'cg_%' AND relkind='r' AND (NOT relrowsecurity OR NOT relforcerowsecurity)").Scan(&rls); e != nil || rls != 0 {
		t.Fatal("missing forced RLS", rls, e)
	}
}

func TestIntegrationCyberGuardLeasesAndHypothesisHistory(t *testing.T) {
	_, app, ctx, other, project, _ := alienIntegration(t)
	asset, e := app.CreateAsset(ctx, AssetInput{Name: "Evidence fixture", Kind: "application", Exposure: "private"})
	if e != nil {
		t.Fatal(e)
	}
	collector, e := app.CreateCyberCollector(ctx, cg.CollectorInput{ProjectID: project, AssetID: asset.ID, Name: "Fixture source", Vendor: "application"})
	if e != nil {
		t.Fatal(e)
	}
	ack, e := app.IngestCyberBatch(ctx, collector.ID, cg.Batch{Key: "one", Sequence: 1, Events: []cg.ObservationInput{{SourceID: "one", Kind: "auth.failed", Severity: "medium", Summary: "Synthetic", Synthetic: true, OccurredAt: time.Now()}}})
	if e != nil {
		t.Fatal(e)
	}
	c, e := app.CreateCyberCase(ctx, cg.CaseInput{ProjectID: project, Title: "Leased case", AssetIDs: []string{asset.ID}, ObservationIDs: ack.EventIDs, Key: "leased-case"})
	if e != nil {
		t.Fatal(e)
	}
	agent, identity, _ := mustAlien(t, app, ctx, project)
	task, e := app.CreateCyberInvestigation(ctx, AlienTaskInput{ProjectID: project, AgentID: agent, Title: "Investigation", Instructions: "Read the frozen evidence", Criteria: []string{"Cite evidence"}, Collaborators: []string{"jarvis"}, Key: "cyberguard-investigation/fixture"}, c.ID, "investigate")
	if e != nil {
		t.Fatal(e)
	}
	if _, e = app.CyberInvestigationEvidence(ctx, identity, task, ""); !errors.Is(e, ErrConflict) {
		t.Fatal("evidence before lease", e)
	}
	claim, e := app.ClaimAlienTask(ctx, identity, task)
	if e != nil {
		t.Fatal(e)
	}
	before, e := app.CyberInvestigationEvidence(ctx, identity, task, claim.Lease)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = app.UpdateCyberCase(ctx, c.ID, "awaiting_review", []string{}); e != nil {
		t.Fatal(e)
	}
	after, e := app.CyberInvestigationEvidence(ctx, identity, task, claim.Lease)
	if e != nil || before["evidence_digest"] != after["evidence_digest"] {
		t.Fatal("handoff evidence drifted", e)
	}
	if _, e = app.CyberInvestigationEvidence(other, identity, task, claim.Lease); !errors.Is(e, ErrNotFound) {
		t.Fatal("foreign guest evidence", e)
	}
	if e = app.RenewAlienLease(ctx, identity, task, claim.Lease, true); e != nil {
		t.Fatal(e)
	}
	if _, e = app.CyberInvestigationEvidence(ctx, identity, task, claim.Lease); !errors.Is(e, ErrConflict) {
		t.Fatal("released lease retained evidence access", e)
	}
	fields := map[string]string{}
	for _, name := range []string{"preconditions", "support", "impact", "confidence", "verification", "prevention", "contradictions"} {
		fields[name] = "Fixture evidence and uncertainty"
	}
	hyp, e := app.CreateHypothesis(ctx, HypothesisInput{Title: "Synthetic conditional scenario", HorizonDays: 7, Assets: []string{asset.ID}, EvidenceIDs: []string{c.EvidenceID}, Fields: fields, Key: "history"})
	if e != nil {
		t.Fatal(e)
	}
	review, e := app.UpdateHypothesis(ctx, hyp.ID, HypothesisInput{Status: "under_review", ExpectedRevision: hyp.Revision})
	if e != nil {
		t.Fatal(e)
	}
	if _, e = app.UpdateHypothesis(ctx, hyp.ID, HypothesisInput{Status: "supported", ExpectedRevision: 1}); !errors.Is(e, ErrConflict) {
		t.Fatal("stale hypothesis accepted", e)
	}
	supported, e := app.UpdateHypothesis(ctx, hyp.ID, HypothesisInput{Status: "supported", ExpectedRevision: review.Revision})
	if e != nil || supported.ReviewedBy == nil {
		t.Fatal("human review metadata", e)
	}
	revised, e := app.UpdateHypothesis(ctx, hyp.ID, HypothesisInput{Fields: map[string]string{"support": "New contradictory fixture evidence"}, ExpectedRevision: supported.Revision})
	if e != nil || revised.Status != "proposed" || revised.ReviewedBy != nil {
		t.Fatal("revision retained endorsement", e)
	}
	versions, e := app.CyberHypothesisVersions(ctx, hyp.ID)
	if e != nil || len(versions) != 4 {
		t.Fatal("full immutable history missing", len(versions), e)
	}
}
func TestIntegrationCyberGuardMinimizedPeerExchange(t *testing.T) {
	_, app, ctx, other, project, _ := alienIntegration(t)
	public, key, _ := ed25519.GenerateKey(rand.Reader)
	peer, e := app.SaveCyberPeer(ctx, cg.Peer{Name: "Isolated peer", PublicKey: base64.RawStdEncoding.EncodeToString(public)})
	if e != nil {
		t.Fatal(e)
	}
	now := time.Now().UTC()
	pkg := cg.SignedIntelligence{PublicKey: peer.PublicKey, Content: cg.Intelligence{Version: 1, ID: "fixture", Kind: "auth.failed", Threshold: 5, WindowSeconds: 60, Severity: "medium", IssuedAt: now, ExpiresAt: now.Add(time.Hour)}}
	pkg.Signature = base64.RawStdEncoding.EncodeToString(ed25519.Sign(key, []byte(cg.Digest(pkg.Content))))
	saved, e := app.ImportCyberIntelligence(ctx, peer.ID, pkg)
	if e != nil || saved.Status != "proposed" {
		t.Fatal("import", e)
	}
	again, e := app.ImportCyberIntelligence(ctx, peer.ID, pkg)
	if e != nil || saved.ID != again.ID {
		t.Fatal("duplicate import", e)
	}
	if _, e = app.ImportCyberIntelligence(other, peer.ID, pkg); !errors.Is(e, ErrNotFound) {
		t.Fatal("foreign peer", e)
	}
	if e = app.ReviewCyberPackage(ctx, saved.ID, project, "accept"); e != nil {
		t.Fatal(e)
	}
	patterns, e := app.CyberPatterns(ctx, project)
	if e != nil || len(patterns) != 1 || patterns[0].Status != "proposed" {
		t.Fatal("peer granted authority", e)
	}
	if e = app.RevokeCyberPeer(ctx, peer.ID); e != nil {
		t.Fatal(e)
	}
	if _, e = app.ImportCyberIntelligence(ctx, peer.ID, pkg); !errors.Is(e, ErrNotFound) {
		t.Fatal("revoked peer retained trust", e)
	}
}
