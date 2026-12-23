// @vitest-environment jsdom
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { AgentFleetPage, levelCount } from "@/features/agents/agent-fleet-page";
import { fleetViewModel, matchesFilter, readableError } from "@/features/agents/fleet-view-model";
import { mapSnapshot } from "@/services/control-plane-mapper";
import { emptyControlPlaneSnapshot } from "@/services/empty-control-plane";
import type { AlienAgent, AlienTask } from "@/types/alien-agents";
import type { ControlPlaneSnapshot } from "@/types/control-plane";
import type { Finding } from "@/types/platform";

const control = vi.hoisted(() => ({ snapshot: null as unknown as ControlPlaneSnapshot }));
const guests = vi.hoisted(() => ({ agents: null as AlienAgent[] | null, tasks: null as AlienTask[] | null, error: "" }));
const findings = vi.hoisted(() => vi.fn<() => Promise<Finding[]>>());
vi.mock("@/hooks/use-control-plane", () => ({ useControlPlane: () => control }));
vi.mock("@/features/alien-agents/use-alien-inventory", () => ({ useAlienInventory: () => guests }));
vi.mock("@/services/platform", () => ({ platform: { findings } }));

const ago = (seconds: number) => new Date(Date.now() - seconds * 1000).toISOString();
const device = (id: string, status: "active" | "pending" | "suspended" | "revoked", seen: number | null) => ({ id, ref: id.toUpperCase(), name: `Mac ${id}`, hostname: `${id}.local`, platform: "darwin", version: "0.2", status, capabilities: ["shell"], key_fingerprint: "fp", task_queue: "q", connection_mode: "https_pull" as const, last_seen_at: seen === null ? null : ago(seen), last_transfer_at: null, bytes_to_device: 0, bytes_from_device: 0, created_at: ago(9000), updated_at: ago(60) });
const job = (id: string, role: string, status: string, updated: number, error = "") => ({ id, ref: id.toUpperCase(), run_id: "run-1", objective: `Objective ${id}`, assigned_role: role, status, error, created_at: ago(9000), updated_at: ago(updated) });
const finding = (id: string, subject: string, severity: Finding["severity"], status: Finding["status"] = "open"): Finding => ({ id, ref: `FND-${id}`, kind: "behavior" as Finding["kind"], rule: "egress", severity, title: `Finding ${id}`, detail: "", subject_type: "role", subject_id: subject, run_id: null, evidence: null, status, occurrences: 1, incident_id: null, first_seen: ago(600), last_seen: ago(60) });
const guest = (id: string, name: string, status: AlienAgent["status"] = "active"): AlienAgent => ({ id, ref: `ALN-${id}`, name, provider: "anthropic", runtime: "Claude Code", model: "", project_ids: ["prj"], max_concurrency: 1, status, created_at: ago(90000) });
const task = (id: string, agent: string, status: AlienTask["status"], lease: boolean | undefined, updated = 600): AlienTask => ({ id, ref: `ALT-${id}`, agent_id: agent, project_id: "prj", work_id: "", title: `Task ${id}`, instructions: "x", criteria: ["y"], collaborators: ["engineering"], operation_key: id, status, context: {}, lease_until: null, lease_active: lease, created_at: ago(9000), updated_at: ago(updated) });

function fleet(): ControlPlaneSnapshot {
  const snapshot = mapSnapshot({
    runs: [{ id: "run-1", session_id: "s", project_id: null, objective_id: null, status: "failed", message: "Ship the release", answer: "", error: "Provider quota exhausted", workflow_id: "w", created_at: ago(3000), updated_at: ago(300) }],
    jobs: [job("job-research-old", "research", "completed", 5000), job("job-research", "research", "completed", 400), job("job-build", "engineering", "failed", 350, "Build step crashed"), job("job-critic", "critic", "running", 30)],
    events: [], decisions: [], approvals: [], deviceJobs: [],
    devices: [device("online", "active", 10), device("offline", "active", 7200), device("revoked", "revoked", 99999), device("pending", "pending", null)],
    trust: [{ id: "engineering", label: "Engineering", kind: "role", risk: 86, risk_factors: [{ label: "Shell access", points: 40 }], trust: 40, trust_factors: [], samples: 5 }],
    totals: { sessions: 1, runs: 1, jobs: 4, decisions: 0, results: 0, evidence: 0, artifacts: 0, devices: 4, deviceJobs: 0 },
  } as unknown as Parameters<typeof mapSnapshot>[0]);
  snapshot.backendStatus = "healthy";
  return snapshot;
}
const inventory = () => ({
  agents: [guest("codex", "Codex · Payments review"), guest("claude", "Claude Code · Review"), guest("old", "Retired guest", "revoked")],
  tasks: [task("67", "codex", "running", false), task("68", "claude", "running", true, 20), task("69", "claude", "awaiting_review", undefined), task("70", "old", "running", false)],
});
const row = (view: ReturnType<typeof fleetViewModel>, id: string) => view.rows.find((item) => item.id === id)!;

