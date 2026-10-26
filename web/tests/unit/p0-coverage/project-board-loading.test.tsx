// @vitest-environment jsdom
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { act, cleanup, renderHook } from "@testing-library/react";
import { useProjectBoard } from "@/features/projects/use-project-board";
import type { ProjectBoardSnapshot } from "@/services/project-board";
import { emptyBrief } from "@/types/work";
const service = vi.hoisted(() => vi.fn());
const selectProject = vi.hoisted(() => vi.fn());
vi.mock("@/services/project-board", () => ({ loadProjectBoard: service }));
vi.mock("@/hooks/use-control-plane", () => ({ useControlPlane: () => ({ selectProject }) }));
const now = "2026-10-24T12:00:00Z";
function board(id = "alpha"): ProjectBoardSnapshot {
  return { project: { id, ref: `PRJ-${id}`, owner_id: "owner", title: id, description: "", status: "active", project_type: "general", development_status: "testing", deployment_status: "not_deployed", version: "1", repository_url: "", application_url: "", logs_url: "", created_at: now, updated_at: now }, objectives: [], work: [], runs: [], jobs: [], decisions: [], approvals: [], deviceJobs: [], usage: { orchestration: { orchestrator: "Rori", workflow_engine: "Temporal", workflow_types: [], openclaw: false, hermes: false }, totals: { input_tokens: 10, output_tokens: 5, total_tokens: 15, estimated_cost_usd: 0.1, unpriced_input_tokens: 2, unpriced_output_tokens: 3 }, runs: [], models: [], rate_card: "test", cost_note: "estimates" } };
}
function deferred<T>() { let resolve!: (value: T) => void, reject!: (reason: unknown) => void; const promise = new Promise<T>((ok, fail) => { resolve = ok; reject = fail; }); return { promise, resolve, reject }; }
const mount = (id = "alpha") => renderHook(({ id }) => useProjectBoard(id), { initialProps: { id } });
const pump = async () => { await act(async () => { await vi.advanceTimersByTimeAsync(0); }); };
const initialize = async () => { const hook = mount(); await pump(); return hook; };
beforeEach(() => { vi.useFakeTimers(); vi.resetAllMocks(); service.mockImplementation(async (id: string) => board(id)); vi.stubGlobal("requestAnimationFrame", (callback: FrameRequestCallback) => window.setTimeout(() => callback(0), 0)); vi.stubGlobal("cancelAnimationFrame", (id: number) => window.clearTimeout(id)); });
afterEach(() => { cleanup(); vi.unstubAllGlobals(); vi.useRealTimers(); });

