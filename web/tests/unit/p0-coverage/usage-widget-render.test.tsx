// @vitest-environment jsdom
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { act, cleanup, fireEvent, render, renderHook, screen, within } from "@testing-library/react";
import { ConsoleIdentity } from "@/components/shell/console-identity";
import { UsageBoardWidget } from "@/features/dashboard/usage-widget";
import { useUsageResource } from "@/features/dashboard/use-usage-widget";
import type { AlienInventory } from "@/features/alien-agents/use-alien-inventory";
import type { AuthUser } from "@/lib/auth";
import type { ProviderAdvisor } from "@/services/provider-advisor";
import type { UsageWidgetService } from "@/services/usage-widget";
import type { SessionWorker } from "@/types/session-workers";

const user = { id: "u1", organization_id: "org-1", active_organization_id: "org-1" } as AuthUser;
const ago = (seconds: number) => new Date(Date.now() - seconds * 1000).toISOString();
const advisor = (enabled = true) => ({
  usage: { days: 30, from: "", as_of: "2026-10-25T11:59:00Z", note: "", providers: [{ provider: "openai", total_tokens: 5000, priced_cost_usd: 0.5, conservative_cost_usd: 0.1 }], totals: { total_tokens: 12345, input_tokens: 10000, output_tokens: 2345, priced_cost_usd: 1.2345, conservative_cost_usd: 0.05, missing_usage_attempts: 2 } },
  connections: [{ provider: "openai", configured: true, last_test_status: "connected", last_tested_at: "2026-10-24T10:00:00Z" }, { provider: "apinex", configured: true, last_test_status: "failed", last_tested_at: null }, { provider: "gemini", configured: false, last_test_status: null, last_tested_at: null }],
  budget: { spent_today_usd: 4, spent_month_usd: 30, settings: { daily_usd: 10, monthly_usd: null }, day_resets_at: "2026-10-26T00:00:00Z", month_resets_at: "2026-11-01T00:00:00Z" },
  apinex: { enabled },
}) as unknown as ProviderAdvisor;
const worker = (id: string, agent_id: string, patch: Partial<SessionWorker> = {}) => ({ id, agent_id, name: `Worker ${id}`, runtime: "claude", model: "opus", last_seen: ago(10), desired_state: "running", observed_state: "ready", deadline_at: null, max_tasks: 3, tasks_started: 1, quota_blocked: false, quota_until: null, observed_token_chunks: 1, observed_tokens_total: 4200, ...patch }) as SessionWorker;
const inventory = (patch: Partial<AlienInventory> = {}): AlienInventory => ({
  agents: [{ id: "a1", project_ids: ["p1"] }, { id: "a2", project_ids: ["p1", "p2"] }, { id: "a3", project_ids: ["p2"] }] as AlienInventory["agents"],
  tasks: [{ status: "queued", project_id: "p1" }, { status: "running", project_id: "p1" }, { status: "awaiting_review", project_id: "p1" }, { status: "running", project_id: "p2" }] as AlienInventory["tasks"],
  error: "", ...patch,
});
let service: { advisor: ReturnType<typeof vi.fn>; workers: ReturnType<typeof vi.fn>; allowance: ReturnType<typeof vi.fn> };
const widget = (props: Partial<Parameters<typeof UsageBoardWidget>[0]> = {}, identity: AuthUser | null = user) => render(<ConsoleIdentity.Provider value={identity}><UsageBoardWidget inventory={inventory()} projectID="p1" projectTitle="Rori" service={service as unknown as UsageWidgetService} {...props} /></ConsoleIdentity.Provider>);
const loaded = (text: string | RegExp) => screen.findByText(text, {}, { timeout: 5000 });

beforeEach(() => {
  localStorage.clear();
  service = {
    advisor: vi.fn().mockResolvedValue(advisor()),
    workers: vi.fn().mockResolvedValue([worker("w1", "a1"), worker("w2", "a2", { last_seen: ago(600), quota_blocked: true, model: "", tasks_started: 3 }), worker("w3", "a3")]),
    allowance: vi.fn().mockResolvedValue({ data: { wallet_usd: 12.5, free_tokens_remaining: null, subscription_tokens_remaining: 1000 }, fetched_at: "2026-10-25T12:00:00Z" }),
  };
});
afterEach(() => { cleanup(); vi.restoreAllMocks(); vi.useRealTimers(); });

