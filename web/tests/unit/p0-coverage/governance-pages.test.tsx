// @vitest-environment jsdom
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { AgentCourtPage, AuthorityPage, AutonomyPage, DelegationPage } from "@/features/platform/governance";
import type { CourtCase, DelegationJob } from "@/types/platform";

const platform = vi.hoisted(() => ({ authority: vi.fn(), delegations: vi.fn(), settings: vi.fn(), updateSettings: vi.fn(), court: vi.fn(), rule: vi.fn() }));
vi.mock("@/services/platform", () => ({ platform }));

const now = "2026-10-25T12:00:00Z";
const settings = { device_reads: true, device_commands: false, max_specialist_turns: 8, max_jobs: 12, max_manager_rounds: 6, firewall_mode: "flag", egress_enforced: true, updated_by: "owner", updated_at: now };
const authority = (subject = "jarvis") => ({
  subject: { id: subject, label: subject === "jarvis" ? "Rori" : "Build Mac", kind: subject === "jarvis" ? "agent" : "device" },
  subjects: [{ id: "jarvis", label: "Rori", kind: "agent" }, { id: "device:mac", label: "Build Mac", kind: "device" }, { id: "human:operator", label: "Operator", kind: "human" }],
  capabilities: [{ group: "Tools", capability: "web.search", decision: "allowed", source: "Tool policy" }, { group: "Tools", capability: "device.shell", decision: "approval_required", source: "Autonomy" }, { group: "Data", capability: "vault.read", decision: "denied", source: "Role" }],
});
const job = (id: string, patch: Partial<DelegationJob> = {}): DelegationJob => ({ id, ref: `JOB-${id}`, role: "research", status: "completed", objective: `Objective ${id}`, parent_job_id: null, resumes_job_id: null, model_ref: "openai::alpha", allowed_tools: [], tool_calls: 2, device_actions: 0, approvals: 0, cost_usd: 0.05, ...patch });
const courtCase = (id: string, patch: Partial<CourtCase> = {}): CourtCase => ({ job_id: id, job_ref: `JOB-${id}`, run_id: "r", role: "research", objective: `Investigate ${id}`, model_ref: "openai::alpha", job_status: "completed", review_job_id: "rv", review_ref: "JOB-review", verdict: "revise", score: 6.5, review_summary: "Missing citations", review_findings: ["No sources for claim 2"], created_at: now, ruling: null, ...patch });
const loaded = (text: string) => screen.findByText(text, {}, { timeout: 5000 });

beforeEach(() => {
  vi.resetAllMocks();
  platform.authority.mockImplementation(async (subject?: string) => authority(subject === "device:mac" ? "device:mac" : "jarvis"));
  platform.settings.mockResolvedValue(settings);
  platform.updateSettings.mockImplementation(async (next: typeof settings) => ({ ...next, updated_at: now }));
  platform.delegations.mockResolvedValue([
    { run_id: "run-1", message: "Ship the release", status: "completed", created_at: now, jobs: [job("a", { allowed_tools: ["web.search"] }), job("b", { parent_job_id: "a", role: "critic" }), job("c", { resumes_job_id: "a", status: "failed" })] },
    { run_id: "run-2", message: "", status: "completed", created_at: now, jobs: [] },
  ]);
  platform.court.mockResolvedValue([courtCase("1"), courtCase("2", { verdict: "accept", score: 9, ruling: { ruling: "overturned", score: 4, note: "Hallucinated source", decided_by: "owner", decided_at: now } as CourtCase["ruling"] })]);
  platform.rule.mockResolvedValue({});
});
afterEach(() => { cleanup(); });

describe("authority", () => {
  it("resolves each capability with the setting that decides it and switches subject", async () => {
    render(<AuthorityPage />);
    await loaded("Effective authority · Rori");
    expect(screen.getByText("approval")).toBeDefined();
    expect(screen.getByText("device.shell").parentElement?.textContent).toBe("device.shellAutonomy");
    expect(screen.getByRole("button", { name: /Rori/ }).getAttribute("aria-pressed")).toBe("true");
    fireEvent.click(screen.getByRole("button", { name: /Build Mac/ }));
    await loaded("Effective authority · Build Mac");
    expect(platform.authority).toHaveBeenLastCalledWith("device:mac");
  });

  it("embeds without the page header or subject picker", async () => {
    render(<AuthorityPage subject="device:mac" embedded />);
    await loaded("Effective authority · Build Mac");
    expect(screen.queryByText("Subject")).toBeNull();
    expect(screen.queryByRole("heading", { level: 1 })).toBeNull();
  });
});