describe("fleet view model", () => {
  it("derives display status and issues from saved records only", () => {
    const view = fleetViewModel(fleet(), inventory(), [finding("a", "jarvis", "high"), finding("b", "online", "low", "resolved"), finding("c", "research", "medium")]);
    const titles = (id: string) => row(view, id).issues.map((item) => item.title);

    expect(row(view, "job-build").status).toBe("failed");
    expect(row(view, "job-build").issues[0]).toMatchObject({ level: "critical", title: "Job failed", detail: "Build step crashed", href: "/missions?run=run-1" });
    expect(titles("job-build")).toContain("High risk score");
    expect(titles("agent-jarvis")).toEqual(["Latest run failed", "Security finding · Finding a"]);
    expect(row(view, "offline")).toMatchObject({ status: "offline", issues: [expect.objectContaining({ level: "warning", title: "Computer offline" })] });
    expect(row(view, "revoked")).toMatchObject({ status: "revoked", task: "Credentials revoked", issues: [] });
    expect(row(view, "pending")).toMatchObject({ status: "idle", task: "Waiting for enrollment approval" });
    expect(titles("pending")).toEqual(["Enrollment pending"]);
    expect(row(view, "online").issues).toEqual([]);
    // Unscored identities show no number; scored ones keep theirs.
    expect(row(view, "online").risk).toBeNull();
    expect(row(view, "job-build").risk).toBe(86);
    expect(row(view, "agent-jarvis").task).toBe("Failed");
    // A role finding is shown once, on that role's most recent job.
    expect(titles("job-research")).toEqual(["Security finding · Finding c"]);
    expect(row(view, "job-research-old").issues).toEqual([]);
  });

  it("uses the database lease for guest presence and flags expired leases and pending reviews", () => {
    const view = fleetViewModel(fleet(), inventory(), []);
    expect(row(view, "codex")).toMatchObject({ kind: "alien", status: "awaiting_resume", risk: null, mission: "ALT-67 · Task 67", task: "Awaiting resume" });
    expect(row(view, "codex").issues).toEqual([expect.objectContaining({ level: "warning", title: "Lease expired · awaiting resume", href: "/alien-agents#task=67" })]);
    expect(row(view, "claude")).toMatchObject({ status: "active", issues: [expect.objectContaining({ level: "info", title: "Report awaiting your review" })] });
    // A revoked guest cannot reclaim, so its open assignment needs an operator.
    expect(row(view, "old")).toMatchObject({ status: "revoked", task: "Access revoked", issues: [expect.objectContaining({ level: "warning", title: "Assignment stranded on a revoked guest" })] });
    expect(view.counts.guests).toBe(2);
  });

  it("orders the worst problems first and counts every filter", () => {
    const view = fleetViewModel(fleet(), inventory(), []);
    expect(view.rows[0].issues[0].level).toBe("critical");
    expect(view.issues.map((item) => item.level)).toEqual([...view.issues.map((item) => item.level)].sort((a, b) => ["critical", "warning", "info"].indexOf(a) - ["critical", "warning", "info"].indexOf(b)));
    // 1 Rori + 4 computers + 4 jobs + 3 guests, each verified against the fixture by hand.
    expect(view.counts).toMatchObject({ all: 12, critical: 3, warning: 3, info: 2, attention: 7, active: 3, idle: 4, stopped: 2, guests: 2 });
    for (const filter of ["all", "attention", "active", "idle", "stopped", "guests"] as const) expect(view.rows.filter((item) => matchesFilter(item, filter))).toHaveLength(view.counts[filter]);
  });

  it("shows the cause of Temporal-wrapped errors once", () => {
    // Formats copied from live job records.
    expect(readableError("activity error (type: Work, scheduledEventID: 95, startedEventID: 96, identity: 1@c584413e1a3d@): generation attempt budget exhausted (type: terminal, retryable: false): generation attempt budget exhausted")).toBe("generation attempt budget exhausted");
    expect(readableError("invalid specialist report: invalid character ':' after array element (type: terminal, retryable: false): invalid specialist report: invalid character ':' after array element")).toBe("invalid specialist report: invalid character ':' after array element");
    expect(readableError('activity error (type: Work, scheduledEventID: 53, startedEventID: 54, identity: 1@1149fc50c832@): OpenAI response was "incomplete", expected completed (type: terminal, retryable: false)')).toBe('OpenAI response was "incomplete", expected completed');
    expect(readableError("Build step crashed")).toBe("Build step crashed");
  });

  it("words issue counts naturally", () => {
    expect([levelCount("critical", 3), levelCount("warning", 1), levelCount("warning", 2), levelCount("info", 65)]).toEqual(["3 critical", "1 warning", "2 warnings", "65 awaiting decision"]);
  });

  it("reports nothing when nothing is wrong and never invents guest rows before they load", () => {
    const view = fleetViewModel(emptyControlPlaneSnapshot(), { agents: null, tasks: null }, []);
    expect(view.rows).toEqual([]);
    expect(view.issues).toEqual([]);
  });
});

