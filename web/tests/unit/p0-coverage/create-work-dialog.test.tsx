// @vitest-environment jsdom
import { afterEach, beforeAll, beforeEach, describe, expect, it, vi } from "vitest";
import { cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { CreateWorkButton, CreateWorkDialog } from "@/features/work/create-work-dialog";
import { emptyBrief, type WorkRecord } from "@/types/work";

const router = vi.hoisted(() => ({ push: vi.fn() }));
const projects = vi.hoisted(() => ({ list: vi.fn() }));
const work = vi.hoisted(() => ({ list: vi.fn(), create: vi.fn() }));
vi.mock("next/navigation", () => ({ useRouter: () => router }));
vi.mock("@/services/projects", () => ({ projectService: projects }));
vi.mock("@/services/work", () => ({ workService: work }));

const record = (id: string, kind: WorkRecord["kind"], project_id: string | null, title = `Record ${id}`): WorkRecord => ({ id, ref: `WRK-${id}`, kind, title, project_id, parent_id: null, brief: emptyBrief(), prompt: "", created_by: "owner", created_at: "", run_id: null, status: "saved" });
const inputs = Array.from({ length: 9 }, (_, index) => record(`in${index}`, "input", null, `Input ${index}`));
// Label and text queries keep this long form fast under coverage instrumentation.
const field = (name: string | RegExp) => screen.getByLabelText(name) as HTMLTextAreaElement;
const type = (name: string | RegExp, value: string) => fireEvent.change(field(name), { target: { value } });
const pick = (name: string | RegExp, value: string) => fireEvent.change(screen.getByLabelText(name), { target: { value } });
const next = () => fireEvent.click(screen.getByText(/^(Continue|Save \w+|Saving…)$/).closest("button")!);
const ready = () => waitFor(() => expect(screen.queryByText("Loading saved projects and work…")).toBeNull(), { timeout: 5000 });
const alert = () => screen.getByRole("alert").textContent;

beforeAll(() => {
  // jsdom's dialog does not implement modal display; the component only needs it to open and close.
  HTMLDialogElement.prototype.showModal = function showModal(this: HTMLDialogElement) { this.setAttribute("open", ""); };
  HTMLDialogElement.prototype.close = function close(this: HTMLDialogElement) { this.removeAttribute("open"); };
});
beforeEach(() => {
  vi.resetAllMocks();
  projects.list.mockResolvedValue({ projects: [{ id: "p1", ref: "PRJ-1", title: "Rori", status: "active" }, { id: "p2", ref: "PRJ-2", title: "Old", status: "archived" }], objectives: [], runs: [] });
  work.list.mockResolvedValue([record("t1", "task", "p1", "Ship release"), record("t2", "task", null, "Write docs"), record("pin", "input", "p1", "Project input"), ...inputs]);
  work.create.mockImplementation(async (payload: { title: string }) => ({ ...record("new", "task", null), title: payload.title }));
  vi.spyOn(crypto, "randomUUID").mockReturnValueOnce("00000000-0000-4000-8000-000000000001").mockReturnValueOnce("00000000-0000-4000-8000-000000000002");
});
afterEach(() => { cleanup(); vi.restoreAllMocks(); });

describe("create work dialog", () => {
  it("walks a task through definition, context and review, then opens the saved record", async () => {
    render(<CreateWorkButton />);
    fireEvent.click(screen.getByRole("button", { name: "Create work" }));
    expect(screen.getByRole("status").textContent).toBe("Loading saved projects and work…");
    await ready();
    expect(screen.getByRole("button", { name: /^Task/ }).getAttribute("aria-pressed")).toBe("true");
    // Only active projects can be chosen.
    expect(within(screen.getByRole("combobox", { name: /Project/ })).getAllByRole("option").map((o) => o.textContent)).toEqual(["No project", "PRJ-1 · Rori"]);

    type(/Title/, "   ");
    type(/Desired outcome/, "Know which deployment option to use");
    type(/Success criteria/, "  \n ");
    type(/Expected deliverable/, "Comparison table");
    next();
    expect(alert()).toBe("Add at least one measurable success criterion.");
    type(/Success criteria/, "Compare cost\n   \n Recovery time ");
    next();
    expect(alert()).toBe("Enter a work title.");
    type(/Title/, " Compare deployment options ");
    next();
    expect(screen.getByText("✓ · Define")).toBeDefined();
    expect(screen.getByText("2 · Context & boundaries").getAttribute("aria-current")).toBe("step");

    type(/Background/, "Two regions today");
    type(/In scope/, "Cost and recovery");
    pick(/When information is missing/, "state_assumptions");
    pick(/Priority/, "high");
    pick(/Sensitivity/, "confidential");
    fireEvent.change(screen.getByLabelText(/Target date/), { target: { value: "2026-11-01" } });
    // At most eight inputs can be attached; the ninth is disabled until one is removed.
    const boxes = within(screen.getByRole("region", { name: "Supporting inputs" })).getAllByRole("checkbox") as HTMLInputElement[];
    expect(boxes).toHaveLength(9);
    boxes.slice(0, 8).forEach((box) => fireEvent.click(box));
    expect(screen.getByText("Attach saved inputs · 8/8")).toBeDefined();
    expect(boxes[8].disabled).toBe(true);
    fireEvent.click(boxes[7]);
    expect(boxes[8].disabled).toBe(false);
    next();

    expect(screen.getByRole("heading", { name: "Compare deployment options" })).toBeDefined();
    expect(screen.getByText("task · confidential · high priority")).toBeDefined();
    expect(screen.getByText("No project association.")).toBeDefined();
    const review = (term: string) => screen.getByText(term, { selector: "dt" }).nextSibling?.textContent;
    // The review lists exactly the criteria that will be saved: trimmed, without blank lines.
    expect(review("criteria")).toBe("Compare cost\nRecovery time");
    expect(review("input ids")).toBe(inputs.slice(0, 7).map((item) => item.ref).join("\n"));
    expect(review("target date")).toBe("2026-11-01");
    expect(screen.queryByText("exclusions", { selector: "dt" })).toBeNull();
    expect(screen.getByText(/Launch is a separate action/)).toBeDefined();

    fireEvent.click(screen.getByRole("button", { name: /Back/ }));
    expect(screen.getByText("Attach saved inputs · 7/8")).toBeDefined();
    next();
    next();
    await waitFor(() => expect(router.push).toHaveBeenCalledWith("/work?selected=new"));
    const [payload, key] = work.create.mock.calls[0];
    expect(key).toBe("00000000-0000-4000-8000-000000000001");
    expect(payload).toMatchObject({ kind: "task", title: "Compare deployment options", project_id: "", parent_id: "", brief: { criteria: ["Compare cost", "Recovery time"], uncertainty: "state_assumptions", priority: "high", sensitivity: "confidential", input_ids: inputs.slice(0, 7).map((item) => item.id) } });
    expect(screen.queryByRole("dialog")).toBeNull();
  }, 20_000);

  it("retries a failed save with the same idempotency key and uses a new key for a changed brief", async () => {
    work.create.mockRejectedValueOnce(new Error("Work service unavailable")).mockRejectedValueOnce(new Error("Still unavailable"));
    const saved = vi.fn();
    render(<CreateWorkDialog initialKind="task" projectID="p1" onClose={vi.fn()} onSaved={saved} />);
    await ready();
    expect((screen.getByRole("combobox", { name: /Project/ }) as HTMLSelectElement).value).toBe("p1");
    type(/Title/, "Fix login");
    type(/Desired outcome/, "Login works");
    type(/Success criteria/, "Test passes");
    type(/Expected deliverable/, "Patch");
    next();
    // Inputs are scoped to the work's project.
    expect(within(screen.getByRole("region", { name: "Supporting inputs" })).getAllByRole("checkbox")).toHaveLength(1);
    next();
    expect(screen.getByText("Rori")).toBeDefined();
    next();
    expect(await screen.findByText("Work service unavailable")).toBeDefined();
    next();
    expect(await screen.findByText("Still unavailable")).toBeDefined();
    fireEvent.click(screen.getByRole("button", { name: /Back/ }));
    fireEvent.click(screen.getByRole("button", { name: /Back/ }));
    type(/Title/, "Fix login redirect");
    next(); next(); next();
    await waitFor(() => expect(saved).toHaveBeenCalled());
    expect(work.create.mock.calls.map((call) => call[1])).toEqual(["00000000-0000-4000-8000-000000000001", "00000000-0000-4000-8000-000000000001", "00000000-0000-4000-8000-000000000002"]);
  });

  it("captures supporting input without criteria or planning fields and refuses an oversized brief", async () => {
    render(<CreateWorkDialog initialKind="task" projectID="" onClose={vi.fn()} onSaved={vi.fn()} />);
    await ready();
    fireEvent.click(screen.getByRole("button", { name: /^Supporting input/ }));
    expect(screen.getByRole("heading", { name: "Create supporting input" })).toBeDefined();
    expect(screen.queryByRole("textbox", { name: /Success criteria/ })).toBeNull();
    type(/Title/, "Vendor quote");
    type(/Original source/, "Email from vendor, 2026-10-20");
    type(/Source content/, "é".repeat(9000));
    next();
    expect(screen.queryByRole("combobox", { name: /Priority/ })).toBeNull();
    expect(screen.queryByRole("region", { name: "Supporting inputs" })).toBeNull();
    next();
    expect(screen.getByText("input · internal")).toBeDefined();
    expect(screen.getByText(/This record does not execute work./)).toBeDefined();
    next();
    // 9000 two-byte characters exceed the 16 KB brief limit even though they fit the character limit.
    expect(alert()).toBe("The brief is larger than 16 KB. Shorten the text before saving.");
    expect(work.create).not.toHaveBeenCalled();
  });

  it("creates a subtask under a parent that is not in the latest list", async () => {
    const parent = { ...record("old", "task", "p1", "Old parent"), ref: "WRK-OLD" };
    const saved = vi.fn();
    render(<CreateWorkButton kind="subtask" parent={parent} label="Add subtask" onSaved={saved} />);
    fireEvent.click(screen.getByRole("button", { name: "Add subtask" }));
    await ready();
    const select = screen.getByRole("combobox", { name: /Parent task/ }) as HTMLSelectElement;
    expect(select.value).toBe("old");
    expect(within(select).getAllByRole("option").map((o) => o.textContent)).toEqual(["Choose a saved task", "WRK-OLD · Old parent", "WRK-t1 · Ship release", "WRK-t2 · Write docs"]);
    pick(/Parent task/, "t2");
    pick(/Parent task/, "old");
    type(/Title/, "Split migration");
    type(/Desired outcome/, "Smaller steps");
    type(/Success criteria/, "Each step reversible");
    type(/Expected deliverable/, "Plan");
    next(); next();
    expect(screen.getByText("Parent: WRK-OLD · Old parent")).toBeDefined();
    next();
    await waitFor(() => expect(saved).toHaveBeenCalled());
    expect(work.create.mock.calls[0][0]).toMatchObject({ kind: "subtask", parent_id: "old", project_id: "p1" });
    expect(router.push).not.toHaveBeenCalled();
  });

  it("creates a project without a project association or required deliverable", async () => {
    render(<CreateWorkDialog initialKind="task" projectID="p1" onClose={vi.fn()} onSaved={vi.fn()} />);
    await ready();
    fireEvent.click(screen.getByRole("button", { name: /^Project/ }));
    expect(screen.queryByRole("combobox", { name: /Project/ })).toBeNull();
    expect(field(/Key deliverables/).required).toBe(false);
    expect(field(/Project goal/).required).toBe(true);
    type(/Title/, "Launch mobile app");
    type(/Project goal/, "Ship v1");
    type(/Success criteria/, "Store approval");
    next();
    expect(screen.queryByRole("region", { name: "Supporting inputs" })).toBeNull();
    next();
    expect(screen.getByText("Creates a new project in the project portfolio.")).toBeDefined();
    expect(screen.getByRole("button", { name: /Save project/ })).toBeDefined();
  });

  it("asks before discarding a dirty brief from the close button, Escape or page unload", async () => {
    const onClose = vi.fn();
    const view = render(<CreateWorkDialog initialKind="task" projectID="" onClose={onClose} onSaved={vi.fn()} />);
    await ready();
    type(/Title/, "Draft");
    const unload = new Event("beforeunload", { cancelable: true });
    window.dispatchEvent(unload);
    expect(unload.defaultPrevented).toBe(true);
    fireEvent.click(screen.getByRole("button", { name: "Close create work" }));
    expect(screen.getByRole("heading", { name: "Discard this unsaved brief?" })).toBeDefined();
    fireEvent.click(screen.getByRole("button", { name: "Keep editing" }));
    expect(field(/Title/).value).toBe("Draft");
    fireEvent(view.container.ownerDocument.querySelector("dialog")!, new Event("cancel", { cancelable: true }));
    fireEvent.click(screen.getByRole("button", { name: "Discard changes" }));
    expect(onClose).toHaveBeenCalledOnce();
  });

  it("closes a clean brief at once and reports load failures", async () => {
    projects.list.mockRejectedValue(new Error("Projects unavailable"));
    const onClose = vi.fn();
    render(<CreateWorkDialog initialKind="task" projectID="" onClose={onClose} onSaved={vi.fn()} />);
    expect(await screen.findByText("Projects unavailable")).toBeDefined();
    const unload = new Event("beforeunload", { cancelable: true });
    window.dispatchEvent(unload);
    expect(unload.defaultPrevented).toBe(false);
    fireEvent.click(screen.getByRole("button", { name: "Close create work" }));
    expect(onClose).toHaveBeenCalledOnce();
  });
});
