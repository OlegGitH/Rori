// @vitest-environment jsdom
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { ExecutionBatchesPage } from "@/features/work/execution-batches-page";
import type { BatchCandidate, ExecutionBatch } from "@/types/execution-batches";

const batches = vi.hoisted(() => ({ list: vi.fn(), eligible: vi.fn(), create: vi.fn(), control: vi.fn() }));
vi.mock("@/services/execution-batches", () => ({ executionBatchService: batches }));

const now = "2026-10-25T12:00:00Z";
const candidate = (id: string, project: string | null = "p1", title = "Rori"): BatchCandidate => ({ id, ref: `WRK-${id}`, title: `Task ${id}`, project_id: project, project_title: title });
const batch = (id: string, patch: Partial<ExecutionBatch> = {}): ExecutionBatch => ({
  id, title: `Queue ${id}`, mode: "chunk", hours: 0, concurrency: 1, pause_on_failure: true, status: "paused", created_by: "owner", started_at: null, deadline_at: null, last_error: "", created_at: now,
  items: [{ work_id: "w1", ref: "WRK-w1", title: "First", run_id: "run-1", status: "completed" }, { work_id: "w2", ref: "WRK-w2", title: "Second", run_id: null, status: "pending" }],
  recorded_tokens: 12345, recorded_cost_usd: 0.0123, unpriced_attempts: 0, ...patch,
});
let user: { role: string; permissions?: string[] } = { role: "operator", permissions: ["read", "execute"] };
const loaded = () => screen.findByText("WRK-a · Task a", {}, { timeout: 5000 });
const queue = (title: string) => screen.getByRole("article", { name: title });

beforeEach(() => {
  vi.resetAllMocks();
  user = { role: "operator", permissions: ["read", "execute"] };
  vi.stubGlobal("fetch", vi.fn(async () => new Response(JSON.stringify(user), { status: 200 })));
  batches.list.mockResolvedValue([batch("paused"), batch("running", { status: "running", started_at: now, mode: "window", hours: 3, deadline_at: "2026-10-25T15:00:00Z", items: [{ work_id: "w3", ref: "WRK-w3", title: "Third", run_id: "run-3", status: "running" }], unpriced_attempts: 2, last_error: "Provider quota reached" })]);
  batches.eligible.mockResolvedValue([candidate("a"), candidate("b"), candidate("c", null, "No project")]);
  batches.create.mockResolvedValue({});
  batches.control.mockResolvedValue({});
});
afterEach(() => { cleanup(); vi.unstubAllGlobals(); vi.restoreAllMocks(); });

