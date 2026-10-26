// @vitest-environment jsdom
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { ProjectScansPage } from "@/features/project-scans/project-scans-page";
import type { ProjectScanAgent, ProjectScanObservation, ProjectScanReport } from "@/types/project-scans";

const scans = vi.hoisted(() => ({ agents: vi.fn(), reports: vi.fn(), save: vi.fn(), remove: vi.fn(), scan: vi.fn() }));
const projects = vi.hoisted(() => ({ list: vi.fn() }));
vi.mock("@/services/project-scans", () => ({ projectScans: scans }));
vi.mock("@/services/projects", () => ({ projectService: projects }));

const soon = new Date(Date.now() + 10 * 60_000).toISOString();
const agent = (id: string, patch: Partial<ProjectScanAgent> = {}): ProjectScanAgent => ({ id, name: `Watcher ${id}`, kind: "tasks", enabled: true, project_ids: ["p1"], interval_minutes: 15, lookback_hours: 24, stale_hours: 12, cost_threshold_usd: 10, next_scan_at: soon, requested_at: null, lease_until: null, last_scanned_at: null, last_error: "", status: "scheduled", ...patch });
const observation = (project_id: string, patch: Partial<ProjectScanObservation> = {}) => ({ project_id, ref: project_id.toUpperCase(), title: `Project ${project_id}`, status: "healthy", summary: "Nothing flagged", record_ids: [], ...patch }) as ProjectScanObservation;
const report = (id: string, agent_id: string, status: ProjectScanReport["status"], projects: ProjectScanObservation[], error = "") => ({ id, agent_id, agent_name: `Watcher ${agent_id}`, kind: "tasks", status, projects, error, started_at: "2026-10-25T11:00:00Z", completed_at: "2026-10-25T11:01:00Z" }) as ProjectScanReport;
let role = "admin";
// Watcher names also appear in reports and the filter, so cards are found by their title heading.
const card = (name: string) => screen.getByRole("heading", { name }).closest(".rounded-lg") as HTMLElement;
const loaded = () => screen.findByRole("heading", { name: "Watcher tasks" }, { timeout: 5000 });

beforeEach(() => {
  vi.resetAllMocks();
  role = "admin";
  vi.stubGlobal("fetch", vi.fn(async () => role ? new Response(JSON.stringify({ role })) : new Response("{}", { status: 401 })));
  projects.list.mockResolvedValue({ projects: [{ id: "p1", ref: "PRJ-1", title: "Rori", status: "active" }, { id: "p2", ref: "PRJ-2", title: "Radar", status: "active" }, { id: "p3", ref: "PRJ-3", title: "Legacy", status: "archived" }], objectives: [], runs: [] });
  scans.agents.mockResolvedValue([
    agent("tasks", { project_ids: ["p1", "gone", "removed"], last_scanned_at: new Date(Date.now() - 3 * 60_000).toISOString() }),
    agent("spend", { kind: "spend", status: "running" }),
    agent("security", { kind: "security", enabled: false, status: "paused", last_error: "Findings unavailable" }),
    agent("queued", { status: "queued", requested_at: soon }),
    agent("recovering", { status: "recovering" }),
  ]);
  scans.reports.mockResolvedValue([
    report("r1", "tasks", "attention", [observation("p1", { status: "attention", summary: "2 failed runs", record_ids: ["run-1", "run-2"] }), observation("gone", { title: "Deleted project" })]),
    report("r2", "tasks", "healthy", [observation("p1")]),
    report("r3", "old", "failed", [], "Database timeout"),
  ]);
  for (const fn of [scans.save, scans.remove, scans.scan]) fn.mockResolvedValue({});
});
afterEach(() => { cleanup(); vi.unstubAllGlobals(); });

