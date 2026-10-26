// @vitest-environment jsdom
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { act, cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { AlienAgentsPage } from "@/features/alien-agents/alien-agents-page";
import type { AlienAgent, AlienContext, AlienTask } from "@/types/alien-agents";

const alien = vi.hoisted(() => ({ agents: vi.fn(), tasks: vi.fn(), tokens: vi.fn(), issueToken: vi.fn(), revokeToken: vi.fn(), status: vi.fn(), context: vi.fn(), review: vi.fn(), cancel: vi.fn(), createAgent: vi.fn(), assign: vi.fn() }));
const projects = vi.hoisted(() => ({ list: vi.fn() }));
vi.mock("@/services/alien-agents", () => ({ alienService: alien }));
vi.mock("@/services/projects", () => ({ projectService: projects }));
// Panels with their own coverage are boundaries here.
vi.mock("@/features/alien-agents/session-workers-panel", () => ({ SessionWorkersPanel: () => null }));
vi.mock("@/features/alien-agents/project-context-panel", () => ({ ProjectContextPanel: () => null, TaskHandover: () => <p>Handover controls</p> }));

const now = "2026-10-25T12:00:00Z";
const agent = (id: string, patch: Partial<AlienAgent> = {}): AlienAgent => ({ id, ref: `ALN-${id}`, name: `Guest ${id}`, provider: "anthropic", runtime: "Claude Code", model: "", project_ids: ["p1"], max_concurrency: 1, status: "active", created_at: now, ...patch });
const task = (id: string, patch: Partial<AlienTask> = {}): AlienTask => ({ id, ref: `ALT-${id}`, agent_id: "g1", project_id: "p1", work_id: "", title: `Task ${id}`, instructions: `Do ${id}`, criteria: ["First criterion", "Second criterion"], collaborators: ["jarvis", "critic"], operation_key: id, status: "running", context: { frozen: true }, lease_until: now, lease_active: true, created_at: now, updated_at: now, ...patch });
const context = (status: AlienTask["status"] = "awaiting_review"): AlienContext => ({
  task: task("t1", { status }), project_context: { current: { id: "rev", project_id: "p1", version: 4, content: { goal: "", rules: "", architecture: "", setup: "", current_state: "", next_steps: "", references: [] }, actor: "owner", created_at: now }, recent: [], trust: "client-reported" },
  entries: [
    { id: "c1", kind: "checkpoint", actor: "guest", created_at: now, payload: { summary: "Parser done", next_steps: "Integrate", runtime_manifest: { runtime: "codex", worker_id: "w", attempt_id: "a", phase: "chunk", tokens_observed: 1200, workspace_ref: "ws", mode: "read-only", policy_version: 3 } } },
    { id: "r1", kind: "report", actor: "guest", created_at: now, payload: { summary: "Final handoff" } },
  ],
});
let role = "admin";
const loaded = () => screen.findByText("Guest g1", {}, { timeout: 5000 });

beforeEach(() => {
  vi.resetAllMocks();
  role = "admin";
  vi.stubGlobal("fetch", vi.fn(async () => new Response(JSON.stringify({ role }), { status: 200 })));
  alien.agents.mockResolvedValue([agent("g1"), agent("g2", { status: "suspended", name: "Guest g2", project_ids: ["p2"] })]);
  alien.tasks.mockResolvedValue([task("t1", { status: "awaiting_review" }), task("t2", { project_id: "p2", agent_id: "g2", status: "running", lease_active: false })]);
  alien.tokens.mockResolvedValue([{ id: "tok-active-0001", expires_at: now, revoked_at: null }, { id: "tok-revoked", expires_at: now, revoked_at: now }]);
  alien.context.mockResolvedValue(context());
  alien.issueToken.mockResolvedValue({ id: "tok-new", token: "jv_alien_shown_once", expires_at: now, revoked_at: null });
  for (const fn of [alien.revokeToken, alien.status, alien.review, alien.cancel, alien.createAgent]) fn.mockResolvedValue(undefined);
  alien.assign.mockResolvedValue({ id: "t9" });
  projects.list.mockResolvedValue({ projects: [{ id: "p1", ref: "PRJ-001", title: "Rori" }, { id: "p2", ref: "PRJ-002", title: "Radar" }], objectives: [], runs: [] });
  window.history.replaceState(null, "", "/alien-agents");
});
afterEach(() => { cleanup(); vi.unstubAllGlobals(); });

describe("alien agents administration", () => {
  it("lists guests and assignments with derived lease status and project names", async () => {
    render(<AlienAgentsPage />);
    await loaded();
    expect(screen.getByText("ALN-g1 · anthropic · Claude Code")).toBeDefined();
    const assignments = screen.getByText(/^Assignments · 2$/);
    expect(assignments).toBeDefined();
    // An expired running lease is shown as awaiting resume, not running.
    expect(screen.getByText("awaiting resume")).toBeDefined();
    expect(screen.getByText("Radar · Guest g2")).toBeDefined();
    fireEvent.change(screen.getByRole("combobox", { name: "Project filter" }), { target: { value: "p2" } });
    expect(screen.getByText(/^Assignments · 1$/)).toBeDefined();
    expect(screen.queryByText("Task t1")).toBeNull();
  });

  it("hides administration from viewers", async () => {
    role = "viewer";
    render(<AlienAgentsPage />);
    await loaded();
    await waitFor(() => expect(fetch).toHaveBeenCalled());
    expect(screen.queryByRole("button", { name: /Register guest/ })).toBeNull();
    expect(screen.queryByRole("button", { name: /Assign work/ })).toBeNull();
    expect(screen.queryByRole("button", { name: /Connection/ })).toBeNull();
  });

  it("registers a guest only with at least one project", async () => {
    render(<AlienAgentsPage />);
    await loaded();
    fireEvent.click(await screen.findByRole("button", { name: /Register guest/ }));
    const form = screen.getByText("Register a guest collaborator").closest("form") as HTMLElement;
    fireEvent.change(within(form).getByRole("textbox", { name: "Agent name" }), { target: { value: "Claude Code · Radar" } });
    const register = within(form).getByRole("button", { name: "Register agent" }) as HTMLButtonElement;
    expect(register.disabled).toBe(true);
    fireEvent.click(within(form).getByRole("checkbox", { name: /PRJ-002 · Radar/ }));
    fireEvent.click(register);
    await screen.findByText("Guest registered. Issue a token to connect it.");
    expect(alien.createAgent).toHaveBeenCalledWith({ name: "Claude Code · Radar", provider: "openai", runtime: "Codex", model: "", project_ids: ["p2"], max_concurrency: 1 });
  });

  it("assigns scoped work with trimmed criteria and only the guest's granted projects", async () => {
    render(<AlienAgentsPage />);
    await loaded();
    fireEvent.click(await screen.findByRole("button", { name: /Assign work/ }));
    const form = screen.getByText("Assign scoped work").closest("form") as HTMLElement;
    // Suspended guests cannot receive work.
    expect(within(form).queryByRole("option", { name: /Guest g2/ })).toBeNull();
    fireEvent.change(within(form).getByRole("combobox", { name: "Guest agent" }), { target: { value: "g1" } });
    expect(within(form).queryByRole("option", { name: /PRJ-002/ })).toBeNull();
    fireEvent.change(within(form).getByRole("combobox", { name: "Project" }), { target: { value: "p1" } });
    fireEvent.change(within(form).getByRole("textbox", { name: "Task title" }), { target: { value: "Review parser" } });
    fireEvent.change(within(form).getByRole("textbox", { name: "Instructions and scope" }), { target: { value: "Read only" } });
    fireEvent.change(within(form).getByRole("textbox", { name: /Acceptance criteria/ }), { target: { value: " First \n\n Second " } });
    fireEvent.click(within(form).getByRole("checkbox", { name: "critic" }));
    fireEvent.click(within(form).getByRole("button", { name: "Assign task" }));
    await screen.findByText("Task saved. Your guest can now claim it.");
    const input = alien.assign.mock.calls[0][0];
    expect(input).toMatchObject({ agent_id: "g1", project_id: "p1", title: "Review parser", instructions: "Read only", criteria: ["First", "Second"], collaborators: ["jarvis", "critic"] });
    expect(input.operation_key).toMatch(/^[0-9a-f-]{36}$/);
  });

  it("suspends and restores guests", async () => {
    render(<AlienAgentsPage />);
    await loaded();
    fireEvent.click(await screen.findByRole("button", { name: "Suspend" }));
    await screen.findByText("Suspended; active leases released.");
    expect(alien.status).toHaveBeenCalledWith("g1", "suspended");
    fireEvent.click(screen.getByRole("button", { name: "Restore" }));
    await screen.findByText("Agent restored.");
    expect(alien.status).toHaveBeenCalledWith("g2", "active");
  });

  it("issues a token shown once, revokes tokens and requires confirmation to revoke a guest", async () => {
    const writeText = vi.fn().mockResolvedValue(undefined);
    vi.stubGlobal("navigator", { clipboard: { writeText } });
    render(<AlienAgentsPage />);
    await loaded();
    fireEvent.click((await screen.findAllByRole("button", { name: /Connection/ }))[0]);
    await screen.findByText("tok-active-0");
    expect(screen.queryByText("tok-revoked")).toBeNull();
    fireEvent.change(screen.getByRole("spinbutton", { name: "Expiry (hours)" }), { target: { value: "48" } });
    fireEvent.click(screen.getByRole("button", { name: /Issue token/ }));
    expect(await screen.findByText("jv_alien_shown_once")).toBeDefined();
    expect(alien.issueToken).toHaveBeenCalledWith("g1", 48);
    fireEvent.click(screen.getByRole("button", { name: /Copy token/ }));
    await screen.findByText("Copied. Store it securely in your assistant’s environment.");
    expect(writeText).toHaveBeenCalledWith("jv_alien_shown_once");
    fireEvent.click(screen.getByRole("button", { name: "Hide" }));
    expect(screen.queryByText("jv_alien_shown_once")).toBeNull();
    fireEvent.click(screen.getByRole("button", { name: "Revoke" }));
    await screen.findByText("Token revoked; its active leases were released.");
    expect(alien.revokeToken).toHaveBeenCalledWith("g1", "tok-active-0001");
    fireEvent.click(screen.getByRole("button", { name: "Revoke guest permanently" }));
    fireEvent.click(screen.getByRole("button", { name: "Keep guest" }));
    expect(alien.status).not.toHaveBeenCalled();
    fireEvent.click(screen.getByRole("button", { name: "Revoke guest permanently" }));
    fireEvent.click(screen.getByRole("button", { name: "Confirm revocation" }));
    await screen.findByText("Guest permanently revoked; saved history retained.");
    expect(alien.status).toHaveBeenCalledWith("g1", "revoked");
  });

  it("does not issue tokens to a suspended guest", async () => {
    render(<AlienAgentsPage />);
    await loaded();
    fireEvent.click((await screen.findAllByRole("button", { name: /Connection/ }))[1]);
    await waitFor(() => expect(alien.tokens).toHaveBeenCalledWith("g2"));
    expect((screen.getByRole("button", { name: /Issue token/ }) as HTMLButtonElement).disabled).toBe(true);
  });
});

describe("handoff review", () => {
  async function open() {
    render(<AlienAgentsPage />);
    await loaded();
    fireEvent.click(screen.getByText("Task t1").closest("button")!);
    await screen.findByText("Saved context & handoff");
    await screen.findByText("ALT-t1 · Task t1");
  }

  it("shows the frozen task, criteria, checkpoints and runtime evidence", async () => {
    await open();
    expect(window.location.hash).toBe("#task=t1");
    expect(screen.getByText("First criterion")).toBeDefined();
    expect(screen.getByText(/Latest project context: revision 4/)).toBeDefined();
    expect(screen.getByText("Parser done")).toBeDefined();
    expect(screen.getByText(/1,200 observed tokens · cash cost unreported/)).toBeDefined();
    expect(screen.getByText("Next: Integrate")).toBeDefined();
    expect(screen.getByText("Handover controls")).toBeDefined();
  });

  it("accepts and requests changes against the latest report only", async () => {
    await open();
    fireEvent.change(screen.getByRole("textbox", { name: "Review note" }), { target: { value: "Verified artifacts" } });
    fireEvent.click(screen.getByRole("button", { name: /Accept handoff/ }));
    await screen.findByText("Handoff accepted and available to Rori memory.");
    expect(alien.review).toHaveBeenCalledWith("t1", "r1", "accept", "Verified artifacts", "r1/accept");
    fireEvent.click(screen.getByRole("button", { name: "Request changes" }));
    await screen.findByText("Returned to the guest with saved review notes.");
    expect(alien.review).toHaveBeenCalledWith("t1", "r1", "request_changes", "Verified artifacts", "r1/changes");
  });

  it("cancels an assignment and hides review controls once accepted", async () => {
    await open();
    fireEvent.click(screen.getByRole("button", { name: /Cancel assignment/ }));
    await screen.findByText("Task canceled; saved history retained.");
    expect(alien.cancel).toHaveBeenCalledWith("t1");
    cleanup();
    alien.context.mockResolvedValue(context("accepted"));
    await open();
    expect(screen.queryByRole("button", { name: /Accept handoff/ })).toBeNull();
    expect(screen.queryByRole("button", { name: /Cancel assignment/ })).toBeNull();
  });

  it("opens a task from a shared #task link", async () => {
    window.history.replaceState(null, "", "/alien-agents#task=t1");
    render(<AlienAgentsPage />);
    expect(await screen.findByText("ALT-t1 · Task t1", {}, { timeout: 5000 })).toBeDefined();
    await act(async () => { window.location.hash = "#task=t2"; window.dispatchEvent(new HashChangeEvent("hashchange")); });
    await waitFor(() => expect(alien.context).toHaveBeenCalledWith("t2"));
  });

  it("shows an empty checkpoint state and load failures", async () => {
    alien.context.mockResolvedValue({ ...context("running"), entries: [], project_context: undefined });
    await open();
    expect(screen.getByText("No checkpoints yet")).toBeDefined();
    cleanup();
    alien.agents.mockRejectedValue(new Error("Guest registry unavailable"));
    render(<AlienAgentsPage />);
    expect(await screen.findByText("Guest registry unavailable")).toBeDefined();
  });
});
