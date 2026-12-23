// @vitest-environment jsdom
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { act, cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { WorkPage } from "@/features/work/work-page";
import { emptyBrief, type WorkRecord } from "@/types/work";

const work = vi.hoisted(() => ({ list: vi.fn(), get: vi.fn(), launch: vi.fn() }));
vi.mock("@/services/work", () => ({ workService: work }));
vi.mock("@/features/work/create-work-dialog", () => ({ CreateWorkButton: ({ label = "Create work" }: { label?: string }) => <button type="button">{label}</button> }));

const now = "2026-10-25T12:00:00Z";
const record = (id: string, patch: Partial<WorkRecord> = {}): WorkRecord => ({
  id, ref: `WRK-${id}`, kind: "task", title: `Work ${id}`, brief: { ...emptyBrief(), outcome: `Outcome ${id}`, criteria: ["Criterion A", "Criterion B"], priority: "high" },
  project_id: "proj-1", parent_id: null, prompt: `Frozen prompt ${id}`, created_by: "owner", created_at: now, run_id: null, status: "saved", ...patch,
} as WorkRecord);
let role = "operator";
const detail = () => screen.getByRole("region", { name: "Work details" });

beforeEach(() => {
  vi.resetAllMocks();
  role = "operator";
  vi.stubGlobal("fetch", vi.fn(async () => new Response(JSON.stringify({ role }), { status: 200 })));
  work.list.mockResolvedValue([record("1"), record("2", { kind: "input", title: "Vendor notes" }), record("3", { kind: "subtask", parent_id: "1", title: "Subtask three" })]);
  work.get.mockImplementation(async (id: string) => record(id));
  window.history.replaceState(null, "", "/work");
});
afterEach(() => { cleanup(); vi.unstubAllGlobals(); vi.useRealTimers(); });

describe("work inbox", () => {
  it("selects the first record and shows its immutable brief and frozen prompt", async () => {
    render(<WorkPage />);
    expect(await screen.findByRole("heading", { level: 2, name: "Work 1" }, { timeout: 5000 })).toBeDefined();
    expect(screen.getByText("Saved work · 3 loaded")).toBeDefined();
    expect(detail().textContent).toContain("Outcome 1");
    expect(detail().textContent).toContain("Criterion A\nCriterion B");
    expect(detail().textContent).toContain("Frozen prompt 1");
    expect(screen.getAllByText("high priority · internal")).toHaveLength(2);
    expect(screen.getByText("high priority · internal · linked subtask")).toBeDefined();
  });

  it("opens a linked record from ?selected= and keeps the URL in step", async () => {
    window.history.replaceState(null, "", "/work?selected=9");
    render(<WorkPage />);
    expect(await screen.findByRole("heading", { level: 2, name: "Work 9" }, { timeout: 5000 })).toBeDefined();
    fireEvent.click(screen.getByText("Vendor notes").closest("button")!);
    expect(window.location.search).toBe("?selected=2");
    expect(screen.getByText(/Saved as unverified supplied material/)).toBeDefined();
  });

  it("follows a global intake link while the inbox remains mounted", async () => {
    const view = render(<WorkPage linkedWorkID="" />);
    await screen.findByRole("heading", { level: 2, name: "Work 1" });
    window.history.replaceState(null, "", "/work?selected=newly-saved");
    view.rerender(<WorkPage linkedWorkID="newly-saved" />);
    expect(await screen.findByRole("heading", { level: 2, name: "Work newly-saved" })).toBeDefined();
    expect(detail().textContent).toContain("Frozen prompt newly-saved");
  });

  it("ignores an older linked-record response after a new navigation", async () => {
    let finish: (record: WorkRecord) => void = () => {};
    work.get.mockImplementation((id: string) => id === "older" ? new Promise<WorkRecord>((resolve) => { finish = resolve; }) : Promise.resolve(record(id)));
    window.history.replaceState(null, "", "/work?selected=older");
    const view = render(<WorkPage linkedWorkID="older" />);
    await waitFor(() => expect(work.get).toHaveBeenCalledWith("older"));
    window.history.replaceState(null, "", "/work?selected=newer");
    view.rerender(<WorkPage linkedWorkID="newer" />);
    await screen.findByRole("heading", { level: 2, name: "Work newer" });
    await act(async () => { finish(record("older")); });
    expect(screen.queryByRole("heading", { level: 2, name: "Work older" })).toBeNull();
    expect(detail().textContent).toContain("Frozen prompt newer");
  });

  it("filters by text and type, with distinct empty states", async () => {
    render(<WorkPage />);
    await screen.findByText("Vendor notes", {}, { timeout: 5000 });
    fireEvent.change(screen.getByRole("combobox", { name: "Work type filter" }), { target: { value: "input" } });
    expect(screen.queryByText("Work 1", { selector: "b" })).toBeNull();
    fireEvent.change(screen.getByRole("textbox", { name: "Search work" }), { target: { value: "no such work" } });
    expect(screen.getByRole("heading", { name: "No matching work" })).toBeDefined();
    cleanup();
    work.list.mockResolvedValue([]);
    render(<WorkPage />);
    expect(await screen.findByRole("heading", { name: "Start with a clear outcome" }, { timeout: 5000 })).toBeDefined();
  });

  it("launches a saved task once and links to its mission", async () => {
    work.launch.mockResolvedValue({ id: "run-77", session_id: "s", status: "completed", workflow_id: "w" });
    render(<WorkPage />);
    await screen.findByRole("heading", { level: 2, name: "Work 1" }, { timeout: 5000 });
    await waitFor(() => expect(screen.getByRole("button", { name: /Launch task/ })).toBeDefined());
    fireEvent.click(screen.getByRole("button", { name: /Launch task/ }));
    expect(await screen.findByRole("link", { name: /Open mission and result/ })).toBeDefined();
    expect(work.launch).toHaveBeenCalledWith("1");
    expect(screen.getByRole("link", { name: /Open mission and result/ }).getAttribute("href")).toBe("/missions?run=run-77");
    expect(screen.queryByRole("button", { name: /Launch task/ })).toBeNull();
  });

  it("shows a launch failure and never offers launch or creation to viewers", async () => {
    work.launch.mockRejectedValueOnce(new Error("Budget exhausted"));
    render(<WorkPage />);
    await screen.findByRole("heading", { level: 2, name: "Work 1" }, { timeout: 5000 });
    await waitFor(() => expect(screen.getByRole("button", { name: /Launch task/ })).toBeDefined());
    expect(screen.getByRole("button", { name: "Add subtask" })).toBeDefined();
    fireEvent.click(screen.getByRole("button", { name: /Launch task/ }));
    expect((await screen.findByRole("alert")).textContent).toBe("Budget exhausted");
    cleanup();
    role = "viewer";
    render(<WorkPage />);
    await screen.findByRole("heading", { level: 2, name: "Work 1" }, { timeout: 5000 });
    await waitFor(() => expect(fetch).toHaveBeenCalled());
    expect(screen.queryByRole("button", { name: /Launch task/ })).toBeNull();
    expect(screen.queryByRole("button", { name: "Create work" })).toBeNull();
  });

  it("polls a running mission every second until it finishes", async () => {
    work.list.mockResolvedValue([record("1", { run_id: "run-1", status: "running" })]);
    work.get.mockResolvedValueOnce(record("1", { run_id: "run-1", status: "running" })).mockResolvedValue(record("1", { run_id: "run-1", status: "completed" }));
    vi.useFakeTimers({ shouldAdvanceTime: true });
    render(<WorkPage />);
    await screen.findByText("Mission running", {}, { timeout: 5000 });
    await act(async () => { await vi.advanceTimersByTimeAsync(1000); });
    await act(async () => { await vi.advanceTimersByTimeAsync(1000); });
    expect(await screen.findByText("Mission completed")).toBeDefined();
    const calls = work.get.mock.calls.length;
    await act(async () => { await vi.advanceTimersByTimeAsync(3000); });
    expect(work.get.mock.calls.length).toBe(calls);
  });

  it("loads further pages and navigates to a subtask's parent", async () => {
    const page = Array.from({ length: 100 }, (_, i) => record(`p${i}`));
    page[1] = record("child", { kind: "subtask", parent_id: "1", title: "Child subtask" });
    work.list.mockResolvedValueOnce(page).mockResolvedValueOnce([record("extra", { title: "Older record" })]);
    render(<WorkPage />);
    await screen.findByText("Saved work · 100 loaded", {}, { timeout: 5000 });
    fireEvent.click(screen.getByText("Load more", { selector: "button" }));
    expect(await screen.findByText("Older record")).toBeDefined();
    expect(work.list).toHaveBeenLastCalledWith(100);
    expect(screen.queryByText("Load more", { selector: "button" })).toBeNull();
    fireEvent.click(screen.getByText("Child subtask").closest("button")!);
    fireEvent.click(screen.getByText("1", { selector: "button" }));
    expect(await screen.findByText("Work 1", { selector: "h2" })).toBeDefined();
  }, 20_000);

  it("reports load failures", async () => {
    work.list.mockRejectedValueOnce(new Error("Work store unavailable"));
    render(<WorkPage />);
    expect((await screen.findByRole("alert", {}, { timeout: 5000 })).textContent).toBe("Work store unavailable");
  });
});
