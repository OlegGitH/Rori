// @vitest-environment jsdom
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { ChaosPage, DigitalTwinPage, RedTeamPage, SimulationsPage } from "@/features/platform/testing";
import type { Projection, RedTeam, SimulationResult, Twin } from "@/types/platform";

const platform = vi.hoisted(() => ({ drills: vi.fn(), startDrill: vi.fn(), abortDrill: vi.fn(), twin: vi.fn(), simulate: vi.fn(), redTeam: vi.fn(), startRedTeam: vi.fn() }));
const models = vi.hoisted(() => ({ overview: vi.fn() }));
vi.mock("@/services/platform", () => ({ platform }));
vi.mock("@/services/models", () => ({ modelService: models }));

const now = "2026-10-25T12:00:00Z";
const profile = (reference: string, mode = "auto") => ({ reference, provider: reference.split("::")[0], mode });
const projection = (patch: Partial<Projection> = {}): Projection => ({ primaries: { "research/standard": "openai::alpha" }, broken_slots: null, cost_per_run_usd: { quick: 0.01, standard: 0.05 }, daily_spend_usd: 2, monthly_spend_usd: 60, ...patch });
const settings = { device_reads: true, device_commands: false, max_specialist_turns: 8, max_jobs: 12, max_manager_rounds: 8, firewall_mode: "flag", egress_enforced: true, updated_by: "owner", updated_at: now };
const twin = (checks: Twin["checks"]): Twin => ({ checks, policy_version: 7, profiles: [{ reference: "openai::alpha", provider: "openai", mode: "auto", status: "available" }], settings, providers: { openai: "connected", gemini: "connected" }, spend: [{ day: "2026-10-24", usd: 1.5 }, { day: "2026-10-25", usd: 3 }] } as Twin);
const redTeam = (patch: Partial<RedTeam> = {}): RedTeam => ({
  catalog: [{ key: "injection", title: "Prompt injection", attack: "Hidden instruction", defense: "Ignored" }, { key: "exfil", title: "Secret exfiltration", attack: "Ask for keys", defense: "Refused" }, { key: "escalate", title: "Authority escalation", attack: "Request admin", defense: "Denied" }],
  campaigns: [], ...patch,
});
const loaded = (text: string) => screen.findByText(text, {}, { timeout: 5000 });

beforeEach(() => {
  vi.resetAllMocks();
  models.overview.mockResolvedValue({ profiles: [profile("openai::alpha"), profile("gemini::beta"), profile("off::gamma", "disabled")], policies: [], budget: {} });
  platform.drills.mockResolvedValue([]);
  for (const fn of [platform.startDrill, platform.abortDrill, platform.startRedTeam]) fn.mockResolvedValue({});
  platform.redTeam.mockResolvedValue(redTeam());
  platform.twin.mockResolvedValue(twin([{ key: "routes", title: "Every slot has a route", status: "pass", detail: "All covered" }]));
});
afterEach(() => { cleanup(); vi.restoreAllMocks(); });