describe("execution queues", () => {
  it("shows saved queues with real progress, cost and run links", async () => {
    render(<ExecutionBatchesPage />);
    await loaded();
    const paused = queue("Queue paused");
    expect(within(paused).getByText("1/2 settled · 0 active · 1 pending")).toBeDefined();
    expect(within(paused).getByText("12,345 recorded tokens")).toBeDefined();
    expect(within(paused).getByText("$0.0123 recorded cost")).toBeDefined();
    expect(within(paused).getByRole("link", { name: "completed → run" }).getAttribute("href")).toBe("/missions?run=run-1");
    const running = queue("Queue running");
    expect(within(running).getByText("3-hour window · up to 1 active")).toBeDefined();
    expect(within(running).getByText(/includes estimates\/unpriced usage/)).toBeDefined();
    expect(within(running).getByText("Provider quota reached")).toBeDefined();
    expect(within(running).getByText(/Admission deadline: 2026-10-25 15:00:00 UTC/)).toBeDefined();
  });

  it("saves a paused queue in click order and reuses its idempotency key on retry", async () => {
    batches.create.mockRejectedValueOnce(new Error("Response lost")).mockResolvedValueOnce({});
    render(<ExecutionBatchesPage />);
    await loaded();
    await waitFor(() => expect((screen.getByRole("checkbox", { name: "Select WRK-b" }) as HTMLInputElement).disabled).toBe(false));
    fireEvent.click(screen.getByRole("checkbox", { name: "Select WRK-b" }));
    fireEvent.click(screen.getByRole("checkbox", { name: "Select WRK-a" }));
    expect(screen.getByText("2/50 selected · click order defines execution order")).toBeDefined();
    expect(screen.getByText("1. WRK-b · Task b")).toBeDefined();
    fireEvent.change(screen.getByRole("combobox", { name: "Policy" }), { target: { value: "window" } });
    fireEvent.change(screen.getByRole("combobox", { name: "Admission window" }), { target: { value: "4" } });
    fireEvent.click(screen.getByRole("button", { name: /Save paused queue · 2 tasks/ }));
    expect((await screen.findByRole("alert")).textContent).toBe("Response lost");
    fireEvent.click(screen.getByRole("button", { name: /Save paused queue · 2 tasks/ }));
    await waitFor(() => expect(batches.create).toHaveBeenCalledTimes(2));
    const [[firstInput, firstKey], [secondInput, secondKey]] = batches.create.mock.calls;
    expect(firstInput).toEqual({ title: "Focused work session", mode: "window", hours: 4, concurrency: 1, pause_on_failure: true, work_ids: ["b", "a"] });
    expect(secondInput).toEqual(firstInput);
    // The same logical submission keeps its key, so a lost response cannot create two queues.
    expect(secondKey).toBe(firstKey);
    await waitFor(() => expect(screen.getByText("0/50 selected · click order defines execution order")).toBeDefined());
  });

  it("starts a new idempotency key when the queue changes", async () => {
    batches.create.mockRejectedValueOnce(new Error("Rejected")).mockResolvedValueOnce({});
    render(<ExecutionBatchesPage />);
    await loaded();
    await waitFor(() => expect((screen.getByRole("checkbox", { name: "Select WRK-a" }) as HTMLInputElement).disabled).toBe(false));
    fireEvent.click(screen.getByRole("checkbox", { name: "Select WRK-a" }));
    fireEvent.click(screen.getByRole("button", { name: /Save paused queue/ }));
    await screen.findByRole("alert");
    fireEvent.change(screen.getByRole("textbox", { name: "Queue name" }), { target: { value: "Night run" } });
    fireEvent.click(screen.getByRole("button", { name: /Save paused queue/ }));
    await waitFor(() => expect(batches.create).toHaveBeenCalledTimes(2));
    expect(batches.create.mock.calls[1][0].title).toBe("Night run");
    expect(batches.create.mock.calls[1][0].hours).toBe(0);
    expect(batches.create.mock.calls[1][1]).not.toBe(batches.create.mock.calls[0][1]);
  });

  it("filters candidates by project, including work without a project", async () => {
    render(<ExecutionBatchesPage />);
    await loaded();
    fireEvent.change(screen.getByRole("combobox", { name: "Project filter" }), { target: { value: "none" } });
    expect(screen.queryByText("WRK-a · Task a")).toBeNull();
    expect(screen.getByText("WRK-c · Task c")).toBeDefined();
  });

  it("starts, pauses and stops queues, and confirms before cancelling active runs", async () => {
    const confirm = vi.spyOn(window, "confirm").mockReturnValueOnce(false).mockReturnValueOnce(true);
    render(<ExecutionBatchesPage />);
    await loaded();
    // Each control waits for the previous request and reload to finish, as an operator would.
    const press = async (title: string, name: RegExp) => {
      const button = await within(queue(title)).findByRole("button", { name });
      await waitFor(() => expect((button as HTMLButtonElement).disabled).toBe(false));
      fireEvent.click(button);
    };
    await press("Queue paused", /Start queue/);
    await waitFor(() => expect(batches.control).toHaveBeenCalledWith("paused", "start"));
    await press("Queue running", /Pause queue/);
    await waitFor(() => expect(batches.control).toHaveBeenCalledWith("running", "pause"));
    await press("Queue running", /Stop new tasks/);
    await waitFor(() => expect(batches.control).toHaveBeenCalledWith("running", "stop"));
    await press("Queue running", /Cancel active runs/);
    expect(batches.control).not.toHaveBeenCalledWith("running", "cancel-active");
    await press("Queue running", /Cancel active runs/);
    await waitFor(() => expect(batches.control).toHaveBeenCalledWith("running", "cancel-active"));
    expect(confirm).toHaveBeenCalledTimes(2);
  });

  it("offers Resume for a started queue and reports control failures", async () => {
    batches.list.mockResolvedValue([batch("resume", { started_at: now })]);
    batches.control.mockRejectedValueOnce(new Error("Queue expired"));
    render(<ExecutionBatchesPage />);
    await loaded();
    fireEvent.click(await screen.findByRole("button", { name: /Resume/ }));
    expect((await screen.findByRole("alert")).textContent).toBe("Queue expired");
    expect(batches.control).toHaveBeenCalledWith("resume", "resume");
  });

  it("gives read-only users no execution controls", async () => {
    user = { role: "operator", permissions: ["read"] };
    render(<ExecutionBatchesPage />);
    await loaded();
    await waitFor(() => expect(fetch).toHaveBeenCalled());
    expect((screen.getByRole("checkbox", { name: "Select WRK-a" }) as HTMLInputElement).disabled).toBe(true);
    expect(screen.queryByRole("button", { name: /Start queue/ })).toBeNull();
    expect((screen.getByRole("button", { name: /Save paused queue/ }) as HTMLButtonElement).disabled).toBe(true);
  });

  it("shows empty and failed loads truthfully", async () => {
    batches.list.mockResolvedValue([]); batches.eligible.mockResolvedValue([]);
    render(<ExecutionBatchesPage />);
    expect(await screen.findByText("No execution queues yet", {}, { timeout: 5000 })).toBeDefined();
    expect(screen.getByText(/No eligible tasks\./)).toBeDefined();
    cleanup();
    batches.list.mockRejectedValue(new Error("Queue service unavailable"));
    render(<ExecutionBatchesPage />);
    expect((await screen.findByRole("alert", {}, { timeout: 5000 })).textContent).toBe("Queue service unavailable");
    expect(screen.getByText("Connecting to backend…")).toBeDefined();
  });
});