describe("agent fleet page", () => {
  beforeEach(() => { control.snapshot = fleet(); Object.assign(guests, inventory(), { error: "" }); findings.mockReset(); findings.mockResolvedValue([finding("a", "jarvis", "critical")]); });
  afterEach(() => { cleanup(); });

  // Direct DOM queries keep these rendered tests fast under coverage instrumentation.
  const table = () => document.querySelector("table") as HTMLElement;
  const bodyRows = () => table().querySelectorAll("tbody tr").length;

  it("shows status pills and an attention list with every issue source", async () => {
    render(<AgentFleetPage />);
    expect(screen.getByText("Agent Fleet", { selector: "h1" })).toBeDefined();
    const panel = screen.getByText("Needs attention", { selector: "h2" }).closest(".rounded-lg") as HTMLElement;
    expect(within(panel).getByText("Job failed")).toBeDefined();
    expect(within(panel).getByText("Lease expired · awaiting resume")).toBeDefined();
    await waitFor(() => expect(within(panel).getByText("Security finding · Finding a")).toBeDefined());
    expect(within(table()).getAllByText("Failed").length).toBeGreaterThan(0);
    const codex = within(table()).getByText("Codex · Payments review").closest("tr") as HTMLElement;
    // Status pill and the assignment's own state both say it.
    expect(within(codex).getAllByText("Awaiting resume")).toHaveLength(2);
    expect(within(table()).getAllByText("Revoked")).toHaveLength(2);
  });

  it("filters through status chips and toggling summary tiles", () => {
    render(<AgentFleetPage />);
    const chips = document.querySelector('[aria-label="Filter by status"]') as HTMLElement;
    fireEvent.click(within(chips).getByText("Needs attention").closest("button")!);
    expect(bodyRows()).toBe(7);
    expect(screen.getByText("7 of 12 agents")).toBeDefined();
    const tile = screen.getAllByText("Stopped")[0].closest("button")!;
    fireEvent.click(tile);
    expect(tile.getAttribute("aria-pressed")).toBe("true");
    expect(screen.getByText("2 of 12 agents")).toBeDefined();
    fireEvent.click(tile);
    expect(screen.getByText("12 of 12 agents")).toBeDefined();
  });

  it("filters by search text, including issue titles", () => {
    render(<AgentFleetPage />);
    fireEvent.change(screen.getByRole("textbox", { name: "Search agents" }), { target: { value: "computer offline" } });
    expect(bodyRows()).toBe(1);
    fireEvent.change(screen.getByRole("textbox", { name: "Search agents" }), { target: { value: "no such agent" } });
    expect(screen.getByText("No agents match these filters.")).toBeDefined();
  });

  it("states all clear only for what was checked", async () => {
    control.snapshot = emptyControlPlaneSnapshot(); control.snapshot.backendStatus = "healthy";
    Object.assign(guests, { agents: [], tasks: [] });
    findings.mockRejectedValue(new Error("forbidden"));
    render(<AgentFleetPage />);
    expect(screen.getByText("All clear", { selector: "h2" })).toBeDefined();
    await waitFor(() => expect(findings).toHaveBeenCalled());
    expect(screen.getByText(/Security findings could not be checked\./)).toBeDefined();
    expect(screen.getByText("No agents yet. Submit a mission to create one.")).toBeDefined();
  });
});