describe("usage board widget", () => {
  it("renders nothing without a signed-in identity", () => {
    const { container } = widget({}, null);
    expect(container.innerHTML).toBe("");
    expect(service.advisor).not.toHaveBeenCalled();
  });

  it("shows API usage, budget windows and provider rows from saved records", async () => {
    widget();
    await loaded("12,345");
    expect(screen.getByText("10,000 input · 2,345 output")).toBeDefined();
    expect(screen.getByText("$1.2345")).toBeDefined();
    expect(screen.getByText("$0.0500 additional conservative estimate")).toBeDefined();
    const daily = screen.getByText("Daily budget remaining").parentElement!;
    expect(daily.textContent).toContain("$6.00$4.00 used / reserved of $10.00");
    expect(within(daily).getByRole("progressbar", { name: "Daily budget used" }).getAttribute("aria-valuenow")).toBe("40");
    const monthly = screen.getByText("Monthly budget remaining").parentElement!;
    expect(monthly.textContent).toContain("No limit set$30.00 used / reserved");
    expect(within(monthly).queryByRole("progressbar")).toBeNull();
    expect(screen.getByText(/· 2 configured/)).toBeDefined();
    const providers = [...screen.getByRole("table").querySelectorAll("tbody tr")].map((row) => [...row.querySelectorAll("td")].map((cell) => cell.textContent));
    expect(providers).toEqual([
      ["apinex", "Last test failed", "Not tested", "No recorded attempts", "—"],
      ["gemini", "No credential", "Not tested", "No recorded attempts", "—"],
      ["openai", "Last test passed", "2026-10-24T10:00:00Z", "5,000", "$0.5000 / $0.1000"],
    ]);
    expect(screen.getByText(/2 attempts lack complete usage/)).toBeDefined();
  });

  it("scopes Alien workers and tasks to the project and flags stale or exhausted workers", async () => {
    widget();
    await loaded(/View worker capacity/);
    expect(screen.getByText("Alien sessions · Rori")).toBeDefined();
    expect(screen.getByText("Saved task states: 1 queued · 1 running · 1 awaiting review")).toBeDefined();
    expect(screen.getByText("View worker capacity · 2 workers · 1 recent heartbeats")).toBeDefined();
    const fresh = screen.getByRole("article", { name: "claude capacity Worker w1" });
    expect(within(fresh).getByText("ready")).toBeDefined();
    expect(within(fresh).getByText("4,200")).toBeDefined();
    expect(within(fresh).getByText("2 of 3")).toBeDefined();
    expect(fresh.textContent).toContain("Window ends: Not started");
    const stale = screen.getByRole("article", { name: "claude capacity Worker w2" });
    expect(within(stale).getByText("Heartbeat stale · Task limit reached").className).toContain("text-warn");
    expect(stale.textContent).toContain("claude · Model unreported");
    expect(stale.textContent).toContain("Reported quota wait until: Not reported");
    expect(screen.queryByRole("article", { name: /Worker w3/ })).toBeNull();
    expect(screen.getByText(/Worker records checked: /)).toBeDefined();
  });

  it("covers all projects, empty scopes and a stale task inventory", async () => {
    service.workers.mockResolvedValue([worker("w3", "a3")]);
    widget({ inventory: inventory({ tasks: null, error: "offline" }), projectID: undefined, projectTitle: undefined });
    await loaded(/View worker capacity · 1 workers/);
    expect(screen.getByText("Alien sessions · all projects")).toBeDefined();
    expect(screen.getByText("Saved task states: loading · task inventory unavailable or stale")).toBeDefined();
    cleanup();
    widget();
    service.workers.mockResolvedValue([]);
    cleanup();
    widget();
    expect(await loaded("No registered session workers in this scope. Manual Alien collaborators may still submit reports.")).toBeDefined();
  });

  it("reports unavailable usage and workers without inventing values", async () => {
    service.advisor.mockRejectedValue(new Error("502"));
    service.workers.mockRejectedValue(new Error("502"));
    widget();
    expect(await loaded("API usage unavailable.")).toBeDefined();
    expect(screen.getByText("Worker capacity unavailable.")).toBeDefined();
    expect(screen.getAllByRole("alert").map((alert) => alert.textContent)).toEqual([
      "API usage: Unavailable — retrying. Any displayed values are from the last successful check.",
      "Alien workers: Unavailable — retrying. Any displayed values are from the last successful check.",
    ]);
    expect(screen.queryByText(/Provider account allowance/)).toBeNull();
  });

  it("shows loading states and refreshes both sources on demand", async () => {
    let resolve!: (value: ProviderAdvisor) => void;
    service.advisor.mockReturnValueOnce(new Promise((done) => { resolve = done; }));
    widget();
    expect(screen.getByText("Loading saved usage…")).toBeDefined();
    expect(screen.getByText("Loading workers…")).toBeDefined();
    await act(async () => resolve(advisor()));
    await loaded("12,345");
    fireEvent.click(screen.getByRole("button", { name: /Refresh usage/ }));
    await vi.waitFor(() => expect(service.advisor).toHaveBeenCalledTimes(2));
    expect(service.workers).toHaveBeenCalledTimes(2);
  });

  it("checks the APINex allowance only when enabled and reports failures", async () => {
    widget();
    const check = await screen.findByRole("button", { name: "Check APINex allowance" }, { timeout: 5000 });
    fireEvent.click(check);
    expect(screen.getByRole("button", { name: "Checking…" })).toBeDefined();
    await loaded("$12.50");
    expect(screen.getByText("Free tokens left").nextSibling?.textContent).toBe("Not reported");
    expect(screen.getByText("Subscription tokens left").nextSibling?.textContent).toBe("1,000");
    expect(screen.getByText(/Account observation: 2026-10-25T12:00:00Z/)).toBeDefined();
    service.allowance.mockRejectedValueOnce(new Error("402"));
    fireEvent.click(screen.getByRole("button", { name: "Check APINex allowance" }));
    expect(await loaded("Account allowance unavailable. Any displayed balance is the previous observation.")).toBeDefined();
    cleanup();
    service.advisor.mockResolvedValue(advisor(false));
    widget();
    await loaded("APINex is disabled. Enable it separately in the Provider Vault.");
    expect((screen.getByRole("button", { name: "Check APINex allowance" }) as HTMLButtonElement).disabled).toBe(true);
    expect(screen.getByRole("table").textContent).toContain("Disabled");
  });

  it("hides per user and organization, stops polling, and survives blocked storage", async () => {
    widget();
    await loaded("12,345");
    fireEvent.click(screen.getByRole("switch", { name: "Show usage widget" }));
    expect(screen.getByText(/Hidden in this browser for your user and organization/)).toBeDefined();
    expect(screen.queryByTestId("usage-widget-content")).toBeNull();
    expect(localStorage.getItem("rori:usage-widget:v1:org-1:u1")).toBe("off");
    cleanup();
    widget();
    expect((screen.getByRole("switch", { name: "Show usage widget" }) as HTMLInputElement).checked).toBe(false);
    // Another organization of the same user keeps its own preference.
    cleanup();
    widget({}, { ...user, organization_id: "", active_organization_id: "org-2" });
    expect((screen.getByRole("switch", { name: "Show usage widget" }) as HTMLInputElement).checked).toBe(true);
    cleanup();
    vi.spyOn(Storage.prototype, "setItem").mockImplementation(() => { throw new Error("quota"); });
    // Stored "off" for org-1: showing it again cannot be saved, so it applies to this page only.
    widget();
    fireEvent.click(screen.getByRole("switch", { name: "Show usage widget" }));
    expect(screen.getByRole("alert").textContent).toBe("Browser storage is unavailable. This preference lasts until you leave this page.");
    expect((screen.getByRole("switch", { name: "Show usage widget" }) as HTMLInputElement).checked).toBe(true);
    expect(screen.getByTestId("usage-widget-content")).toBeDefined();
    expect(localStorage.getItem("rori:usage-widget:v1:org-1:u1")).toBe("off");
    await vi.waitFor(() => expect(service.advisor).toHaveBeenCalled());
  });
});