describe("project scan agents", () => {
  it("shows each watcher's state, schedule, projects and report count", async () => {
    render(<ProjectScansPage />);
    await loaded();
    const status = (name: string) => within(card(name)).getByText(/^(Scheduled|Scanning|Paused|Queued|Waiting to resume)$/).textContent;
    expect(["Watcher tasks", "Watcher spend", "Watcher security", "Watcher queued", "Watcher recovering"].map(status)).toEqual(["Scheduled", "Scanning", "Paused", "Queued", "Waiting to resume"]);
    const tasks = card("Watcher tasks");
    // Names come from the portfolio, then from saved reports; an unknown ID is shown as-is.
    expect(within(tasks).getAllByRole("link").map((link) => link.textContent)).toEqual(["Rori", "Deleted project", "removed"]);
    expect(within(tasks).getByText("Every 15 minutes")).toBeDefined();
    expect(within(tasks).getByText("3 min ago")).toBeDefined();
    expect(within(tasks).getByText("in 10 min")).toBeDefined();
    expect(within(tasks).getByText("Recent reports").nextSibling?.textContent).toBe("2");
    const security = card("Watcher security");
    expect(within(security).getByText("Schedule paused")).toBeDefined();
    expect(within(security).getByText("Findings unavailable")).toBeDefined();
    expect(within(security).getByText("Security watcher")).toBeDefined();
    const scanNow = (name: string) => (within(card(name)).getByRole("button", { name: /Scan now/ }) as HTMLButtonElement).disabled;
    expect(["Watcher tasks", "Watcher spend", "Watcher queued", "Watcher recovering"].map(scanNow)).toEqual([false, true, true, true]);
  });

  it("pauses, enables and scans a watcher with only its editable fields", async () => {
    render(<ProjectScansPage />);
    await loaded();
    fireEvent.click(within(card("Watcher tasks")).getByRole("button", { name: /Pause/ }));
    expect(await screen.findByText("Schedule paused.")).toBeDefined();
    expect(scans.save).toHaveBeenCalledWith({ name: "Watcher tasks", kind: "tasks", enabled: false, project_ids: ["p1", "gone", "removed"], interval_minutes: 15, lookback_hours: 24, stale_hours: 12, cost_threshold_usd: 10 }, "tasks");
    await waitFor(() => expect((within(card("Watcher security")).getByRole("button", { name: /Enable/ }) as HTMLButtonElement).disabled).toBe(false));
    fireEvent.click(within(card("Watcher security")).getByRole("button", { name: /Enable/ }));
    expect(await screen.findByText("Schedule enabled.")).toBeDefined();
    await waitFor(() => expect((within(card("Watcher tasks")).getByRole("button", { name: /Scan now/ }) as HTMLButtonElement).disabled).toBe(false));
    fireEvent.click(within(card("Watcher tasks")).getByRole("button", { name: /Scan now/ }));
    expect(await screen.findByText("Scan queued. Results appear here after the background worker checks the projects.")).toBeDefined();
    expect(scans.scan).toHaveBeenCalledWith("tasks");
  });

  it("confirms removal, keeps reports and clears a filter for the removed watcher", async () => {
    render(<ProjectScansPage />);
    await loaded();
    fireEvent.change(screen.getByRole("combobox", { name: "Report filter" }), { target: { value: "spend" } });
    await waitFor(() => expect(scans.reports).toHaveBeenLastCalledWith("spend"));
    fireEvent.click(screen.getByRole("button", { name: "Remove Watcher spend" }));
    fireEvent.click(screen.getByRole("button", { name: "Keep agent" }));
    expect(screen.queryByText(/Remove this scan agent\?/)).toBeNull();
    fireEvent.click(screen.getByRole("button", { name: "Remove Watcher spend" }));
    fireEvent.click(screen.getByRole("button", { name: "Remove agent" }));
    expect(await screen.findByText("Agent removed. Its reports are retained.")).toBeDefined();
    expect(scans.remove).toHaveBeenCalledWith("spend");
    expect((screen.getByRole("combobox", { name: "Report filter" }) as HTMLSelectElement).value).toBe("");
    await waitFor(() => expect(scans.reports).toHaveBeenLastCalledWith(undefined));
  });

  it("configures a watcher's projects, thresholds and schedule", async () => {
    render(<ProjectScansPage />);
    await loaded();
    fireEvent.click(within(card("Watcher tasks")).getByRole("button", { name: /Configure/ }));
    const form = card("Configure scan agent");
    expect((within(form).getByRole("textbox", { name: "Agent name" }) as HTMLInputElement).value).toBe("Watcher tasks");
    expect(within(form).getByRole("spinbutton", { name: /Flag runs unchanged/ })).toBeDefined();
    fireEvent.change(within(form).getByRole("combobox", { name: "Scan type" }), { target: { value: "spend" } });
    expect(within(form).queryByRole("spinbutton", { name: /Flag runs unchanged/ })).toBeNull();
    fireEvent.change(within(form).getByRole("spinbutton", { name: /Cost alert threshold/ }), { target: { value: "2.5" } });
    fireEvent.change(within(form).getByRole("combobox", { name: "Scan type" }), { target: { value: "security" } });
    expect(within(form).queryByRole("spinbutton", { name: /Look back/ })).toBeNull();
    fireEvent.click(within(form).getByRole("button", { name: "Select active projects" }));
    expect(within(form).getByText("2 selected")).toBeDefined();
    fireEvent.click(within(form).getByRole("button", { name: "Clear selection" }));
    expect((within(form).getByRole("button", { name: /Save agent/ }) as HTMLButtonElement).disabled).toBe(true);
    fireEvent.click(within(form).getByRole("checkbox", { name: /Radar/ }));
    fireEvent.click(within(form).getByRole("checkbox", { name: /Legacy/ }));
    fireEvent.click(within(form).getByRole("checkbox", { name: /Legacy/ }));
    fireEvent.change(within(form).getByRole("spinbutton", { name: /Scan every/ }), { target: { value: "30" } });
    fireEvent.click(within(form).getByRole("switch", { name: /Run automatically/ }));
    fireEvent.change(within(form).getByRole("textbox", { name: "Agent name" }), { target: { value: "Security sweep" } });
    fireEvent.click(within(form).getByRole("button", { name: /Save agent/ }));
    expect(await screen.findByText("Scan agent saved.")).toBeDefined();
    expect(scans.save).toHaveBeenCalledWith({ name: "Security sweep", kind: "security", enabled: false, project_ids: ["p2"], interval_minutes: 30, lookback_hours: 24, stale_hours: 12, cost_threshold_usd: 2.5 }, "tasks");
    expect(screen.queryByText("Configure scan agent")).toBeNull();
  });

  it("adds a new watcher from its kind and can cancel or close the form", async () => {
    scans.save.mockRejectedValueOnce(new Error("Name already used"));
    render(<ProjectScansPage />);
    await loaded();
    const add = (title: string) => within(screen.getByRole("heading", { name: title }).parentElement!).getByRole("button", { name: /Add agent/ });
    await waitFor(() => expect((add("Spend watcher") as HTMLButtonElement).disabled).toBe(false));
    fireEvent.click(add("Spend watcher"));
    expect((screen.getByRole("textbox", { name: "Agent name" }) as HTMLInputElement).value).toBe("Spend watcher");
    expect(screen.getByText("0 selected")).toBeDefined();
    fireEvent.click(screen.getByRole("checkbox", { name: /Rori/ }));
    fireEvent.click(screen.getByRole("button", { name: /Save agent/ }));
    expect(await screen.findByText("Name already used")).toBeDefined();
    expect(scans.save).toHaveBeenCalledWith(expect.objectContaining({ kind: "spend", project_ids: ["p1"] }), undefined);
    fireEvent.click(screen.getByRole("button", { name: "Cancel" }));
    expect(screen.queryByText("Configure scan agent")).toBeNull();
    fireEvent.click(add("Task watcher"));
    fireEvent.click(screen.getByRole("button", { name: "Close scan configuration" }));
    expect(screen.queryByText("Configure scan agent")).toBeNull();
  });

  it("lets operators scan without editing and keeps viewers read-only", async () => {
    role = "operator";
    render(<ProjectScansPage />);
    await loaded();
    const tasks = card("Watcher tasks");
    await waitFor(() => expect((within(tasks).getByRole("button", { name: /Scan now/ }) as HTMLButtonElement).disabled).toBe(false));
    expect((within(tasks).getByRole("button", { name: /Configure/ }) as HTMLButtonElement).disabled).toBe(true);
    expect((within(tasks).getByRole("button", { name: "Remove Watcher tasks" }) as HTMLButtonElement).disabled).toBe(true);
    cleanup();
    role = "viewer";
    render(<ProjectScansPage />);
    await loaded();
    await waitFor(() => expect(fetch).toHaveBeenCalledTimes(2));
    expect((within(card("Watcher tasks")).getByRole("button", { name: /Scan now/ }) as HTMLButtonElement).disabled).toBe(true);
  });

  it("asks to sign in when the session is missing and shows empty states", async () => {
    role = "";
    scans.agents.mockResolvedValue([]);
    scans.reports.mockResolvedValue([]);
    render(<ProjectScansPage />);
    expect(await screen.findByText("Sign in to manage project scan agents.", {}, { timeout: 5000 })).toBeDefined();
    expect(screen.getByText("No project watchers configured")).toBeDefined();
    expect(screen.getByText("No scans recorded yet")).toBeDefined();
  });

  it("does not tell a signed-in operator to sign in when the identity check is rate limited", async () => {
    vi.stubGlobal("fetch", vi.fn(async () => new Response(JSON.stringify({ error: "Identity check unavailable" }), { status: 429 })));
    render(<ProjectScansPage />);
    expect(await screen.findByText("Too many requests: your access could not be confirmed. Wait a moment, then refresh.", {}, { timeout: 5000 })).toBeDefined();
    expect(screen.queryByText(/Sign in/)).toBeNull();
    // Without a confirmed role, changes stay disabled.
    await loaded();
    expect((within(card("Watcher tasks")).getByRole("button", { name: /Scan now/ }) as HTMLButtonElement).disabled).toBe(true);
  });

  it("expands saved reports with observations, supporting records and failures", async () => {
    render(<ProjectScansPage />);
    await loaded();
    const reports = card("Saved scan reports");
    expect(within(reports).getAllByText(/^(No flags in checked records|Scan failed|Needs attention)$/).map((badge) => badge.textContent)).toEqual(["Needs attention", "No flags in checked records", "Scan failed"]);
    expect(within(reports).getByText("2 failed runs").className).toContain("text-warn");
    expect(within(reports).getByText("Supporting record IDs (up to 20): run-1, run-2")).toBeDefined();
    expect(within(reports).getByText("Database timeout")).toBeDefined();
    expect(within(reports).getByText("0 projects · expand for observations and references")).toBeDefined();
    expect(within(reports).getByRole("link", { name: /GONE · Deleted project/ }).getAttribute("href")).toBe("/projects/gone");
  });
});