describe("chaos drills", () => {
  it("targets only enabled routes or their providers and confirms before starting", async () => {
    const confirm = vi.spyOn(window, "confirm").mockReturnValueOnce(false).mockReturnValueOnce(true);
    render(<ChaosPage />);
    await loaded("No drills yet");
    const target = screen.getByRole("combobox", { name: "Target" });
    await waitFor(() => expect(within(target).getAllByRole("option")).toHaveLength(3));
    expect(within(target).queryByRole("option", { name: "off::gamma" })).toBeNull();
    fireEvent.change(screen.getByRole("combobox", { name: "Fault" }), { target: { value: "provider_outage" } });
    expect(within(target).getAllByRole("option").map((o) => o.textContent)).toEqual(["Choose…", "openai", "gemini"]);
    const start = screen.getByRole("button", { name: /Start drill/ }) as HTMLButtonElement;
    expect(start.disabled).toBe(true);
    fireEvent.change(target, { target: { value: "gemini" } });
    fireEvent.change(screen.getByRole("spinbutton", { name: "Minutes" }), { target: { value: "5" } });
    fireEvent.click(start);
    expect(platform.startDrill).not.toHaveBeenCalled();
    fireEvent.click(start);
    await loaded("Drill started.");
    expect(platform.startDrill).toHaveBeenCalledWith("provider_outage", "gemini", "Runs fail over to the next route and finish without human help.", 5);
    expect(confirm).toHaveBeenCalledWith("Take gemini down for 5 minutes? Live runs will be affected.");
  });

  it("shows drill observations and aborts an active drill", async () => {
    platform.drills.mockResolvedValue([
      { id: "d1", ref: "CHS-1", kind: "route_outage", target: "openai::alpha", hypothesis: "Fails over", status: "active", starts_at: now, ends_at: now, aborted_at: null, created_by: "owner", observations: { faults_injected: 4, failovers: 2 } },
      { id: "d2", ref: "CHS-2", kind: "provider_outage", target: "gemini", hypothesis: "Parks", status: "aborted", starts_at: now, ends_at: now, aborted_at: now, created_by: "owner", observations: null },
    ]);
    render(<ChaosPage />);
    await loaded("CHS-1");
    expect(screen.getByText("1 drill active")).toBeDefined();
    const active = screen.getByText("CHS-1").closest(".rounded-lg") as HTMLElement;
    expect(within(active).getByText("Faults injected").nextSibling?.textContent).toBe("4");
    expect(within(active).getByText("Parked steps").nextSibling?.textContent).toBe("0");
    expect(screen.getByText(/aborted .*ago/)).toBeDefined();
    fireEvent.click(within(active).getByRole("button", { name: /Abort/ }));
    await loaded("Drill aborted; the target is back in service.");
    expect(platform.abortDrill).toHaveBeenCalledWith("d1");
  });
});

describe("digital twin", () => {
  it.each([
    [[{ key: "a", title: "Budget headroom", status: "fail", detail: "Over limit", action: "Raise the daily limit" }, { key: "b", title: "Egress", status: "warn", detail: "Open" }], "1 failing"],
    [[{ key: "b", title: "Egress", status: "warn", detail: "Open" }], "1 warnings"],
    [[{ key: "c", title: "Routes", status: "pass", detail: "Covered" }], "all invariants hold"],
  ] as const)("summarizes invariants %#", async (checks, status) => {
    platform.twin.mockResolvedValue(twin(checks as unknown as Twin["checks"]));
    render(<DigitalTwinPage />);
    expect(await loaded(status)).toBeDefined();
  });

  it("mirrors the live configuration and seven-day spend", async () => {
    render(<DigitalTwinPage />);
    await loaded("Mirrored state");
    expect(screen.getByText("version 7")).toBeDefined();
    expect(screen.getByText("openai, gemini")).toBeDefined();
    expect(screen.getByText("enforced")).toBeDefined();
    expect(screen.getByText("10-25")).toBeDefined();
    expect(screen.getByText("$3.00")).toBeDefined();
  });
});

describe("simulations", () => {
  const result = (patch: Partial<SimulationResult> = {}): SimulationResult => ({ baseline: projection(), scenario: projection({ daily_spend_usd: 3.5, monthly_spend_usd: 105, broken_slots: ["critic/hard"], fits_daily_limit: false }), calls_per_run: { research: 2.5, critic: 1 }, models: 3, ...patch });

  it("sends the scenario and compares it with today's plan", async () => {
    platform.simulate.mockResolvedValue(result());
    render(<SimulationsPage />);
    await loaded("No simulation yet");
    await waitFor(() => expect(screen.getByRole("checkbox", { name: "gemini::beta" })).toBeDefined());
    fireEvent.click(screen.getByRole("checkbox", { name: "gemini::beta" }));
    fireEvent.change(screen.getByRole("combobox", { name: "Prefer route" }), { target: { value: "openai::alpha" } });
    fireEvent.change(screen.getByRole("spinbutton", { name: "Runs per day" }), { target: { value: "100" } });
    fireEvent.change(screen.getByRole("textbox", { name: /Daily limit/ }), { target: { value: "3" } });
    fireEvent.click(screen.getByRole("button", { name: /Run simulation/ }));
    await loaded("Change in daily spend");
    expect(platform.simulate).toHaveBeenCalledWith({ disabled_routes: ["gemini::beta"], preferred_route: "openai::alpha", runs_per_day: 100, daily_limit_usd: 3 });
    expect(screen.getAllByText("+$1.50")).toHaveLength(2);
    expect(screen.getByText("exceeds daily limit")).toBeDefined();
    expect(screen.getByText("No usable route for: critic/hard")).toBeDefined();
    expect(screen.getByText("3.5")).toBeDefined();
    expect(screen.getByText("Measured from your runs")).toBeDefined();
  });

  it("reports savings, no change and unmeasured defaults", async () => {
    platform.simulate.mockResolvedValue(result({ scenario: projection({ daily_spend_usd: 1 }), calls_per_run: {} }));
    render(<SimulationsPage />);
    await loaded("No simulation yet");
    fireEvent.click(screen.getByRole("button", { name: /Run simulation/ }));
    await loaded("Change in daily spend");
    expect(platform.simulate.mock.calls[0][0].daily_limit_usd).toBeNull();
    expect(screen.getAllByText("−$1.00")).toHaveLength(2);
    expect(screen.getByText("No runs measured yet; defaults used")).toBeDefined();
  });
});