describe("usage resource polling", () => {
  const flush = () => act(async () => { await vi.advanceTimersByTimeAsync(0); });
  let hidden = false;
  beforeEach(() => {
    hidden = false;
    Object.defineProperty(document, "hidden", { configurable: true, get: () => hidden });
    vi.useFakeTimers();
  });

  it("polls serially every 30 seconds, skips hidden tabs, and keeps the last value on failure", async () => {
    const load = vi.fn().mockResolvedValueOnce(1).mockResolvedValueOnce(2).mockRejectedValueOnce(new Error("down"));
    const { result, unmount } = renderHook(() => useUsageResource(load));
    await flush();
    expect(result.current).toMatchObject({ data: 1, error: "" });
    expect(result.current.checked).not.toBe("");
    await act(async () => { await vi.advanceTimersByTimeAsync(30_000); });
    expect(result.current.data).toBe(2);
    hidden = true;
    await act(async () => { await vi.advanceTimersByTimeAsync(90_000); });
    expect(load).toHaveBeenCalledTimes(2);
    hidden = false;
    await act(async () => { await vi.advanceTimersByTimeAsync(30_000); });
    expect(result.current).toMatchObject({ data: 2, error: "Unavailable — retrying. Any displayed values are from the last successful check." });
    unmount();
    await act(async () => { await vi.advanceTimersByTimeAsync(120_000); });
    expect(load).toHaveBeenCalledTimes(3);
  });

  it("aborts an in-flight load on unmount without updating state", async () => {
    let signal!: AbortSignal;
    const load = vi.fn((value: AbortSignal) => { signal = value; return new Promise<number>(() => undefined); });
    const { result, unmount } = renderHook(() => useUsageResource(load));
    await flush();
    unmount();
    expect(signal.aborted).toBe(true);
    expect(result.current.data).toBeNull();
  });
});
