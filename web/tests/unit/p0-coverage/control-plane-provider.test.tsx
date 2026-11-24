// @vitest-environment jsdom
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { act, cleanup, renderHook } from "@testing-library/react";
import type { ReactNode } from "react";
import { ControlPlaneProvider, snapshotPollDelay, useControlPlane } from "@/hooks/use-control-plane";
import { emptyControlPlaneSnapshot } from "@/services/empty-control-plane";
import type { BackendProjectRecord, BackendRunRecord } from "@/types/control-plane";

const backend = vi.hoisted(() => ({ getSnapshot: vi.fn(), cancelRun: vi.fn(), resumeRun: vi.fn(), decide: vi.fn(), proposeDecision: vi.fn(), actOnApproval: vi.fn(), launchMission: vi.fn(), dispatchDeviceJob: vi.fn(), cancelDeviceJob: vi.fn(), updateDevice: vi.fn() }));
const readiness = vi.hoisted(() => vi.fn());
vi.mock("@/services/browser-control-plane", () => ({ browserControlPlaneService: backend }));
vi.mock("@/services/readiness", () => ({ fetchReadiness: readiness }));
const project = (id: string) => ({ id, title: id, status: "active" } as BackendProjectRecord);
function snapshot(ids = ["p1", "p2"]) {
  const data = emptyControlPlaneSnapshot();
  data.backendStatus = "healthy"; data.fetchedAt = "2026-10-24T12:00:00Z";
  data.records.projects = ids.map(project);
  return data;
}
function deferred<T>() {
  let resolve!: (value: T) => void, reject!: (reason: unknown) => void;
  const promise = new Promise<T>((ok, fail) => { resolve = ok; reject = fail; });
  return { promise, resolve, reject };
}
const mount = () => renderHook(useControlPlane, { wrapper: ({ children }: { children: ReactNode }) => <ControlPlaneProvider>{children}</ControlPlaneProvider> });
const initialize = async () => { const hook = mount(); await act(async () => { await vi.advanceTimersByTimeAsync(0); }); return hook; };

beforeEach(() => {
  vi.useFakeTimers(); vi.resetAllMocks(); localStorage.clear();
  backend.getSnapshot.mockResolvedValue(snapshot());
  readiness.mockResolvedValue({ status: "ready", checks: [], generated_at: "2026-10-24T12:00:00Z" });
});
afterEach(() => { cleanup(); vi.restoreAllMocks(); vi.useRealTimers(); });

