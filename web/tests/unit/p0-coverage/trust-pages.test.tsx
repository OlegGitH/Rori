// @vitest-environment jsdom
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { act, cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { DecisionsPage, EpistemicPage, EvidencePage, ProvenancePage } from "@/features/trust/trust-pages";
import { emptyControlPlaneSnapshot } from "@/services/empty-control-plane";
import type { BackendDecisionRecord, ControlPlaneSnapshot } from "@/types/control-plane";
const control = vi.hoisted(() => ({ snapshot: null as unknown as ControlPlaneSnapshot, decide: vi.fn(), proposeDecision: vi.fn() }));
vi.mock("@/hooks/use-control-plane", () => ({ useControlPlane: () => control }));
const now = "2026-10-24T12:00:00Z";
const decision = (id = "proposal", patch: Partial<BackendDecisionRecord> = {}): BackendDecisionRecord => ({ id, ref: `ADR-${id}`, project_id: "project", run_id: "run", title: `Decision ${id}`, recommendation: `Recommendation ${id}`, rationale: "Recorded rationale", status: "proposed", supersedes_id: null, accepted_at: null, created_at: now, updated_at: now, evidence_ids: ["supplied"], result_ids: ["result"], ...patch });
function setDecisions(...items: BackendDecisionRecord[]) {
  control.snapshot.records.decisions = items;
  control.snapshot.certificates = items.map(d => ({ id: d.ref, recordId: d.id, status: d.status, action: d.recommendation, agent: "Research", mission: "Saved mission", timestamp: now, confidence: 0, risk: 0, blastRadius: "", policy: "", approval: "", result: "", hash: "digest-test" }));
}
function fixture() {
  const s = emptyControlPlaneSnapshot(); s.backendStatus = "healthy";
  s.records.evidence = [{ id: "supplied", result_id: "result", kind: "supplied", content: "Original supplied document", created_at: now }, { id: "model", result_id: "orphan-result", kind: "unverified_model_knowledge", content: "Model assertion needing verification", created_at: now }];
  s.records.results = [{ id: "result", job_id: "job", created_at: now, report: { summary: "Saved specialist conclusion", findings: ["Measured observation"], uncertainties: ["Still uncertain"], follow_ups: ["Verify independently"], evidence: ["supplied"] } }];
  s.records.jobs = [{ id: "job", ref: "JOB-42", run_id: "run", objective: "Evaluate stored sources", assigned_role: "research", status: "completed", error: "", created_at: now, updated_at: now }];
  s.records.runs = [{ id: "run", session_id: "session", project_id: "project", objective_id: null, status: "completed", message: "Historical investigation", answer: "Saved answer", error: "", workflow_id: "workflow", created_at: now }];
  s.records.sessions = [{ id: "session", title: "Saved session", owner_id: "owner", created_at: now }];
  s.records.artifacts = [{ id: "artifact", job_id: "job", run_id: "run", kind: "report", content: "Saved report", created_at: now }];
  return s;
}
const metric = (name: string) => screen.getByText(name, { exact: true }).closest(".rounded-lg")?.querySelector("strong")?.textContent;
const field = (name: string, value: string) => fireEvent.change(screen.getByRole("textbox", { name }), { target: { value } });
function draft() { fireEvent.click(screen.getByRole("button", { name: "Propose decision" })); field("Title", "Adopt tested release"); field("Recommendation", "Use the verified artifact"); field("Rationale", "Independent evidence supports it"); }
function deferred<T>() { let resolve!: (v: T) => void; const promise = new Promise<T>(ok => { resolve = ok; }); return { promise, resolve }; }
beforeEach(() => { vi.resetAllMocks(); control.snapshot = fixture(); window.history.replaceState({}, "", "/evidence"); control.decide.mockResolvedValue(undefined); control.proposeDecision.mockResolvedValue(undefined); });
afterEach(() => { cleanup(); vi.restoreAllMocks(); vi.unstubAllGlobals(); });

describe("epistemic saved-record summaries", () => {
  it("counts classifications, accepted decisions and linked references independently", () => {
    setDecisions(decision(), decision("adopted", { status: "accepted", evidence_ids: [], result_ids: [] })); render(<EpistemicPage />);
    expect(metric("Evidence records")).toBe("2"); expect(metric("Supplied material")).toBe("1"); expect(metric("Unverified model knowledge")).toBe("1"); expect(metric("Accepted decisions")).toBe("1"); expect(metric("Decision linkage")).toBe("50%");
    expect(screen.getByText("Partial implementation")).toBeDefined(); expect(screen.getByText("Not independently assessed")).toBeDefined();
    expect(screen.getByRole("link", { name: "Inspect" }).getAttribute("href")).toBe("/evidence?selected=model");
  });
  it("keeps zero-data state separate from verification claims", () => {
    control.snapshot = emptyControlPlaneSnapshot(); render(<EpistemicPage />); expect(metric("Decision linkage")).toBe("0%"); expect(screen.getByText("No unverified model-authored evidence is stored.")).toBeDefined(); expect(screen.getAllByText("Planned").length).toBeGreaterThan(0);
  });
  it("labels demonstration source explicitly", () => { control.snapshot.source = "demo"; render(<EpistemicPage />); expect(screen.getByText("Demo fallback")).toBeDefined(); });
  it("bounds the visible review list to eight while counting all records", () => {
    control.snapshot.records.evidence = Array.from({ length: 10 }, (_, i) => ({ id: `claim-${i}`, result_id: "result", kind: "unverified_model_knowledge", content: "x".repeat(180), created_at: now })); render(<EpistemicPage />);
    expect(metric("Evidence records")).toBe("10"); expect(screen.getAllByRole("link", { name: "Inspect" })).toHaveLength(8); expect(screen.queryByText(/claim-9 ·/)).toBeNull();
  });
  it("counts result-only support and excludes rejected decisions from adoption", () => { setDecisions(decision("rejected", { status: "rejected", evidence_ids: [], result_ids: ["result"] })); render(<EpistemicPage />); expect(metric("Decision linkage")).toBe("100%"); expect(metric("Accepted decisions")).toBe("0"); });
});

describe("evidence and provenance navigation", () => {
  it("resolves saved evidence through result, specialist, run, artifact and decision", () => {
    setDecisions(decision()); render(<EvidencePage />); expect(screen.getByText("JOB-42 · research")).toBeDefined(); expect(screen.getByText("ADR-proposal")).toBeDefined(); expect(screen.getByText("artifact", { exact: true })).toBeDefined(); expect(screen.getByText("Saved specialist conclusion")).toBeDefined(); expect(screen.getByText("Measured observation")).toBeDefined(); expect(screen.getByText("Still uncertain")).toBeDefined(); expect(screen.getByText("Verify independently")).toBeDefined(); expect(screen.getByRole("link", { name: /Open mission/ }).getAttribute("href")).toBe("/missions?run=run");
  });
  it("retrieves selection from the saved URL", async () => {
    window.history.replaceState({}, "", "/evidence?selected=model"); render(<EvidencePage />); await screen.findByText("Model-authored; explicitly unverified"); expect(screen.getAllByText("Missing relation")).toHaveLength(3); expect(screen.queryByText("Specialist report")).toBeNull();
  });
  it("never invents an evidence record for a missing URL identifier", async () => { window.history.replaceState({}, "", "/evidence?selected=foreign"); render(<EvidencePage />); await waitFor(() => expect(screen.getByText("User-supplied; authenticity not independently verified")).toBeDefined()); expect(screen.queryByText("foreign")).toBeNull(); });
  it("searches content and IDs case-insensitively and filters classifications", () => {
    render(<EvidencePage />); fireEvent.change(screen.getByLabelText("Search evidence"), { target: { value: "MODEL" } }); expect(screen.getAllByRole("button")).toHaveLength(1);
    fireEvent.change(screen.getByLabelText("Evidence classification"), { target: { value: "supplied" } }); expect(screen.getByText("No evidence records match this view.")).toBeDefined();
    fireEvent.change(screen.getByLabelText("Search evidence"), { target: { value: "" } }); expect(screen.getAllByRole("button")).toHaveLength(1);
  });
  it("selects another record without assigning an unrelated result", () => { render(<EvidencePage />); fireEvent.click(screen.getByRole("button", { name: /Model assertion/ })); expect(screen.getByText("No artifact found")).toBeDefined(); expect(screen.getByText("No decision references this evidence")).toBeDefined(); expect(screen.queryByRole("link", { name: /Open mission/ })).toBeNull(); });
  it("truncates long list summaries while retaining the complete selected record", () => { const long = "L".repeat(250); control.snapshot.records.evidence[0].content = long; render(<EvidencePage />); expect(screen.getByText(long)).toBeDefined(); expect(screen.getByRole("button", { name: /Supplied/ }).textContent).toContain("…"); });
  it("shows empty evidence without a fabricated chain", () => { control.snapshot = emptyControlPlaneSnapshot(); render(<EvidencePage />); expect(screen.getByText("No evidence has been recorded yet.")).toBeDefined(); expect(screen.queryByText("Durable provenance chain")).toBeNull(); });
  it("allows reports with no findings or follow-ups", () => { control.snapshot.records.results[0].report = { summary: "Summary alone", evidence: [], findings: [], uncertainties: [], follow_ups: [] }; render(<EvidencePage />); expect(screen.getByText("Summary alone")).toBeDefined(); expect(screen.queryByText("Follow-ups")).toBeNull(); });
  it("resolves provenance to session and linked decision", () => { setDecisions(decision()); render(<ProvenancePage />); expect(screen.getByText("Saved session")).toBeDefined(); expect(screen.getByText("Evaluate stored sources", { exact: false })).toBeDefined(); expect(screen.getByText("1 linked decision(s)")).toBeDefined(); });
  it("switches provenance to an unverified orphan with honest missing relations", () => { render(<ProvenancePage />); fireEvent.change(screen.getByRole("combobox"), { target: { value: "model" } }); expect(screen.getByText("Recorded as unverified model knowledge")).toBeDefined(); expect(screen.getByText("No result relation")).toBeDefined(); expect(screen.getByText("No job relation")).toBeDefined(); expect(screen.getByText("No run relation")).toBeDefined(); expect(screen.getByText("No decision currently cites this record")).toBeDefined(); });
  it("shows untitled sessions and absent artifact without inventing values", () => { control.snapshot.records.sessions[0].title = ""; render(<ProvenancePage />); expect(screen.getByText("Untitled session")).toBeDefined(); });
  it("shows empty provenance without chain nodes", () => { control.snapshot = emptyControlPlaneSnapshot(); render(<ProvenancePage />); expect(screen.getByText("No evidence records are available.")).toBeDefined(); expect(screen.queryByText("Specialist result")).toBeNull(); });
});

describe("decision authority and proposal forms", () => {
  it("saves a proposal from an explicit click and never automatically adopts it", async () => {
    render(<DecisionsPage />); draft(); field("Project ID or reference (optional)", "project");
    const evidence = screen.getByRole("group", { name: "Supporting evidence" }); fireEvent.click(within(evidence).getAllByRole("checkbox")[0]); fireEvent.click(within(evidence).getAllByRole("checkbox")[0]); fireEvent.click(within(evidence).getAllByRole("checkbox")[0]);
    fireEvent.click(within(screen.getByRole("group", { name: "Supporting results" })).getByRole("checkbox"));
    fireEvent.click(screen.getByRole("button", { name: "Save proposal" }));
    await waitFor(() => expect(control.proposeDecision).toHaveBeenCalledWith({ title: "Adopt tested release", recommendation: "Use the verified artifact", rationale: "Independent evidence supports it", project_id: "project", supersedes_id: "", evidence_ids: ["supplied"], result_ids: ["result"] })); expect(control.decide).not.toHaveBeenCalled(); expect(screen.queryByText("New decision proposal")).toBeNull();
  });
  it("requires every proposal field and blocks duplicate pending submissions", async () => {
    const pending = deferred<void>(); control.proposeDecision.mockReturnValueOnce(pending.promise); render(<DecisionsPage />); fireEvent.click(screen.getByRole("button", { name: "Propose decision" })); expect((screen.getByRole("button", { name: "Save proposal" }) as HTMLButtonElement).disabled).toBe(true); fireEvent.click(screen.getByRole("button", { name: "Close decision form" })); draft(); fireEvent.click(screen.getByRole("button", { name: "Save proposal" }));
    await screen.findByRole("button", { name: "Saving…" }); expect((screen.getByRole("button", { name: "Saving…" }) as HTMLButtonElement).disabled).toBe(true); expect(control.proposeDecision).toHaveBeenCalledTimes(1); await act(async () => pending.resolve());
  });
  it.each([new Error("Proposal denied"), null])("keeps a rejected proposal draft and exposes the error (%s)", async cause => { control.proposeDecision.mockRejectedValueOnce(cause); render(<DecisionsPage />); draft(); fireEvent.click(screen.getByRole("button", { name: "Save proposal" })); expect((await screen.findByRole("alert")).textContent).toBe(cause instanceof Error ? cause.message : "Decision proposal failed"); expect((screen.getByRole("textbox", { name: "Title" }) as HTMLInputElement).value).toBe("Adopt tested release"); });
  it("binds revisions to the preceding accepted decision's project", async () => { setDecisions(decision("prior", { status: "accepted", project_id: "original-project" })); render(<DecisionsPage />); draft(); field("Project ID or reference (optional)", "wrong-project"); fireEvent.change(screen.getByRole("combobox"), { target: { value: "prior" } }); expect((screen.getByRole("textbox", { name: /Project ID/ }) as HTMLInputElement).disabled).toBe(true); fireEvent.click(screen.getByRole("button", { name: "Save proposal" })); await waitFor(() => expect(control.proposeDecision).toHaveBeenCalledWith(expect.objectContaining({ project_id: "original-project", supersedes_id: "prior" }))); });
  it.each(["accept", "reject"] as const)("requires explicit user action to %s a saved proposal", async action => { setDecisions(decision()); render(<DecisionsPage />); expect(control.decide).not.toHaveBeenCalled(); fireEvent.click(screen.getByRole("button", { name: action === "accept" ? "Accept decision" : "Reject decision" })); await waitFor(() => expect(control.decide).toHaveBeenCalledWith("proposal", action)); });
  it("adopts a revision through supersession, not a fresh acceptance", async () => { setDecisions(decision("revision", { supersedes_id: "prior" })); render(<DecisionsPage />); fireEvent.click(screen.getByRole("button", { name: "Adopt revision" })); await waitFor(() => expect(control.decide).toHaveBeenCalledWith("revision", "supersede")); });
  it("blocks conflicting adoption actions while a decision request is pending", async () => {
    const pending = deferred<void>(); control.decide.mockReturnValueOnce(pending.promise); setDecisions(decision()); render(<DecisionsPage />);
    fireEvent.click(screen.getByRole("button", { name: "Accept decision" }));
    expect((screen.getByRole("button", { name: "Reject decision" }) as HTMLButtonElement).disabled).toBe(true);
    fireEvent.click(screen.getByRole("button", { name: "Reject decision" })); expect(control.decide).toHaveBeenCalledTimes(1);
    await act(async () => pending.resolve());
  });
  it.each([new Error("Adoption denied"), null])("keeps a rejected adoption proposed and retryable (%s)", async cause => {
    const rejected = Promise.reject(cause); void rejected.catch(() => undefined); control.decide.mockReturnValueOnce(rejected);
    setDecisions(decision()); render(<DecisionsPage />); fireEvent.click(screen.getByRole("button", { name: "Accept decision" }));
    expect((await screen.findByRole("alert")).textContent).toBe(cause instanceof Error ? cause.message : "Request failed");
    expect(screen.getByText("proposed", { exact: true })).toBeDefined(); expect((screen.getByRole("button", { name: "Accept decision" }) as HTMLButtonElement).disabled).toBe(false);
  });
  it.each(["accepted", "rejected", "superseded"] as const)("does not offer adoption controls on a %s record", status => { setDecisions(decision("closed", { status })); render(<DecisionsPage />); expect(screen.queryByRole("button", { name: "Accept decision" })).toBeNull(); expect(screen.queryByRole("button", { name: "Reject decision" })).toBeNull(); });
  it("does not offer adoption when a summary has no durable record ID", () => { setDecisions(decision()); delete control.snapshot.certificates[0].recordId; render(<DecisionsPage />); expect(screen.queryByRole("button", { name: "Accept decision" })).toBeNull(); });
  it("links persisted evidence and replay and falls back for user proposals", () => { setDecisions(decision(), decision("user", { run_id: null, project_id: null, evidence_ids: [], result_ids: [], rationale: "" })); render(<DecisionsPage />); expect(screen.getByRole("link", { name: "Inspect run" }).getAttribute("href")).toBe("/replay?run=run"); expect(screen.getAllByRole("link", { name: "Inspect evidence" }).map(n => n.getAttribute("href"))).toEqual(["/evidence?selected=supplied", "/evidence"]); expect(screen.getByText("No rationale returned in the summarized view.")).toBeDefined(); expect(screen.getByText("User proposal")).toBeDefined(); });
  it("exports the actual stored decision and releases the browser URL", async () => { setDecisions(decision()); const create = vi.fn<(blob: Blob) => string>().mockReturnValue("blob:fixture"), revoke = vi.fn(); vi.stubGlobal("URL", class extends URL { static createObjectURL = create; static revokeObjectURL = revoke; }); const click = vi.spyOn(HTMLAnchorElement.prototype, "click").mockImplementation(() => undefined); render(<DecisionsPage />); fireEvent.click(screen.getByRole("button", { name: "Export JSON" })); expect(create).toHaveBeenCalledWith(expect.any(Blob)); const blob = create.mock.calls[0][0] as Blob; const text = await new Promise<string>(resolve => { const reader = new FileReader(); reader.onload = () => resolve(String(reader.result)); reader.readAsText(blob); }); expect(JSON.parse(text)).toEqual(decision()); expect(click).toHaveBeenCalledOnce(); expect(revoke).toHaveBeenCalledWith("blob:fixture"); });
  it("does not create a download when only a summary was returned", () => { setDecisions(decision()); control.snapshot.records.decisions = []; const click = vi.spyOn(HTMLAnchorElement.prototype, "click").mockImplementation(() => undefined); render(<DecisionsPage />); fireEvent.click(screen.getByRole("button", { name: "Export JSON" })); expect(click).not.toHaveBeenCalled(); });
});
