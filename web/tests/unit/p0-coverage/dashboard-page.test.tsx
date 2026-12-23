// @vitest-environment jsdom
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { cleanup, fireEvent, render, screen, within } from "@testing-library/react";
import { DashboardPage } from "@/features/dashboard/dashboard-page";
import { ReadinessPanel } from "@/features/dashboard/readiness-panel";
import { emptyControlPlaneSnapshot } from "@/services/empty-control-plane";
import type { BackendProjectRecord, ControlPlaneSnapshot } from "@/types/control-plane";
import type { ModelOverview } from "@/types/models";
import type { Readiness } from "@/types/readiness";

const control = vi.hoisted(() => ({ snapshot: null as unknown as ControlPlaneSnapshot, selectedProject: null as BackendProjectRecord | null, readiness: null as Readiness | null, readinessError: null as string | null, actOnApproval: vi.fn(), refreshReadiness: vi.fn() }));
const guests = vi.hoisted(() => ({ agents: [] as unknown[], tasks: [] as unknown[], error: "" }));
const models = vi.hoisted(() => ({ overview: vi.fn() }));
vi.mock("@/hooks/use-control-plane", () => ({ useControlPlane: () => control }));
vi.mock("@/features/alien-agents/use-alien-inventory", () => ({ useAlienInventory: () => guests }));
vi.mock("@/services/models", () => ({ modelService: models }));
vi.mock("@/components/visuals/topology-graph", async () => {
  const { createElement } = await import("react");
  return { TopologyGraph: (props: { agents: unknown[]; devices: unknown[]; animate: boolean; projectID?: string }) => createElement("div", { "data-testid": "topology", "data-agents": props.agents.length, "data-devices": props.devices.length, "data-animate": String(props.animate), "data-project": props.projectID ?? "" }) };
});

const now = "2026-10-25T12:00:00Z";
const project = { id: "p1", ref: "PRJ-1", title: "Rori", project_type: "software_delivery" } as BackendProjectRecord;
const run = (id: string, project_id: string | null, status: string, session_id = "s1") => ({ id, session_id, project_id, objective_id: null, status, message: id, answer: "", error: "", workflow_id: "w", created_at: now });
const mission = (id: string, status: string) => ({ id, name: id, status });
const activity = (id: string, mission: string, severity: string) => ({ id, time: "12:00", agent: `Agent ${id}`, action: "tool.call", resource: `res-${id}`, policy: `policy-${id}`, risk: 1, mission, severity });
const approval = (id: string, projectId: string, patch = {}) => ({ id, recordId: `rec-${id}`, agent: "Engineering", mission: "r1", action: `Deploy ${id}`, reason: "Ship it", target: "prod", risk: 85, blastRadius: "service", sensitivity: "", impact: "", reversible: true, confidence: 90, evidence: 2, status: "pending", proposal: { kind: "mcp", target: "prod" }, proposalHash: "cd".repeat(32), projectId, ...patch });
const usageRow = (project_id: string, title: string, workflow_types: string[]) => ({ project_id, project_ref: project_id.toUpperCase(), project_title: title, input_tokens: 1000, output_tokens: 234, total_tokens: 1234, estimated_cost_usd: 0.12345, orchestrator: "Rori", workflow_engine: "Temporal", workflow_types });

