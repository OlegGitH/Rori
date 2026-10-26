import { describe, expect, it } from "vitest";
import { boardSeverity, projectBoardItems } from "@/features/projects/project-board-model";
import type { ProjectBoardSnapshot } from "@/services/project-board";
import { emptyBrief, type WorkRecord } from "@/types/work";

const now = "2026-10-22T12:00:00Z";
function work(status: string): WorkRecord {
  return { id: "work", ref: "WRK-1", kind: "task", title: "Verify backup", project_id: "selected", parent_id: null, brief: { ...emptyBrief(), outcome: "Restore verified" }, prompt: "", created_by: "owner", created_at: now, run_id: null, status };
}
function board(): ProjectBoardSnapshot {
  return {
    project: { id: "selected", ref: "PRJ-1", owner_id: "owner", title: "Console", description: "", status: "active", project_type: "general", development_status: "testing", deployment_status: "not_deployed", version: "1", repository_url: "", application_url: "", logs_url: "", created_at: now, updated_at: now },
    objectives: [], work: [], runs: [], jobs: [], decisions: [], approvals: [], deviceJobs: [],
    usage: { orchestration: { orchestrator: "Rori", workflow_engine: "Temporal", workflow_types: [], openclaw: false, hermes: false }, totals: { input_tokens: 0, output_tokens: 0, total_tokens: 0, estimated_cost_usd: 0, unpriced_input_tokens: 0, unpriced_output_tokens: 0 }, runs: [], models: [], rate_card: "test", cost_note: "test" },
  };
}

describe("board work lifecycle and authority", () => {
  it.each([
    ["draft", "planned", "inactive"], ["unrecognized_future_status", "planned", "inactive"],
    ["queued", "active", "warning"], ["dispatched", "active", "warning"], ["running", "active", "warning"],
    ["waiting_provider", "active", "elevated"], ["cancel_requested", "active", "elevated"],
    ["proposed", "approval", "restricted"], ["pending", "approval", "restricted"], ["approval_required", "approval", "restricted"],
    ["completed", "done", "safe"], ["accepted", "done", "safe"], ["superseded", "done", "safe"],
    ["failed", "blocked", "critical"], ["canceled", "blocked", "critical"], ["rejected", "blocked", "critical"], ["denied", "blocked", "critical"],
  ])("classifies %s without promoting unfinished work to completion", (status, column, severity) => {
    const snapshot = board(); snapshot.work = [work(status)];
    expect(projectBoardItems(snapshot)[0]).toMatchObject({ id: "work", status, column });
    expect(boardSeverity(status)).toBe(severity);
  });

  it("keeps proposed decisions gated until an explicit accepted record exists", () => {
    const snapshot = board();
    const proposal: ProjectBoardSnapshot["decisions"][number] = { id: "proposal", ref: "DEC-1", project_id: "selected", run_id: "run", title: "Deploy", recommendation: "Approve release", rationale: "Test evidence", status: "proposed", supersedes_id: null, accepted_at: null, created_at: now, updated_at: now, evidence_ids: [], result_ids: [] };
    snapshot.decisions = [proposal, { ...proposal, id: "accepted", status: "accepted", accepted_at: now }, { ...proposal, id: "rejected", status: "rejected", run_id: null }];
    const items = projectBoardItems(snapshot);
    expect(items.find(item => item.id === "proposal")).toMatchObject({ column: "approval", orchestration: "Rori proposal", secondaryHref: "/replay?run=run" });
    expect(items.find(item => item.id === "accepted")?.column).toBe("done");
    expect(items.find(item => item.id === "rejected")).toMatchObject({ column: "blocked", orchestration: "Owner record", secondaryHref: undefined });
    expect(proposal.status).toBe("proposed");
  });

  it("counts linked missions once while retaining unlinked failures and execution links", () => {
    const snapshot = board(); snapshot.work = [{ ...work("running"), run_id: "linked" }];
    const run: ProjectBoardSnapshot["runs"][number] = { id: "linked", session_id: "session", project_id: "selected", objective_id: null, status: "running", message: "Verify backup", answer: "", error: "", workflow_id: "workflow", created_at: now };
    snapshot.runs = [run, { ...run, id: "direct", status: "failed", error: "Provider unavailable", updated_at: "2026-10-22T13:00:00Z" }];
    const before = structuredClone(snapshot);
    const items = projectBoardItems(snapshot);
    expect(items.map(item => item.id)).toEqual(["direct", "work"]);
    expect(items[0]).toMatchObject({ kind: "mission", column: "blocked", detail: "Provider unavailable", href: "/missions?run=direct", secondaryHref: "/traces?run=direct" });
    expect(items[1]).toMatchObject({ kind: "task", runID: "linked", secondaryHref: "/missions?run=linked" });
    expect(snapshot).toEqual(before);
  });

  it("distinguishes saved input provenance, unlaunched tasks and objectives from running missions", () => {
    const snapshot = board();
    snapshot.work = [{ ...work("draft"), kind: "input", brief: { ...emptyBrief(), source: "Supplied log", outcome: "Not a task outcome" } }];
    snapshot.objectives = [{ id: "objective", ref: "OBJ-1", project_id: "selected", title: "Reliability", description: "", status: "active", created_at: now, updated_at: now }];
    const items = projectBoardItems(snapshot);
    expect(items.find(item => item.id === "work")).toMatchObject({ detail: "Supplied log", column: "planned", orchestration: "Not launched", runID: undefined, secondaryHref: undefined });
    expect(items.find(item => item.id === "objective")).toMatchObject({ column: "planned", orchestration: "Project plan" });
    expect(items.some(item => item.kind === "mission")).toBe(false);
  });
});
