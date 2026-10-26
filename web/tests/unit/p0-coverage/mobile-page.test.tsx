// @vitest-environment jsdom
import { afterEach, beforeAll, beforeEach, describe, expect, it, vi } from "vitest";
import { act, cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { ConsoleIdentity } from "@/components/shell/console-identity";
import { MobilePage } from "@/features/mobile/mobile-page";
import { MobileInstall } from "@/features/mobile/mobile-install";
import type { MobileSection } from "@/features/mobile/mobile-model";
import { emptyControlPlaneSnapshot } from "@/services/empty-control-plane";
import type { AuthUser } from "@/lib/auth";
import type { Approval, ControlPlaneSnapshot } from "@/types/control-plane";
import { emptyBrief, type WorkRecord } from "@/types/work";

const control = vi.hoisted(() => ({ snapshot: null as unknown as ControlPlaneSnapshot, loading: false, selectedProjectID: "", selectProject: vi.fn(), readiness: null as unknown, refresh: vi.fn(), refreshReadiness: vi.fn() }));
const router = vi.hoisted(() => ({ push: vi.fn() }));
const work = vi.hoisted(() => ({ list: vi.fn(), launch: vi.fn() }));
const api = vi.hoisted(() => ({ actOnApproval: vi.fn(), cancelRun: vi.fn(), updateDevice: vi.fn() }));
vi.mock("@/hooks/use-control-plane", () => ({ useControlPlane: () => control }));
vi.mock("next/navigation", () => ({ useRouter: () => router, usePathname: () => "/mobile" }));
vi.mock("@/services/work", () => ({ workService: work }));
vi.mock("@/services/browser-control-plane", () => ({ browserControlPlaneService: api }));
vi.mock("@/features/work/create-work-dialog", () => ({ CreateWorkButton: ({ label, onSaved }: { label: string; onSaved: () => void }) => <button type="button" onClick={onSaved}>{label}</button> }));

const user = (role: AuthUser["role"], permissions: string[]) => ({ id: "u", role, status: "active", permissions, organization_id: "o", active_organization_id: "o" }) as AuthUser;
const admin = user("admin", ["read", "write", "admin"]);
const operator = user("operator", ["read", "write"]);
const ago = (seconds: number) => new Date(Date.now() - seconds * 1000).toISOString();
const approval = (id: string, patch: Partial<Approval> = {}): Approval => ({ id, recordId: `rec-${id}`, agent: "Engineering", mission: "r1", action: `Run ${id}`, reason: "Needs shell", target: "mac:/repo", risk: 70, blastRadius: "workspace", sensitivity: "", impact: "", reversible: true, confidence: 90, evidence: 1, status: "pending", proposal: { argv: ["git", "push"] }, proposalHash: `hash-${id}`, projectId: "p1", ...patch });
const task = (id: string, patch: Partial<WorkRecord> = {}): WorkRecord => ({ id, ref: `WRK-${id}`, kind: "task", title: `Task ${id}`, project_id: "p1", parent_id: null, brief: { ...emptyBrief(), outcome: `Outcome ${id}` }, prompt: `Frozen brief ${id}`, created_by: "u", created_at: ago(600), run_id: null, status: "saved", ...patch });

function snapshot(): ControlPlaneSnapshot {
  const value = emptyControlPlaneSnapshot();
  Object.assign(value, { source: "live", backendStatus: "healthy", fetchedAt: new Date().toISOString() });
  value.records.projects = [
    { id: "p1", ref: "PRJ-1", title: "Rori", status: "active", description: "Control plane", version: "0.2.27", development_status: "ready", deployment_status: "online", application_url: "https://rori.example" },
    { id: "p2", ref: "PRJ-2", title: "Radar", status: "active", description: "", version: "", development_status: "paused", deployment_status: "not_deployed", application_url: "https://user:secret@radar.example" },
    { id: "p3", ref: "PRJ-3", title: "Archive", status: "archived" },
  ] as ControlPlaneSnapshot["records"]["projects"];
  value.records.runs = [
    { id: "r1", project_id: "p1", status: "running", message: "Ship the release", model: "openai::alpha", created_at: ago(60) },
    { id: "r2", project_id: "p1", status: "completed", message: "Old run", created_at: ago(9000) },
    { id: "r3", project_id: "p2", status: "failed", message: "Broken", created_at: ago(300) },
  ] as ControlPlaneSnapshot["records"]["runs"];
  value.approvals = [approval("a1"), approval("a2", { proposal: undefined, proposalHash: undefined })];
  value.devices = [
    { id: "d1", name: "Build Mac", platform: "darwin", hostname: "mac.local", status: "active", capabilities: ["system.info"], last_seen_at: ago(30) },
    { id: "d2", name: "Old Linux", platform: "linux", hostname: "box", status: "active", capabilities: [], last_seen_at: ago(3600) },
    { id: "d3", name: "Paused PC", platform: "windows", hostname: "pc", status: "suspended", capabilities: [], last_seen_at: null },
    { id: "d4", name: "Gone", platform: "linux", hostname: "gone", status: "revoked", capabilities: [], last_seen_at: null },
  ] as ControlPlaneSnapshot["devices"];
  value.projectUsage = [{ project_id: "p1", project_ref: "PRJ-1", project_title: "Rori", input_tokens: 1000, output_tokens: 234, total_tokens: 1234, estimated_cost_usd: 0.5, orchestrator: "Rori", workflow_engine: "Temporal", workflow_types: [] }];
  return value;
}
const page = (section: MobileSection = "overview", identity: AuthUser | null = admin) => render(<ConsoleIdentity.Provider value={identity}><MobilePage section={section} /></ConsoleIdentity.Provider>);
const connected = () => screen.findByText("Connected to your control plane", {}, { timeout: 5000 });
const dialog = () => screen.getByRole("dialog");

beforeAll(() => {
  HTMLDialogElement.prototype.showModal = function showModal(this: HTMLDialogElement) { this.setAttribute("open", ""); };
  HTMLDialogElement.prototype.close = function close(this: HTMLDialogElement) { this.removeAttribute("open"); };
});
beforeEach(() => {
  vi.resetAllMocks();
  control.snapshot = snapshot();
  control.loading = false;
  control.selectedProjectID = "";
  control.readiness = { status: "needs_attention" };
  work.list.mockResolvedValue([task("planned"), task("live", { run_id: "r1", status: "launched" }), task("done", { run_id: "r2" }), task("fail", { run_id: "r3", project_id: "p2", parent_id: "planned" }), task("note", { kind: "input" })]);
  work.launch.mockResolvedValue({ id: "run/new" });
  for (const fn of [api.actOnApproval, api.cancelRun, api.updateDevice, control.refresh, control.refreshReadiness]) fn.mockResolvedValue(undefined);
});
afterEach(() => { cleanup(); vi.restoreAllMocks(); });

describe("mobile overview", () => {
  it("summarizes saved work and cancels an active run after confirmation", async () => {
    page();
    await connected();
    const summary = screen.getByRole("region", { name: "Mobile summary" });
    expect(within(summary).getAllByRole("link").map((link) => link.textContent)).toEqual(["1In progress", "2Need approval", "2Projects", "1,234Tokens recorded"]);
    expect(screen.getByText("$0.5000")).toBeDefined();
    expect(screen.getByText("needs attention")).toBeDefined();
    expect(within(screen.getByRole("combobox", { name: "Mobile project scope" })).getAllByRole("option").map((o) => o.textContent)).toEqual(["All projects", "Rori", "Radar"]);
    fireEvent.change(screen.getByRole("combobox", { name: "Mobile project scope" }), { target: { value: "p2" } });
    expect(control.selectProject).toHaveBeenCalledWith("p2");

    fireEvent.click(screen.getByRole("button", { name: "Cancel run" }));
    expect(within(dialog()).getByRole("heading", { name: "Cancel this run?" })).toBeDefined();
    expect(within(dialog()).getByText("Ship the release")).toBeDefined();
    fireEvent.click(within(dialog()).getByRole("button", { name: "Confirm cancellation" }));
    expect(await screen.findByText("Cancellation requested. Work stops at its next checkpoint; saved results are retained.")).toBeDefined();
    expect(api.cancelRun).toHaveBeenCalledWith("r1");
    expect(control.refresh).toHaveBeenCalled();
    await waitFor(() => expect(work.list).toHaveBeenCalledTimes(2));
    expect(screen.queryByRole("dialog")).toBeNull();
  });

  it("refreshes everything on demand and opens new work in the work board", async () => {
    page();
    await connected();
    fireEvent.click(screen.getByRole("button", { name: "Refresh mobile data" }));
    await waitFor(() => expect(control.refreshReadiness).toHaveBeenCalled());
    expect(control.refresh).toHaveBeenCalled();
    fireEvent.click(screen.getByRole("button", { name: "New work" }));
    expect(router.push).toHaveBeenCalledWith("/mobile/work");
  });

  it("refuses a run that finished while the dialog was open, and re-checks freshness on confirm", async () => {
    page();
    await connected();
    fireEvent.click(screen.getByRole("button", { name: "Cancel run" }));
    control.snapshot.records.runs = control.snapshot.records.runs.map((run) => run.id === "r1" ? { ...run, status: "completed" } : run);
    fireEvent.click(within(dialog()).getByRole("button", { name: "Confirm cancellation" }));
    expect(await within(dialog()).findByText("This run is no longer active. Refresh its status.")).toBeDefined();
    control.snapshot.fetchedAt = ago(60);
    fireEvent.click(within(dialog()).getByRole("button", { name: "Confirm cancellation" }));
    expect(await within(dialog()).findByText("Reconnect and refresh before changing saved work.")).toBeDefined();
    expect(api.cancelRun).not.toHaveBeenCalled();
    fireEvent.click(within(dialog()).getByRole("button", { name: "Go back" }));
    expect(screen.queryByRole("dialog")).toBeNull();
  });

  it("keeps actions off while offline or stale and explains read-only access", async () => {
    control.snapshot.fetchedAt = ago(120);
    page("overview", user("viewer", ["read"]));
    expect(await screen.findByText("Connection needs a refresh", {}, { timeout: 5000 })).toBeDefined();
    expect(screen.getByText("Read-only access · viewer. Your account's permissions apply on every device.")).toBeDefined();
    expect((screen.getByRole("button", { name: "Cancel run" }) as HTMLButtonElement).disabled).toBe(true);
    expect(screen.queryByRole("button", { name: "New work" })).toBeNull();
    cleanup();
    vi.spyOn(navigator, "onLine", "get").mockReturnValue(false);
    control.loading = true;
    page();
    expect(await screen.findByText("You are offline", {}, { timeout: 5000 })).toBeDefined();
    expect((screen.getByRole("button", { name: "Refresh mobile data" }) as HTMLButtonElement).disabled).toBe(true);
    expect(within(screen.getByRole("region", { name: "Mobile summary" })).getAllByText("—")).toHaveLength(4);
  });
});

describe("mobile approvals", () => {
  it("approves or denies only the exact saved proposal", async () => {
    page("approvals");
    await connected();
    const missing = screen.getByText("Run a2").closest("article") as HTMLElement;
    expect(within(missing).getByText("Exact payload unavailable. Refresh before reviewing.")).toBeDefined();
    expect(within(missing).getByText("Hash: Unavailable")).toBeDefined();
    expect((within(missing).getByRole("button", { name: "Review approval" }) as HTMLButtonElement).disabled).toBe(true);
    const ready = screen.getByText("Run a1").closest("article") as HTMLElement;
    fireEvent.click(within(ready).getByRole("button", { name: "Review approval" }));
    expect(within(dialog()).getByRole("heading", { name: "Approve this exact action?" })).toBeDefined();
    expect(JSON.parse(within(dialog()).getByLabelText("Exact proposed payload").textContent!)).toEqual({ argv: ["git", "push"] });
    fireEvent.click(within(dialog()).getByRole("button", { name: "Confirm approval" }));
    expect(await screen.findByText("Approval saved. The exact proposed action may now execute.")).toBeDefined();
    expect(api.actOnApproval).toHaveBeenCalledWith("rec-a1", "approve");
    fireEvent.click(within(ready).getByRole("button", { name: "Review denial" }));
    expect(within(dialog()).getByRole("button", { name: "Confirm denial" }).className).toContain("bg-bad-fill");
    fireEvent.click(within(dialog()).getByRole("button", { name: "Confirm denial" }));
    expect(await screen.findByText("Denial saved. This proposal cannot execute.")).toBeDefined();
  });

  it("rejects a proposal that changed after it was opened", async () => {
    page("approvals");
    await connected();
    fireEvent.click(within(screen.getByText("Run a1").closest("article") as HTMLElement).getByRole("button", { name: "Review approval" }));
    control.snapshot.approvals = [approval("a1", { proposalHash: "hash-changed" })];
    fireEvent.click(within(dialog()).getByRole("button", { name: "Confirm approval" }));
    expect(await within(dialog()).findByText("This proposal is no longer available. Refresh the approval queue.")).toBeDefined();
    expect(api.actOnApproval).not.toHaveBeenCalled();
    // Escape closes the dialog when nothing is saving.
    fireEvent(dialog(), new Event("cancel", { cancelable: true }));
    expect(screen.queryByRole("dialog")).toBeNull();
  });

  it("shows an empty queue for a project without pending approvals", async () => {
    control.selectedProjectID = "p2";
    page("approvals");
    expect(await screen.findByText("No pending approvals")).toBeDefined();
  });
});

describe("mobile work board", () => {
  it("filters tasks by saved run state and launches a planned task", async () => {
    let finish!: (value: { id: string }) => void;
    work.launch.mockReturnValueOnce(new Promise((resolve) => { finish = resolve; }));
    page("work", operator);
    await screen.findByText("Task planned", {}, { timeout: 5000 });
    const titles = () => screen.queryAllByRole("heading", { level: 3 }).map((heading) => heading.textContent);
    expect(titles()).toEqual(["Task planned", "Task live", "Task done", "Task fail"]);
    const filter = (name: string) => fireEvent.click(within(screen.getByRole("group", { name: "Work status filters" })).getByRole("button", { name }));
    filter("Planned"); expect(titles()).toEqual(["Task planned"]);
    filter("In progress"); expect(titles()).toEqual(["Task live"]);
    filter("Completed"); expect(titles()).toEqual(["Task done"]);
    filter("Needs attention"); expect(titles()).toEqual(["Task fail"]);
    expect(screen.getByText("normal priority · internal · linked subtask")).toBeDefined();
    filter("All");
    await connected();
    fireEvent.click(screen.getByRole("button", { name: /Launch/ }));
    expect(within(dialog()).getByLabelText("Frozen task brief").textContent).toBe("Frozen brief planned");
    fireEvent.click(within(dialog()).getByRole("button", { name: "Confirm launch" }));
    expect(within(dialog()).getByRole("button", { name: "Saving…" })).toBeDefined();
    // Escape is ignored while the launch is being saved.
    fireEvent(dialog(), new Event("cancel", { cancelable: true }));
    expect(screen.getByRole("dialog")).toBeDefined();
    await act(async () => finish({ id: "run/new" }));
    expect(router.push).toHaveBeenCalledWith("/missions?run=run%2Fnew");
    expect(await screen.findByText("Saved task submitted. The backend continues execution when you close this app.")).toBeDefined();
  });

  it("marks stale work and disables launching, and shows an empty filter", async () => {
    work.list.mockRejectedValue(new Error("Work API timeout"));
    page("work");
    expect(await screen.findByText("Work may be stale: Work API timeout", {}, { timeout: 5000 })).toBeDefined();
    expect(screen.getByText("No tasks match this filter")).toBeDefined();
  });
});

describe("mobile devices and projects", () => {
  it("lets administrators suspend or reactivate computers and shows heartbeat truthfully", async () => {
    page("devices");
    await connected();
    const device = (name: string) => screen.getByText(name).closest("article") as HTMLElement;
    expect(within(device("Build Mac")).getByText("Recent heartbeat")).toBeDefined();
    expect(within(device("Old Linux")).getByText("Stale heartbeat")).toBeDefined();
    expect(within(device("Old Linux")).getByText("Grants: None")).toBeDefined();
    expect(within(device("Paused PC")).getByText("Last contact: Not recorded")).toBeDefined();
    expect(within(device("Gone")).queryByRole("button")).toBeNull();
    fireEvent.click(within(device("Paused PC")).getByRole("button", { name: /Reactivate/ }));
    expect(within(dialog()).getByRole("heading", { name: "Reactivate this computer?" })).toBeDefined();
    fireEvent.click(within(dialog()).getByRole("button", { name: "Confirm device change" }));
    expect(await screen.findByText("Device reactivated with its existing grants.")).toBeDefined();
    fireEvent.click(within(device("Build Mac")).getByRole("button", { name: /Suspend/ }));
    expect(within(dialog()).getByRole("heading", { name: "Suspend this computer?" })).toBeDefined();
    fireEvent.click(within(dialog()).getByRole("button", { name: "Confirm device change" }));
    expect(await screen.findByText("Device suspension saved. Check the job history for any action already executing.")).toBeDefined();
    expect(api.updateDevice.mock.calls).toEqual([["d3", "active"], ["d1", "suspended"]]);
  });

  it("refuses a device change after its status moved", async () => {
    page("devices");
    await connected();
    fireEvent.click(within(screen.getByText("Build Mac").closest("article") as HTMLElement).getByRole("button", { name: /Suspend/ }));
    control.snapshot.devices = control.snapshot.devices.map((item) => item.id === "d1" ? { ...item, status: "suspended" } : item);
    fireEvent.click(within(dialog()).getByRole("button", { name: "Confirm device change" }));
    expect(await within(dialog()).findByText("Device authority or status changed. Refresh before continuing.")).toBeDefined();
  });

  it("keeps device changes for administrators", async () => {
    page("devices", operator);
    await connected();
    expect(screen.getAllByRole("button", { name: /Suspend|Reactivate/ }).every((button) => (button as HTMLButtonElement).disabled)).toBe(true);
  });

  it("links only safe project websites and reports missing usage", async () => {
    page("projects");
    const project = (title: string) => screen.getByRole("heading", { name: title }).closest("article") as HTMLElement;
    expect(within(project("Rori")).getByRole("link", { name: /Website/ }).getAttribute("href")).toBe("https://rori.example/");
    expect(within(project("Rori")).getByText("1,234")).toBeDefined();
    expect(within(project("Rori")).getByText("Rori · Temporal")).toBeDefined();
    // A URL with embedded credentials is never offered as a link.
    expect(within(project("Radar")).queryByRole("link", { name: /Website/ })).toBeNull();
    expect(within(project("Radar")).getByText("PRJ-2 · v—")).toBeDefined();
    expect(within(project("Radar")).getByText("No description saved yet.")).toBeDefined();
    expect(within(project("Radar")).getAllByText("Unavailable")).toHaveLength(2);
    cleanup();
    control.selectedProjectID = "p3";
    page("projects");
    expect(screen.getByText("No projects in this view")).toBeDefined();
    await waitFor(() => expect(work.list).toHaveBeenCalled());
  });
});

describe("mobile install", () => {
  it("uses the browser's install prompt when available and the manual guide otherwise", async () => {
    render(<MobileInstall />);
    fireEvent.click(screen.getByRole("button", { name: /Install/ }));
    expect(screen.getByRole("dialog")).toBeDefined();
    fireEvent.click(screen.getByRole("button", { name: "Close installation guide" }));
    expect(screen.queryByRole("dialog")).toBeNull();
    const prompt = Object.assign(new Event("beforeinstallprompt", { cancelable: true }), { prompt: vi.fn().mockResolvedValue(undefined), userChoice: Promise.resolve({ outcome: "accepted" }) });
    act(() => { window.dispatchEvent(prompt); });
    expect(prompt.defaultPrevented).toBe(true);
    fireEvent.click(screen.getByRole("button", { name: /Install/ }));
    expect(await screen.findByText("Install request accepted by your browser.")).toBeDefined();
    const dismissed = Object.assign(new Event("beforeinstallprompt", { cancelable: true }), { prompt: vi.fn().mockResolvedValue(undefined), userChoice: Promise.resolve({ outcome: "dismissed" }) });
    act(() => { window.dispatchEvent(dismissed); });
    fireEvent.click(screen.getByRole("button", { name: /Install/ }));
    expect(await screen.findByText("You can install later.")).toBeDefined();
    const failing = Object.assign(new Event("beforeinstallprompt", { cancelable: true }), { prompt: vi.fn().mockRejectedValue(new Error("blocked")), userChoice: Promise.resolve({ outcome: "dismissed" }) });
    act(() => { window.dispatchEvent(failing); });
    fireEvent.click(screen.getByRole("button", { name: /Install/ }));
    expect(await screen.findByRole("dialog")).toBeDefined();
    fireEvent(screen.getByRole("dialog"), new Event("cancel"));
    expect(screen.queryByRole("dialog")).toBeNull();
    act(() => { window.dispatchEvent(new Event("appinstalled")); });
    expect(screen.getByText("Added to your home screen.")).toBeDefined();
  });
});