describe("actual rendered control-plane provider", () => {
  it("starts empty and connecting, then publishes only the saved backend snapshot", async () => {
    const hook = mount();
    expect(hook.result.current.loading).toBe(true);
    expect(hook.result.current.snapshot.records.projects).toEqual([]);
    expect(hook.result.current.snapshot.backendStatus).toBe("connecting");
    await act(async () => { await vi.advanceTimersByTimeAsync(0); });
    expect(hook.result.current.snapshot).toEqual(snapshot());
    expect(hook.result.current.loading).toBe(false);
    expect(hook.result.current.readiness?.status).toBe("ready");
  });

  it("reports first-load failure with no invented agents and recovers on refresh", async () => {
    backend.getSnapshot.mockRejectedValueOnce(new Error("Database unavailable"));
    const hook = await initialize();
    expect(hook.result.current.error).toBe("Database unavailable");
    expect(hook.result.current.snapshot.backendStatus).toBe("unavailable");
    expect(hook.result.current.snapshot.agents).toEqual([]);
    await act(() => hook.result.current.refresh());
    expect(hook.result.current.error).toBeNull();
    expect(hook.result.current.snapshot.backendStatus).toBe("healthy");
  });

  it("preserves saved records but marks them unavailable during a later outage", async () => {
    const hook = await initialize();
    backend.getSnapshot.mockRejectedValueOnce("offline");
    await act(() => hook.result.current.refresh());
    expect(hook.result.current.error).toBe("Backend unavailable");
    expect(hook.result.current.snapshot.records.projects).toHaveLength(2);
    expect(hook.result.current.snapshot.backendStatus).toBe("unavailable");
    act(() => hook.result.current.dismissError());
    expect(hook.result.current.error).toBeNull();
    expect(hook.result.current.snapshot.backendStatus).toBe("unavailable");
  });

  it("restores only a project that still belongs to the returned workspace", async () => {
    localStorage.setItem("jarvis:project-scope", "foreign");
    const hook = await initialize(); expect(hook.result.current.selectedProject).toBeNull();
    act(() => hook.result.current.selectProject("p2"));
    expect(localStorage.getItem("jarvis:project-scope")).toBe("p2");
    expect(hook.result.current.selectedProject?.id).toBe("p2");
    localStorage.setItem("jarvis:project-scope", "p1");
    await act(() => hook.result.current.refresh());
    expect(hook.result.current.selectedProjectID).toBe("p2");
    backend.getSnapshot.mockResolvedValue(snapshot(["p1"]));
    await act(() => hook.result.current.refresh());
    expect(hook.result.current.selectedProjectID).toBe("p1");
    act(() => hook.result.current.selectProject(""));
    expect(localStorage.getItem("jarvis:project-scope")).toBeNull();
  });

  it("loads the persisted project after a new mount", async () => {
    localStorage.setItem("jarvis:project-scope", "p2");
    const hook = await initialize(); expect(hook.result.current.selectedProject?.id).toBe("p2");
    hook.unmount(); const next = await initialize();
    expect(next.result.current.selectedProjectID).toBe("p2");
  });

  it("keeps project scope usable when browser storage is disabled", async () => {
    vi.spyOn(Storage.prototype, "getItem").mockImplementation(() => { throw new Error("disabled"); });
    vi.spyOn(Storage.prototype, "setItem").mockImplementation(() => { throw new Error("disabled"); });
    vi.spyOn(Storage.prototype, "removeItem").mockImplementation(() => { throw new Error("disabled"); });
    const hook = await initialize(); act(() => hook.result.current.selectProject("p1"));
    expect(hook.result.current.selectedProject?.id).toBe("p1");
    act(() => hook.result.current.selectProject("")); expect(hook.result.current.selectedProject).toBeNull();
  });

  it("polls at separate intervals and releases all timers on unmount", async () => {
    const hook = await initialize();
    await act(async () => { await vi.advanceTimersByTimeAsync(30000); });
    expect(backend.getSnapshot).toHaveBeenCalledTimes(7); expect(readiness).toHaveBeenCalledTimes(2);
    hook.unmount(); await act(async () => { await vi.advanceTimersByTimeAsync(30000); });
    expect(backend.getSnapshot).toHaveBeenCalledTimes(7); expect(readiness).toHaveBeenCalledTimes(2);
  });

  it("backs off while the backend keeps failing and returns to 5 s after one success", async () => {
    expect([0, 1, 2, 3, 4, 5, 9].map(snapshotPollDelay)).toEqual([5000, 5000, 10_000, 20_000, 40_000, 60_000, 60_000]);
    backend.getSnapshot.mockRejectedValue(new Error("down"));
    await initialize();
    // Failures at 0 s and 5 s, then waits of 10 s and 20 s: calls at 0, 5, 15, 35.
    await act(async () => { await vi.advanceTimersByTimeAsync(34_000); });
    expect(backend.getSnapshot).toHaveBeenCalledTimes(3);
    await act(async () => { await vi.advanceTimersByTimeAsync(1_000); });
    expect(backend.getSnapshot).toHaveBeenCalledTimes(4);
    backend.getSnapshot.mockResolvedValue(snapshot());
    await act(async () => { await vi.advanceTimersByTimeAsync(40_000); });
    expect(backend.getSnapshot).toHaveBeenCalledTimes(5);
    await act(async () => { await vi.advanceTimersByTimeAsync(5_000); });
    expect(backend.getSnapshot).toHaveBeenCalledTimes(6);
  });

  it("stops polling in a hidden tab and catches up when it is shown", async () => {
    const visibility = vi.spyOn(document, "visibilityState", "get").mockReturnValue("visible");
    await initialize();
    expect(backend.getSnapshot).toHaveBeenCalledTimes(1);
    visibility.mockReturnValue("hidden"); document.dispatchEvent(new Event("visibilitychange"));
    await act(async () => { await vi.advanceTimersByTimeAsync(60_000); });
    expect(backend.getSnapshot).toHaveBeenCalledTimes(1);
    expect(readiness).toHaveBeenCalledTimes(1);
    visibility.mockReturnValue("visible");
    await act(async () => { document.dispatchEvent(new Event("visibilitychange")); await vi.advanceTimersByTimeAsync(0); });
    expect(backend.getSnapshot).toHaveBeenCalledTimes(2);
    expect(readiness).toHaveBeenCalledTimes(2);
    await act(async () => { await vi.advanceTimersByTimeAsync(5_000); });
    expect(backend.getSnapshot).toHaveBeenCalledTimes(3);
  });

  it("keeps readiness errors separate from snapshot health and clears them after recovery", async () => {
    readiness.mockRejectedValueOnce(new Error("Readiness denied"));
    const hook = await initialize();
    expect(hook.result.current.readinessError).toBe("Readiness denied");
    expect(hook.result.current.error).toBeNull();
    await act(() => hook.result.current.refreshReadiness());
    expect(hook.result.current.readinessError).toBeNull();
    readiness.mockRejectedValueOnce("offline");
    await act(() => hook.result.current.refreshReadiness());
    expect(hook.result.current.readinessError).toBe("Readiness check unavailable");
  });

  it("does not replace a newer snapshot with a late older response", async () => {
    const hook = await initialize(), stale = deferred<ReturnType<typeof snapshot>>();
    backend.getSnapshot.mockReturnValueOnce(stale.promise).mockResolvedValueOnce(snapshot(["new"]));
    let old!: Promise<void>;
    act(() => { old = hook.result.current.refresh(); });
    await act(() => hook.result.current.refresh());
    await act(async () => { stale.resolve(snapshot(["old"])); await old; });
    expect(hook.result.current.snapshot.records.projects.map(p => p.id)).toEqual(["new"]);
  });

  it("does not mark a newer healthy connection offline when an older poll fails late", async () => {
    const hook = await initialize(), stale = deferred<ReturnType<typeof snapshot>>();
    backend.getSnapshot.mockReturnValueOnce(stale.promise).mockResolvedValueOnce(snapshot());
    let old!: Promise<void>; act(() => { old = hook.result.current.refresh(); });
    await act(() => hook.result.current.refresh());
    await act(async () => { stale.reject(new Error("old failure")); await old; });
    expect(hook.result.current.snapshot.backendStatus).toBe("healthy");
    expect(hook.result.current.error).toBeNull();
  });

  it("keeps readiness from an older poll from replacing a newer check", async () => {
    const hook = await initialize(), stale = deferred<{ status: string; checks: never[]; generated_at: string }>();
    readiness.mockReturnValueOnce(stale.promise).mockResolvedValueOnce({ status: "ready", checks: [], generated_at: "new" });
    let old!: Promise<void>; act(() => { old = hook.result.current.refreshReadiness(); });
    await act(() => hook.result.current.refreshReadiness());
    await act(async () => { stale.resolve({ status: "blocked", checks: [], generated_at: "old" }); await old; });
    expect(hook.result.current.readiness?.generated_at).toBe("new");
  });

  it("ignores a readiness failure belonging to an older poll", async () => {
    const hook = await initialize(), stale = deferred<unknown>();
    readiness.mockReturnValueOnce(stale.promise).mockResolvedValueOnce({ status: "ready", checks: [], generated_at: "new" });
    let old!: Promise<void>; act(() => { old = hook.result.current.refreshReadiness(); });
    await act(() => hook.result.current.refreshReadiness());
    await act(async () => { stale.reject(new Error("old readiness failure")); await old; });
    expect(hook.result.current.readinessError).toBeNull();
  });

  it("does not access browser project storage after an in-flight refresh is unmounted", async () => {
    const hook = await initialize(), stale = deferred<ReturnType<typeof snapshot>>();
    backend.getSnapshot.mockReturnValueOnce(stale.promise); let pending!: Promise<void>;
    act(() => { pending = hook.result.current.refresh(); });
    hook.unmount(); const storage = vi.spyOn(Storage.prototype, "getItem");
    await act(async () => { stale.resolve(snapshot(["late"])); await pending; });
    expect(storage).not.toHaveBeenCalled();
  });

  it("keeps initial loading pending until the latest overlapping request finishes", async () => {
    const first = deferred<ReturnType<typeof snapshot>>(), latest = deferred<ReturnType<typeof snapshot>>();
    backend.getSnapshot.mockReturnValueOnce(first.promise).mockReturnValueOnce(latest.promise);
    const hook = mount(); await act(async () => { await vi.advanceTimersByTimeAsync(0); });
    let pending!: Promise<void>; act(() => { pending = hook.result.current.refresh(); });
    await act(async () => { first.resolve(snapshot(["old"])); });
    expect(hook.result.current.loading).toBe(true); expect(hook.result.current.snapshot.records.projects).toEqual([]);
    await act(async () => { latest.resolve(snapshot(["new"])); await pending; });
    expect(hook.result.current.loading).toBe(false); expect(hook.result.current.snapshot.records.projects[0].id).toBe("new");
  });

  it("does not stack periodic requests while an observation is pending and recovers after its deadline", async () => {
    const recovery = deferred<ReturnType<typeof snapshot>>();
    backend.getSnapshot.mockReturnValueOnce(new Promise(() => {})).mockReturnValueOnce(recovery.promise);
    const hook = await initialize();
    const signal = backend.getSnapshot.mock.calls[0][0] as AbortSignal;
    await act(async () => { await vi.advanceTimersByTimeAsync(15_000); });
    expect(backend.getSnapshot).toHaveBeenCalledTimes(1);
    expect(signal.aborted).toBe(false);
    await act(async () => { await vi.advanceTimersByTimeAsync(5_000); });
    expect(signal.aborted).toBe(true);
    expect(hook.result.current.loading).toBe(false);
    expect(hook.result.current.snapshot.backendStatus).toBe("unavailable");
    expect(hook.result.current.error).toContain("timed out");
    await act(async () => { await vi.advanceTimersByTimeAsync(5_000); });
    expect(backend.getSnapshot).toHaveBeenCalledTimes(2);
    await act(async () => { recovery.resolve(snapshot()); });
    expect(hook.result.current.snapshot.backendStatus).toBe("healthy");
    expect(hook.result.current.error).toBeNull();
  });

  it("aborts superseded I/O without canceling the independent readiness request", async () => {
    const hook = await initialize();
    backend.getSnapshot.mockReturnValueOnce(new Promise(() => {}));
    readiness.mockReturnValueOnce(new Promise(() => {}));
    let old!: Promise<void>, check!: Promise<void>;
    act(() => { old = hook.result.current.refresh(); check = hook.result.current.refreshReadiness(); });
    const signal = backend.getSnapshot.mock.calls.at(-1)![0] as AbortSignal;
    const readinessSignal = readiness.mock.calls.at(-1)![0] as AbortSignal;
    await act(() => hook.result.current.refresh());
    await old;
    expect(signal.aborted).toBe(true);
    expect(readinessSignal.aborted).toBe(false);
    expect(hook.result.current.error).toBeNull();
    hook.unmount(); await check;
    expect(readinessSignal.aborted).toBe(true);
  });

  it("aborts both observations on unmount and never restarts work after teardown", async () => {
    backend.getSnapshot.mockReturnValueOnce(new Promise(() => {}));
    readiness.mockReturnValueOnce(new Promise(() => {}));
    const hook = await initialize();
    const refresh = hook.result.current.refresh;
    const snapshotSignal = backend.getSnapshot.mock.calls[0][0] as AbortSignal;
    const readinessSignal = readiness.mock.calls[0][0] as AbortSignal;
    hook.unmount();
    expect(snapshotSignal.aborted).toBe(true); expect(readinessSignal.aborted).toBe(true);
    await refresh();
    expect(backend.getSnapshot).toHaveBeenCalledTimes(1);
    expect(vi.getTimerCount()).toBe(0);
  });

  it("stops only active runs and reports partial cancellation without false success", async () => {
    const saved = snapshot();
    saved.records.runs = ["queued", "running", "waiting_provider", "completed", "failed", "canceled"].map((status, i) => ({ id: `run-${i}`, status } as BackendRunRecord));
    backend.getSnapshot.mockResolvedValue(saved);
    backend.cancelRun.mockImplementation((id: string) => id === "run-1" ? Promise.reject(new Error("denied")) : Promise.resolve());
    const hook = await initialize(); let stopped = -1;
    await act(async () => { stopped = await hook.result.current.stopAllRuns(); });
    expect(stopped).toBe(2);
    expect(backend.cancelRun.mock.calls).toEqual([["run-0"], ["run-1"], ["run-2"]]);
    expect(hook.result.current.error).toBe("1 of 3 runs could not be stopped; try again.");
  });

  it("handles an empty stop request without sending a cancellation", async () => {
    const hook = await initialize(); let stopped = -1;
    await act(async () => { stopped = await hook.result.current.stopAllRuns(); });
    expect(stopped).toBe(0); expect(backend.cancelRun).not.toHaveBeenCalled();
  });

  const mutations = [
    ["cancelRun", ["run"], "Cancellation failed"], ["resumeRun", ["run"], "Resume failed"],
    ["decide", ["decision", "accept"], "Decision update failed"],
    ["actOnApproval", ["approval", "deny"], "Approval update failed"],
    ["cancelDeviceJob", ["job"], "Device cancellation failed"],
    ["updateDevice", ["device", "suspended"], "Device update failed"],
  ] as const;
  it.each(mutations)("delegates %s with exact arguments then refreshes durable records", async (method, args) => {
    const hook = await initialize();
    await act(async () => { await Reflect.apply(hook.result.current[method], null, args); });
    expect(backend[method]).toHaveBeenCalledWith(...args); expect(backend.getSnapshot).toHaveBeenCalledTimes(2);
  });
  it.each(mutations)("surfaces %s denial and does not refresh as if it succeeded", async (method, args, fallback) => {
    const hook = await initialize(); backend[method].mockRejectedValueOnce(new Error("Not authorized"));
    await act(async () => { await Reflect.apply(hook.result.current[method], null, args); });
    expect(hook.result.current.error).toBe("Not authorized"); expect(backend.getSnapshot).toHaveBeenCalledTimes(1);
    backend[method].mockRejectedValueOnce("denied");
    await act(async () => { await Reflect.apply(hook.result.current[method], null, args); });
    expect(hook.result.current.error).toBe(fallback);
  });

  const submissions = [
    ["proposeDecision", { title: "Proposal", recommendation: "Review", rationale: "Evidence", project_id: "p1", evidence_ids: ["ev"], result_ids: ["res"] }, undefined, "Decision proposal failed"],
    ["launchMission", { title: "Mission", message: "Review", project_id: "p1" }, { id: "run", session_id: "session", status: "queued", workflow_id: "workflow" }, "Mission submission failed"],
    ["dispatchDeviceJob", { device_id: "device", action: "system_info", input: {}, timeout_seconds: 60 }, { id: "job", status: "queued" }, "Device job submission failed"],
  ] as const;
  it.each(submissions)("returns the saved result from %s without inventing completion", async (method, input, output) => {
    const hook = await initialize(); backend[method].mockResolvedValueOnce(output); let actual: unknown;
    await act(async () => { actual = await Reflect.apply(hook.result.current[method], null, [input]); });
    expect(backend[method]).toHaveBeenCalledWith(input); expect(actual).toEqual(output);
    expect(backend.getSnapshot).toHaveBeenCalledTimes(2);
  });
  it.each(submissions)("throws %s errors back to the form and keeps the durable snapshot", async (method, input, _output, fallback) => {
    const hook = await initialize(); backend[method].mockRejectedValueOnce(new Error("Rate limited"));
    await act(async () => { await expect(Reflect.apply(hook.result.current[method], null, [input])).rejects.toThrow("Rate limited"); });
    expect(hook.result.current.error).toBe("Rate limited");
    backend[method].mockRejectedValueOnce(null);
    await act(async () => { await expect(Reflect.apply(hook.result.current[method], null, [input])).rejects.toThrow(fallback); });
    expect(hook.result.current.error).toBe(fallback); expect(backend.getSnapshot).toHaveBeenCalledTimes(1);
  });

  it("rejects consumers outside the provider", () => {
    const error = vi.spyOn(console, "error").mockImplementation(() => {});
    expect(() => renderHook(useControlPlane)).toThrow("within ControlPlaneProvider"); error.mockRestore();
  });
});