function fixture(): ControlPlaneSnapshot {
  const snapshot = emptyControlPlaneSnapshot();
  snapshot.backendStatus = "healthy";
  Object.assign(snapshot.records, {
    runs: [run("r1", "p1", "running"), run("r2", "p1", "waiting_provider"), run("r3", "p1", "failed", "s2"), run("r4", "p2", "completed")],
    jobs: [{ id: "j1", run_id: "r1" }, { id: "j2", run_id: "r4" }],
    results: [{ id: "res1", job_id: "j1" }, { id: "res2", job_id: "j2" }],
    evidence: [{ id: "e1", result_id: "res1", kind: "supplied" }, { id: "e2", result_id: "res1", kind: "unverified_model_knowledge" }, { id: "e3", result_id: "res2", kind: "supplied" }],
    decisions: [{ id: "d1", project_id: "p1", status: "accepted" }, { id: "d2", project_id: "p1", status: "proposed" }, { id: "d3", project_id: "p2", status: "accepted" }],
    events: [{ id: 1, run_id: "r1", outcome: "failed" }, { id: 2, run_id: null, outcome: "failed" }],
    artifacts: [{ id: "a1", run_id: "r1" }, { id: "a2", run_id: "r4" }],
  });
  snapshot.deviceJobs = [{ id: "dj1", project_id: "p1", device_id: "mac" }] as ControlPlaneSnapshot["deviceJobs"];
  snapshot.devices = [{ id: "mac" }, { id: "linux" }] as ControlPlaneSnapshot["devices"];
  snapshot.agents = [{ id: "agent-jarvis", risk: 10 }, { id: "agent-x", runId: "r1", risk: 20 }, { id: "agent-y", runId: "r4", risk: 30 }, { id: "mac", risk: 0 }] as ControlPlaneSnapshot["agents"];
  snapshot.missions = [mission("r1", "running"), mission("r2", "waiting_provider"), mission("r3", "failed"), mission("r4", "completed")] as ControlPlaneSnapshot["missions"];
  snapshot.activities = [activity("a", "r1", "critical"), activity("b", "r4", "safe")] as ControlPlaneSnapshot["activities"];
  snapshot.approvals = [approval("1", "p1"), approval("2", "p2"), approval("3", "p1", { recordId: "" })] as ControlPlaneSnapshot["approvals"];
  snapshot.projectUsage = [usageRow("p1", "Rori", ["delivery", "review"]), usageRow("p2", "Atlas", [])];
  return snapshot;
}
const overview = (patch: Partial<ModelOverview["budget"]["settings"]> = {}, profiles = [["available", "auto"], ["available", "manual"], ["available", "disabled"], ["unavailable", "auto"]]) => ({
  profiles: profiles.map(([status, mode], index) => ({ reference: `p${index}`, status, mode })),
  policies: [{ version: 3 }],
  budget: { spent_today_usd: 8, settings: { daily_usd: 10, ...patch } },
}) as unknown as ModelOverview;
const metric = (label: string) => screen.getByText(label).parentElement!.parentElement!;
const readiness = (checks: Readiness["checks"]): Readiness => ({ status: "ready" as Readiness["status"], checks, generated_at: now });

beforeEach(() => {
  vi.resetAllMocks();
  control.snapshot = fixture();
  control.selectedProject = project;
  control.readiness = readiness([{ key: "worker", label: "Worker", status: "ok", detail: "Polling" }]);
  control.readinessError = null;
  models.overview.mockResolvedValue(overview());
});
afterEach(() => { cleanup(); vi.useRealTimers(); });