describe("project board request lifetime and project identity", () => {
  it("starts empty and loads only the requested project", async () => {
    const hook = mount(); expect(hook.result.current.board).toBeNull(); expect(hook.result.current.loading).toBe(true);
    await pump(); expect(service).toHaveBeenCalledWith("alpha"); expect(hook.result.current.board?.project.id).toBe("alpha"); expect(hook.result.current.loading).toBe(false);
  });
  it("hides the previous project's records immediately when the project changes", async () => {
    const hook = await initialize(), pending = deferred<ProjectBoardSnapshot>(); service.mockReturnValueOnce(pending.promise);
    hook.rerender({ id: "beta" }); expect(hook.result.current.board).toBeNull(); expect(hook.result.current.allItems).toEqual([]); expect(hook.result.current.loading).toBe(true);
    await pump(); await act(async () => { pending.resolve(board("beta")); }); expect(hook.result.current.board?.project.id).toBe("beta");
  });
  it("does not replace the new project with a late response for the old one", async () => {
    const old = deferred<ProjectBoardSnapshot>(); service.mockReturnValueOnce(old.promise);
    const hook = mount(); await pump(); hook.rerender({ id: "beta" }); await pump();
    expect(hook.result.current.board?.project.id).toBe("beta");
    await act(async () => { old.resolve(board("alpha")); }); expect(hook.result.current.board?.project.id).toBe("beta");
  });
  it("does not show an old project's delayed error on the new project", async () => {
    const old = deferred<ProjectBoardSnapshot>(); service.mockReturnValueOnce(old.promise);
    const hook = mount(); await pump(); hook.rerender({ id: "beta" }); await pump();
    await act(async () => { old.reject(new Error("Alpha inaccessible")); }); expect(hook.result.current.error).toBe(""); expect(hook.result.current.board?.project.id).toBe("beta");
  });
  it("clears a previous project's visible failure before the next project loads", async () => {
    service.mockRejectedValueOnce(new Error("Alpha denied")); const hook = await initialize(); expect(hook.result.current.error).toBe("Alpha denied");
    hook.rerender({ id: "beta" }); expect(hook.result.current.error).toBe(""); await pump(); expect(hook.result.current.board?.project.id).toBe("beta");
  });
  it("does not publish a mismatched project response", async () => {
    service.mockResolvedValueOnce(board("foreign")); const hook = await initialize();
    expect(hook.result.current.board).toBeNull(); expect(hook.result.current.error).toMatch(/project.*match/i); expect(hook.result.current.loading).toBe(false);
  });
  it("keeps the most recent manual refresh when an older poll finishes later", async () => {
    const hook = await initialize(), old = deferred<ProjectBoardSnapshot>(); service.mockReturnValueOnce(old.promise);
    await act(async () => { await vi.advanceTimersByTimeAsync(5000); });
    const latest = board(); latest.project.title = "Latest saved record"; service.mockResolvedValueOnce(latest);
    await act(() => hook.result.current.load()); await act(async () => { old.resolve(board()); });
    expect(hook.result.current.board?.project.title).toBe("Latest saved record");
  });
  it.each([new Error("Read denied"), null])("retains only the current project's saved board on refresh failure (%s)", async cause => {
    const hook = await initialize(); service.mockRejectedValueOnce(cause); await act(() => hook.result.current.load());
    expect(hook.result.current.board?.project.id).toBe("alpha"); expect(hook.result.current.loading).toBe(false);
    expect(hook.result.current.error).toBe(cause instanceof Error ? cause.message : "Could not load project board");
    await act(() => hook.result.current.load()); expect(hook.result.current.error).toBe("");
  });
  it("stops polling and discards an in-flight response on unmount", async () => {
    const old = deferred<ProjectBoardSnapshot>(); service.mockReturnValueOnce(old.promise); const hook = mount(); await pump(); hook.unmount();
    await act(async () => { old.resolve(board()); await vi.advanceTimersByTimeAsync(15000); }); expect(service).toHaveBeenCalledTimes(1);
  });
  it("does not allow a retained load callback for an old project to start a new request", async () => {
    const hook = await initialize(), oldLoad = hook.result.current.load;
    hook.rerender({ id: "beta" }); await pump(); const count = service.mock.calls.length;
    await act(() => oldLoad()); expect(service).toHaveBeenCalledTimes(count); expect(hook.result.current.board?.project.id).toBe("beta");
  });
  it("derives the board and usage from saved records, and filters without mutating them", async () => {
    const saved = board(); saved.work = [{ id: "task", ref: "WRK-23", kind: "task", project_id: "alpha", parent_id: null, title: "Verify backup", brief: { ...emptyBrief(), outcome: "Restore independently" }, prompt: "", created_by: "owner", created_at: now, run_id: null, status: "draft" }];
    saved.objectives = [{ id: "outcome", ref: "OBJ-1", project_id: "alpha", title: "Completed outcome", description: "", status: "completed", created_at: now, updated_at: now }];
    const frozen = structuredClone(saved); service.mockResolvedValueOnce(saved); const hook = await initialize();
    expect(hook.result.current.counts).toMatchObject({ planned: 1, done: 1, approval: 0, active: 0, blocked: 0 });
    expect(hook.result.current.completion).toBe(50); expect(hook.result.current.finished).toBe(1); expect(hook.result.current.unpriced).toBe(5);
    act(() => hook.result.current.setQuery("  wrk-23  ")); expect(hook.result.current.items.map(i => i.id)).toEqual(["task"]);
    act(() => hook.result.current.setQuery("nonexistent")); expect(hook.result.current.items).toEqual([]);
    act(() => hook.result.current.setQuery("")); expect(hook.result.current.items).toHaveLength(2); expect(saved).toEqual(frozen);
  });
});