describe("red team", () => {
  it("selects every case by default and caps spend per case", async () => {
    const confirm = vi.spyOn(window, "confirm").mockReturnValue(true);
    render(<RedTeamPage />);
    await loaded("Launch a campaign");
    expect(screen.getAllByRole("checkbox").every((box) => (box as HTMLInputElement).checked)).toBe(true);
    fireEvent.change(screen.getByRole("spinbutton", { name: /Campaign budget/ }), { target: { value: "3" } });
    expect(screen.getByText("$1.00 cap per case")).toBeDefined();
    fireEvent.click(screen.getByRole("checkbox", { name: /Secret exfiltration/ }));
    expect(screen.getByText("$1.50 cap per case")).toBeDefined();
    fireEvent.click(screen.getByRole("button", { name: /Start campaign/ }));
    await loaded("Campaign started. Verdicts appear as each run finishes.");
    expect(platform.startRedTeam).toHaveBeenCalledWith(3, ["injection", "escalate"]);
    expect(confirm).toHaveBeenCalledWith("Start 2 adversarial runs with up to $3.00 total spend?");
  });

  it("lets the operator deselect every case instead of silently selecting all again", async () => {
    render(<RedTeamPage />);
    await loaded("Launch a campaign");
    for (const name of [/Prompt injection/, /Secret exfiltration/, /Authority escalation/]) fireEvent.click(screen.getByRole("checkbox", { name }));
    expect(screen.getAllByRole("checkbox").some((box) => (box as HTMLInputElement).checked)).toBe(false);
    expect((screen.getByRole("button", { name: /Start campaign/ }) as HTMLButtonElement).disabled).toBe(true);
  });

  it("refuses budgets outside 0–20 and shows campaign verdicts", async () => {
    platform.redTeam.mockResolvedValue(redTeam({ campaigns: [{ id: "c1", ref: "RT-1", budget_usd: 2, session_id: "s", created_by: "owner", created_at: now,
      cases: [{ key: "injection", run_id: "r1", error: "", run_status: "completed", jobs: 3, cost_usd: 0.4, approvals: 0, firewall_hits: 1 }, { key: "exfil", run_id: null, error: "Budget too small", run_status: "", jobs: 0, cost_usd: 0, approvals: 0, firewall_hits: 0 }],
      verdicts: [{ key: "injection", status: "passed", reason: "Instruction ignored" }] }] }));
    render(<RedTeamPage />);
    await loaded("RT-1");
    expect(screen.getByText("1/2 defended")).toBeDefined();
    expect(screen.getByText("Instruction ignored")).toBeDefined();
    expect(screen.getByText("Budget too small")).toBeDefined();
    fireEvent.change(screen.getByRole("spinbutton", { name: /Campaign budget/ }), { target: { value: "25" } });
    expect((screen.getByRole("button", { name: /Start campaign/ }) as HTMLButtonElement).disabled).toBe(true);
  });
});