describe("dashboard in a project scope", () => {
  it("scopes every count to the selected project's runs, jobs, evidence and approvals", async () => {
    render(<DashboardPage />);
    expect(screen.getByRole("heading", { level: 1 }).textContent).toBe("Software Delivery — Command Center");
    expect(screen.getByText("PRJ-1 / software delivery")).toBeDefined();
    expect(metric("Runs in progress").textContent).toContain("11 waiting on provider or budget");
    expect(metric("Waiting on you").textContent).toContain("32 approvals · 1 paused run");
    await screen.findByText("$8.00", {}, { timeout: 5000 });
    expect(metric("Spent today").textContent).toContain("of $10.00 daily limit");
    expect(screen.getByRole("progressbar", { name: "Share of today's budget spent" }).getAttribute("aria-valuenow")).toBe("80");
    expect(metric("Models available").textContent).toContain("2 of 4Routing policy v3");

    // The selected project's usage row is highlighted; a project with no workflow says so.
    const table = screen.getByRole("table");
    expect(within(table).getByText("Rori").closest("tr")?.className).toContain("bg-warn-soft");
    expect(within(table).getByText("delivery · review")).toBeDefined();
    expect(within(table).getByText("No workflow launched")).toBeDefined();
    expect(screen.getByText("2,468 tokens")).toBeDefined();
    expect(screen.getByText("$0.25 estimated")).toBeDefined();

    // Jarvis, the agent on run r1 and the computer that ran a project job; not the other project's agent.
    const topology = screen.getByTestId("topology");
    expect([topology.dataset.agents, topology.dataset.devices, topology.dataset.animate, topology.dataset.project]).toEqual(["3", "1", "true", "p1"]);
    expect(screen.getByText("Polling 5s")).toBeDefined();
    expect(screen.getByText("Agent a")).toBeDefined();
    expect(screen.queryByText("Agent b")).toBeNull();

    expect(screen.getByText("2 pending")).toBeDefined();
    expect(screen.queryByText("Deploy 2")).toBeNull();
    expect(screen.getByText("Review needed")).toBeDefined();
    const tile = (label: string) => screen.getByText(label).parentElement!.querySelector("b")!.textContent;
    expect(["Supplied evidence", "Unverified", "Accepted decisions", "Failed runs"].map(tile)).toEqual(["1", "1", "1", "1"]);
    const ledger = (label: string) => screen.getAllByText(label).at(-1)!.previousElementSibling!.textContent;
    expect(["Sessions", "Runs", "Specialist jobs", "Results", "Evidence", "Artifacts", "Decisions", "Device jobs"].map(ledger)).toEqual(["2", "3", "1", "1", "2", "1", "2", "1"]);
  });

  it("acts on the persisted approval record, falling back to the display ID", async () => {
    render(<DashboardPage />);
    const approve = screen.getAllByRole("button", { name: "Approve once" });
    fireEvent.click(approve[0]);
    fireEvent.click(screen.getAllByRole("button", { name: "Deny" })[1]);
    expect(control.actOnApproval.mock.calls).toEqual([["rec-1", "approve"], ["3", "deny"]]);
    await screen.findByText("$8.00", {}, { timeout: 5000 });
  });

  it("refreshes the model budget every 30 seconds until unmounted", async () => {
    vi.useFakeTimers({ toFake: ["setInterval", "clearInterval"] });
    const view = render(<DashboardPage />);
    await screen.findByText("$8.00", {}, { timeout: 5000 });
    models.overview.mockResolvedValue(overview({ daily_usd: 0 }));
    vi.advanceTimersByTime(30_000);
    expect(await screen.findByText("No daily limit", {}, { timeout: 5000 })).toBeDefined();
    view.unmount();
    vi.advanceTimersByTime(60_000);
    expect(models.overview).toHaveBeenCalledTimes(2);
  });
});

describe("dashboard across all projects", () => {
  it("shows an empty installation the way in instead of empty breakdowns", async () => {
    control.snapshot = emptyControlPlaneSnapshot(); control.snapshot.backendStatus = "healthy";
    control.selectedProject = null;
    control.readiness = readiness([{ key: "providers", label: "Model provider", status: "blocked", detail: "None" }]);
    render(<DashboardPage />);
    expect(screen.getByRole("region", { name: "Get your first result" })).toBeDefined();
    expect(screen.getByText("Setup blocked · 1 item stops work")).toBeDefined();
    expect(screen.queryByTestId("topology")).toBeNull();
    expect(screen.queryByText("Durable Record Ledger")).toBeNull();
    await vi.waitFor(() => expect(models.overview).toHaveBeenCalled());
  });

  it("shows honest empty and unavailable states", async () => {
    control.snapshot = emptyControlPlaneSnapshot();
    control.selectedProject = null;
    control.readiness = null;
    models.overview.mockRejectedValue(new Error("down"));
    render(<DashboardPage />);
    expect(screen.getByRole("heading", { level: 1 }).textContent).toBe("Command Center");
    expect(screen.queryByText("Mission Control")).toBeNull();
    expect(metric("Runs in progress").textContent).toContain("0 completed · 0 total");
    expect(metric("Waiting on you").textContent).toContain("Nothing needs a decision");
    expect(metric("Spent today").textContent).toContain("—Budget unavailable");
    expect(metric("Models available").textContent).toContain("—No routing policy yet");
    expect(screen.getByText("No project usage yet. Missions launched inside a project report their tokens and cost here.")).toBeDefined();
    expect(screen.getByText("No events yet. Every step of a mission appears here as it is saved.")).toBeDefined();
    expect(screen.getByText("Connecting")).toBeDefined();
    expect(screen.getByText("Queue clear")).toBeDefined();
    expect(screen.getByText("No evidence yet")).toBeDefined();
    expect(screen.getByText("Checking whether Rori can run work…")).toBeDefined();
    expect(screen.getByTestId("topology").dataset.animate).toBe("false");
    await vi.waitFor(() => expect(models.overview).toHaveBeenCalled());
  });

  it("flags an exhausted model pool, an offline backend and supplied-only evidence", async () => {
    const snapshot = fixture();
    snapshot.backendStatus = "unavailable";
    snapshot.records.evidence = snapshot.records.evidence.filter((item) => item.kind === "supplied");
    snapshot.activities = (["elevated", "safe", "warning", "info"] as const).map((severity) => activity(severity, "r1", severity)) as ControlPlaneSnapshot["activities"];
    control.snapshot = snapshot;
    control.selectedProject = null;
    models.overview.mockResolvedValue(overview({ daily_usd: 100 }, [["unavailable", "auto"]]));
    render(<DashboardPage />);
    await screen.findByText("0 of 1", {}, { timeout: 5000 });
    expect(screen.getByText("Offline · saved events")).toBeDefined();
    expect(screen.getByText("Supplied records")).toBeDefined();
    expect(metric("Waiting on you").textContent).toContain("3 approvals · 1 paused run");
    const dots = ["elevated", "safe", "warning", "info"].map((id) => screen.getByText(`Agent ${id}`).closest(".group")!.firstElementChild!.className);
    expect(dots.map((value) => value.match(/bg-\S+-fill/)?.[0])).toEqual(["bg-warn-fill", "bg-ok-fill", "bg-warn-fill", "bg-accent-fill"]);
    expect(screen.getByRole("progressbar", { name: "Share of today's budget spent" }).getAttribute("aria-valuenow")).toBe("8");
  });
});

