import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { FormEvent } from "react";
import { emptyBrief, type WorkRecord } from "@/types/work";

// A deterministic hook driver: preserve state/refs between renders, and run
// effect cleanup on dependency changes/unmount. No DOM or service calls occur.
const driver = vi.hoisted(() => ({ slots: [] as unknown[], cursor: 0, pending: [] as (() => void)[], cleanups: [] as (() => void)[] }));
const services = vi.hoisted(() => ({ listProjects: vi.fn(), listWork: vi.fn(), create: vi.fn() }));
vi.mock("react", () => ({
  useState(initial: unknown) {
    const index = driver.cursor++;
    if (!(index in driver.slots)) driver.slots[index] = initial;
    return [driver.slots[index], (value: unknown) => {
      driver.slots[index] = typeof value === "function" ? value(driver.slots[index]) : value;
    }];
  },
  useRef(initial: unknown) {
    const index = driver.cursor++;
    if (!(index in driver.slots)) driver.slots[index] = { current: initial };
    return driver.slots[index];
  },
  useEffect(effect: () => void | (() => void), deps: unknown[]) {
    const index = driver.cursor++;
    const previous = driver.slots[index] as unknown[] | undefined;
    if (!previous || deps.some((value, i) => !Object.is(value, previous[i]))) {
      driver.slots[index] = deps;
      driver.pending.push(() => {
        driver.cleanups[index]?.();
        driver.cleanups[index] = effect() || (() => {});
      });
    }
  },
}));
vi.mock("@/services/projects", () => ({ projectService: { list: services.listProjects } }));
vi.mock("@/services/work", () => ({ workService: { list: services.listWork, create: services.create } }));
import { useWorkIntake } from "@/features/work/use-work-intake";

function record(id: string, project = "selected", kind: WorkRecord["kind"] = "input"): WorkRecord {
  return { id, ref: id, kind, title: id, project_id: project, parent_id: null, brief: emptyBrief(), prompt: "", created_by: "owner", created_at: "2026-10-22T00:00:00Z", run_id: null, status: "draft" };
}
const event = { preventDefault: vi.fn() } as unknown as FormEvent;
function mount(parent?: WorkRecord) {
  const onSaved = vi.fn(), onClose = vi.fn();
  const options = { initialKind: "task" as const, projectID: "selected", parent, onSaved, onClose };
  const useIntakeRender = () => { driver.cursor = 0; return useWorkIntake(options); };
  return { render: useIntakeRender, onSaved, onClose };
}
const settle = async () => { await Promise.resolve(); await Promise.resolve(); };
function effects() { driver.pending.splice(0).forEach(run => run()); }

beforeEach(() => {
  driver.slots = []; driver.cursor = 0; driver.pending = []; driver.cleanups = [];
  vi.resetAllMocks();
  services.listProjects.mockResolvedValue({ projects: [], objectives: [], runs: [] });
  services.listWork.mockResolvedValue([]);
  vi.stubGlobal("window", { addEventListener: vi.fn(), removeEventListener: vi.fn() });
  vi.stubGlobal("requestAnimationFrame", vi.fn());
});
afterEach(() => { driver.cleanups.forEach(cleanup => cleanup()); vi.unstubAllGlobals(); });