describe("delegation", () => {
  it("draws the job tree with continuations, grants and limits", async () => {
    render(<DelegationPage />);
    await loaded("Ship the release");
    expect(screen.getByText("Jobs per run").closest(".rounded-lg")?.textContent).toContain("12");
    expect(screen.getByText("granted: web.search")).toBeDefined();
    expect(screen.getByText("continuation")).toBeDefined();
    // Children render nested under their parent job.
    const parent = screen.getByText("JOB-a").closest("li") as HTMLElement;
    expect(within(parent).getByText("JOB-b")).toBeDefined();
    expect(within(parent).getByText("JOB-c")).toBeDefined();
    expect(screen.getByText("3 jobs", { exact: false })).toBeDefined();
    expect(screen.getByText("Rori answered without delegating.")).toBeDefined();
    expect(screen.getByText("run-2")).toBeDefined();
  });

  it("shows an empty state", async () => {
    platform.delegations.mockResolvedValue([]);
    render(<DelegationPage />);
    expect(await loaded("No delegations yet")).toBeDefined();
  });
});

describe("autonomy", () => {
  it("saves a draft of limits and computer access", async () => {
    render(<AutonomyPage />);
    await loaded("Work limits");
    expect(screen.queryByRole("button", { name: /Save changes/ })).toBeNull();
    fireEvent.change(screen.getByRole("spinbutton", { name: /Jobs per run/ }), { target: { value: "20" } });
    fireEvent.click(screen.getByRole("switch", { name: /Agents may propose commands/ }));
    fireEvent.click(screen.getByRole("button", { name: /Save changes/ }));
    await loaded("Autonomy limits saved. New runs use them; running runs keep the limits they started with.");
    expect(platform.updateSettings).toHaveBeenCalledWith({ ...settings, max_jobs: 20, device_commands: true });
    expect(screen.queryByRole("button", { name: /Save changes/ })).toBeNull();
    expect(screen.getByText(/by owner/)).toBeDefined();
  });

  it("keeps the draft when saving fails", async () => {
    platform.updateSettings.mockRejectedValueOnce(new Error("Settings locked"));
    render(<AutonomyPage />);
    await loaded("Work limits");
    fireEvent.change(screen.getByRole("spinbutton", { name: /Manager rounds/ }), { target: { value: "9" } });
    fireEvent.click(screen.getByRole("button", { name: /Save changes/ }));
    expect(await loaded("Settings locked")).toBeDefined();
    expect((screen.getByRole("spinbutton", { name: /Manager rounds/ }) as HTMLInputElement).value).toBe("9");
  });
});

describe("agent court", () => {
  it("shows critic verdicts, rulings and pending cases", async () => {
    render(<AgentCourtPage />);
    await loaded("JOB-1");
    expect(screen.getByText("1 awaiting ruling")).toBeDefined();
    expect(screen.getByText("critic: revise · 6.50")).toBeDefined();
    expect(screen.getByText("overturned · 4.00")).toBeDefined();
    expect(screen.getByText(/Ruling note: Hallucinated source — owner/)).toBeDefined();
    expect(screen.getAllByText("No sources for claim 2")).toHaveLength(2);
  });

  it("upholds a critic verdict", async () => {
    render(<AgentCourtPage />);
    await loaded("JOB-1");
    fireEvent.click(screen.getByRole("button", { name: "Rule" }));
    fireEvent.change(screen.getByRole("textbox", { name: "Note" }), { target: { value: "Critic was right" } });
    fireEvent.click(screen.getByRole("button", { name: "Uphold critic" }));
    await waitFor(() => expect(platform.rule).toHaveBeenCalledWith("1", "upheld", null, "Critic was right"));
    await waitFor(() => expect(platform.court).toHaveBeenCalledTimes(2));
  });

  it("overturns only with a score on the critic's 0–10 scale", async () => {
    render(<AgentCourtPage />);
    await loaded("JOB-1");
    fireEvent.click(screen.getByRole("button", { name: "Rule" }));
    const score = screen.getByRole("textbox", { name: "Corrected score" }) as HTMLInputElement;
    // Critic scores are 0-10 (critic output schema and stored results); the hint must say so.
    expect(score.placeholder).toBe("0–10");
    const overturn = screen.getByRole("button", { name: "Overturn" }) as HTMLButtonElement;
    for (const bad of ["", "abc", "11", "-1"]) {
      fireEvent.change(score, { target: { value: bad } });
      expect(overturn.disabled).toBe(true);
    }
    fireEvent.change(score, { target: { value: "8.5" } });
    fireEvent.click(overturn);
    await waitFor(() => expect(platform.rule).toHaveBeenCalledWith("1", "overturned", 8.5, ""));
  });

  it("shows ruling errors in the form and an empty docket", async () => {
    platform.rule.mockRejectedValueOnce(new Error("Case already ruled"));
    render(<AgentCourtPage />);
    await loaded("JOB-1");
    fireEvent.click(screen.getByRole("button", { name: "Rule" }));
    fireEvent.click(screen.getByRole("button", { name: "Uphold critic" }));
    expect(await loaded("Case already ruled")).toBeDefined();
    cleanup();
    platform.court.mockResolvedValue([]);
    render(<AgentCourtPage />);
    expect(await loaded("No reviewed jobs yet")).toBeDefined();
  });
});