describe("readiness panel", () => {
  it("shows a retryable error before the first successful check", () => {
    const refresh = vi.fn();
    render(<ReadinessPanel readiness={null} error="Readiness probe timed out" onRefresh={refresh} />);
    expect(screen.getByRole("alert").textContent).toBe("Readiness probe timed out");
    fireEvent.click(screen.getByRole("button", { name: "Check again" }));
    expect(refresh).toHaveBeenCalledOnce();
  });

  it.each([
    [[{ key: "a", label: "Provider", status: "blocked", detail: "No credential", action: "/settings/vault", action_label: "Add key" }], "Setup blocked · 1 item stops work"],
    [[{ key: "a", label: "Provider", status: "blocked", detail: "x" }, { key: "b", label: "Worker", status: "blocked", detail: "y" }], "Setup blocked · 2 items stop work"],
    [[{ key: "a", label: "Budget", status: "attention", detail: "Near limit" }], "1 item needs attention"],
    [[{ key: "a", label: "Budget", status: "attention", detail: "x" }, { key: "b", label: "Approvals", status: "attention", detail: "y" }], "2 items need attention"],
    [[{ key: "a", label: "Worker", status: "ok", detail: "Polling" }], "Readiness checks passed"],
  ] as const)("summarizes checks %#", (checks, headline) => {
    render(<ReadinessPanel readiness={readiness(checks as unknown as Readiness["checks"])} onRefresh={vi.fn()} />);
    expect(screen.getByRole("heading", { level: 2 }).textContent).toBe(headline);
  });

  it("orders problems first and links only problems and optional steps to their fix", () => {
    render(<ReadinessPanel error="timeout" onRefresh={vi.fn()} readiness={readiness([
      { key: "ok", label: "Worker", status: "ok", detail: "Polling", action: "/workers", action_label: "Workers" },
      { key: "info", label: "Telegram", status: "info", detail: "Optional", action: "/settings/telegram", action_label: "Connect" },
      { key: "attention", label: "Budget", status: "attention", detail: "Near limit", action: "/costs", action_label: "Raise limit" },
      { key: "blocked", label: "Provider", status: "blocked", detail: "No key", action: "/settings/vault", action_label: "Add key" },
    ])} />);
    expect(screen.getByRole("alert").textContent).toBe("Check failed: timeout. Showing the last successful check.");
    expect(screen.getAllByRole("listitem").map((item) => item.textContent?.split(":")[0])).toEqual(["Provider", "Budget", "Telegram", "Worker"]);
    expect(screen.getAllByRole("link").map((link) => link.getAttribute("href"))).toEqual(["/settings/vault", "/costs", "/settings/telegram"]);
  });
});