describe("work intake safety and lifecycle", () => {
  it("requires measurable criteria and a nonblank title before advancing", async () => {
    const harness = mount(); let view = harness.render();
    view.setInput(old => ({ ...old, title: "Review" }));
    view = harness.render(); await view.submit(event);
    expect(harness.render()).toMatchObject({ step: 0, error: "Add at least one measurable success criterion." });
    view.setCriteria("  \n  "); await harness.render().submit(event);
    expect(harness.render().step).toBe(0);
    view.setCriteria("Evidence independently verified"); view.setInput(old => ({ ...old, title: "   " }));
    await harness.render().submit(event);
    expect(harness.render().error).toBe("Enter a work title.");
    expect(services.create).not.toHaveBeenCalled();
  });

  it("uses the parent's project and excludes foreign or non-input source records", async () => {
    const parent = record("parent", "parent-project", "task");
    services.listWork.mockResolvedValue([record("allowed", "parent-project"), record("foreign"), record("task", "parent-project", "task")]);
    const harness = mount(parent); harness.render(); effects(); await settle();
    const view = harness.render();
    expect(view.input).toMatchObject({ project_id: "parent-project", parent_id: "parent" });
    expect(view.selectedParent).toEqual(parent);
    expect(view.availableInputs.map(item => item.id)).toEqual(["allowed"]);
    expect(view.loading).toBe(false);
  });

  it("clears parent and source links when changing kind, and clears project for a new project", () => {
    const harness = mount(record("parent", "parent-project", "task"));
    let view = harness.render(); view.brief("input_ids", ["old-input"]);
    view = harness.render(); view.selectKind("project");
    expect(harness.render().input).toMatchObject({ kind: "project", project_id: "", parent_id: "", brief: { input_ids: [] } });
  });

  it("reuses the retry key for identical failed saves and changes it for edited content", async () => {
    services.create.mockRejectedValue(new Error("Connection interrupted"));
    const harness = mount(); const view = harness.render();
    view.setInput(old => ({ ...old, title: "  Verify release  " }));
    view.setCriteria("  Evidence saved  \n\nIndependent check"); view.changeStep(2);
    await harness.render().submit(event);
    expect(harness.render()).toMatchObject({ saving: false, error: "Connection interrupted" });
    await harness.render().submit(event);
    const first = services.create.mock.calls[0];
    expect(first[0]).toMatchObject({ title: "Verify release", brief: { criteria: ["Evidence saved", "Independent check"] } });
    expect(first[1]).toEqual(expect.any(String));
    expect(services.create.mock.calls[1][1]).toBe(first[1]);
    harness.render().brief("context", "New evidence");
    await harness.render().submit(event);
    expect(services.create.mock.calls[2][1]).not.toBe(first[1]);
    expect(harness.onSaved).not.toHaveBeenCalled();
  });

  it("rejects oversized multibyte briefs before saving", async () => {
    const harness = mount(); const view = harness.render();
    view.changeStep(2); view.brief("content", "界".repeat(6000));
    await harness.render().submit(event);
    expect(harness.render().error).toContain("larger than 16 KB");
    expect(services.create).not.toHaveBeenCalled();
  });

  it("saves inputs without task criteria and delivers the returned record", async () => {
    const saved = record("saved"); services.create.mockResolvedValue(saved);
    const harness = mount(); const view = harness.render();
    view.selectKind("input"); view.setInput(old => ({ ...old, title: "Evidence" }));
    view.setCriteria("stale task criterion"); view.changeStep(2);
    await harness.render().submit(event);
    expect(services.create.mock.calls[0][0].brief.criteria).toEqual([]);
    expect(harness.onSaved).toHaveBeenCalledExactlyOnceWith(saved);
  });

  it("requires discard for dirty drafts and prevents closing during an outstanding save", async () => {
    const harness = mount(); const view = harness.render(); view.close();
    expect(harness.onClose).toHaveBeenCalledTimes(1);
    view.setInput(old => ({ ...old, title: "Draft" }));
    harness.render().close(); expect(harness.render().discard).toBe(true);
    services.create.mockReturnValue(new Promise(() => {}));
    harness.render().changeStep(2); void harness.render().submit(event);
    expect(harness.render().saving).toBe(true);
    harness.render().close(); expect(harness.onClose).toHaveBeenCalledTimes(1);
  });

  it("reports loading failures without inventing available records", async () => {
    services.listWork.mockRejectedValue(new Error("Scope unavailable"));
    const harness = mount(); harness.render(); effects(); await settle();
    expect(harness.render()).toMatchObject({ loading: false, error: "Scope unavailable", records: [], availableInputs: [] });
    expect(services.create).not.toHaveBeenCalled();
  });

  it("ignores a late load result after unmount instead of overwriting disposed draft state", async () => {
    let resolveWork!: (records: WorkRecord[]) => void;
    services.listWork.mockReturnValue(new Promise<WorkRecord[]>(resolve => { resolveWork = resolve; }));
    const harness = mount(); harness.render(); effects();
    driver.cleanups.forEach(cleanup => cleanup());
    resolveWork([record("late")]); await settle();
    expect(harness.render()).toMatchObject({ loading: true, records: [], availableInputs: [] });
    expect(harness.onSaved).not.toHaveBeenCalled();
  });

  it("guards browser navigation only for a dirty draft and removes the guard when cleared", () => {
    const harness = mount(); harness.render(); effects();
    expect(window.addEventListener).not.toHaveBeenCalled();
    harness.render().brief("context", "Unsubmitted evidence"); harness.render(); effects();
    const listener = vi.mocked(window.addEventListener).mock.calls[0];
    expect(listener[0]).toBe("beforeunload");
    const preventDefault = vi.fn();
    (listener[1] as (event: { preventDefault: () => void }) => void)({ preventDefault });
    expect(preventDefault).toHaveBeenCalledOnce();
    harness.render().brief("context", ""); harness.render(); effects();
    expect(window.removeEventListener).toHaveBeenCalledWith("beforeunload", listener[1]);
  });
});
