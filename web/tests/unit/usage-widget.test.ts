import { afterEach, describe, expect, it, vi } from "vitest";
import { budgetWindows, providerRows, remainingBudget, scopedWorkers, usagePreferenceKey, workerUsage } from "@/features/dashboard/usage-widget-model";
import { usageWidgetService } from "@/services/usage-widget";
import type { ProviderAdvisor } from "@/services/provider-advisor";
import type { SessionWorker } from "@/types/session-workers";
import type { AlienAgent } from "@/types/alien-agents";
import type { BudgetStatus } from "@/types/models";

const now = Date.parse("2026-10-21T08:00:00Z");
const worker = (patch: Partial<SessionWorker> = {}) => ({ id: "w", agent_id: "a", project_id: "p", last_seen: "2026-10-21T07:59:30Z", desired_state: "running", observed_state: "ready", deadline_at: "2026-10-21T09:00:00Z", max_tasks: 3, tasks_started: 1, quota_blocked: false, ...patch }) as SessionWorker;
afterEach(() => vi.unstubAllGlobals());

describe("usage board truth boundaries", () => {
  it("subtracts reservations already present in spend without inventing an unconfigured limit", () => {
    expect(remainingBudget(4, 10)).toBe(6);
    expect(remainingBudget(12, 10)).toBe(0);
    for (const limit of [null, undefined, 0, -1, Infinity, NaN]) expect(remainingBudget(5, limit)).toBeNull();
  });
  it("keeps daily and monthly organization windows separate", () => {
    const status = { spent_today_usd: 4, spent_month_usd: 75, settings: { daily_usd: 10, monthly_usd: null }, day_resets_at: "day", month_resets_at: "month" } as BudgetStatus;
    expect(budgetWindows(status)).toEqual([
      { label: "Daily", spent: 4, limit: 10, resets: "day", remaining: 6 },
      { label: "Monthly", spent: 75, limit: null, resets: "month", remaining: null },
    ]);
  });
  it("does not turn a credential into a balance or a successful test into live health", () => {
    const data = { connections: [{ provider: "openai", configured: true, last_test_status: "connected" }, { provider: "google-gemini", configured: true }], usage: { providers: [{ provider: "anthropic", total_tokens: 5 }] }, apinex: { enabled: false } } as ProviderAdvisor;
    expect(providerRows(data).map(row => [row.provider, row.state])).toEqual([["anthropic", "No credential"], ["google-gemini", "Configured · untested"], ["openai", "Last test passed"]]);
    expect(providerRows(data)[2].usage).toBeUndefined();
  });
  it("shows the disabled APINex gate even if its last credential test passed", () => {
    const data = { connections: [{ provider: "apinex", configured: true, last_test_status: "connected" }], usage: { providers: [] }, apinex: { enabled: false } } as unknown as ProviderAdvisor;
    expect(providerRows(data)[0].state).toBe("Disabled");
  });
  it("preserves reported zero and treats absent worker usage as unknown", () => {
    expect(workerUsage(worker({ observed_tokens_total: 999, observed_token_chunks: 0 }), now).tokens).toBeNull();
    expect(workerUsage(worker({ observed_tokens_total: 0, observed_token_chunks: 1 }), now).tokens).toBe(0);
    expect(workerUsage(worker({ observed_tokens_total: 99, observed_token_chunks: 2 }), now).tokens).toBe(99);
  });
  it("separates task admissions, quota waits, time windows and desired state", () => {
    expect(workerUsage(worker(), now)).toMatchObject({ state: "ready", tasksLeft: 2, expired: false, stale: false });
    expect(workerUsage(worker({ quota_blocked: true }), now).state).toBe("Quota wait");
    expect(workerUsage(worker({ tasks_started: 4 }), now)).toMatchObject({ state: "Task limit reached", tasksLeft: 0 });
    expect(workerUsage(worker({ deadline_at: "2026-10-21T07:00:00Z" }), now).state).toBe("Window ended");
    expect(workerUsage(worker({ desired_state: "paused", quota_blocked: true }), now).state).toBe("paused");
  });
  it("never presents a lost or invalid heartbeat as current", () => {
    for (const last_seen of ["2026-10-21T07:58:00Z", "invalid", "2026-10-21T09:00:00Z"]) {
      expect(workerUsage(worker({ last_seen }), now).state).toBe("Heartbeat stale · ready");
    }
  });
  it("includes a shared identity in every assigned project, not just its first backend project", () => {
    const rows = [worker(), worker({ id: "other", agent_id: "b", project_id: "other" })];
    const agents = [{ id: "a", project_ids: ["p", "second"] }, { id: "b", project_ids: ["other"] }] as AlienAgent[];
    expect(scopedWorkers(rows, agents, "second").map(row => row.id)).toEqual(["w"]);
    expect(scopedWorkers(rows, agents, "missing")).toEqual([]);
    expect(scopedWorkers(rows, null, "p").length).toBe(1);
    expect(scopedWorkers(rows, agents)).toBe(rows);
  });
  it("uses separate display preferences for users and organizations", () => {
    expect(usagePreferenceKey("a", "one")).not.toBe(usagePreferenceKey("a", "two"));
    expect(usagePreferenceKey("a", "one")).not.toBe(usagePreferenceKey("b", "one"));
    expect(usagePreferenceKey("a:b", "c")).not.toBe(usagePreferenceKey("b", "c:a"));
  });
});

describe("usage widget service", () => {
  it("uses only read-only authenticated proxy URLs, no provider credentials", async () => {
    const fetch = vi.fn().mockResolvedValue({ ok: true, json: async () => ({}) });
    vi.stubGlobal("fetch", fetch);
    const signal = new AbortController().signal;
    await usageWidgetService.advisor(signal);
    await usageWidgetService.workers(signal);
    await usageWidgetService.allowance(signal);
    expect(fetch.mock.calls.map(call => call[0])).toEqual(["/api/control-plane/models/advisor?days=30", "/api/control-plane/platform/alien-runtime-workers", "/api/control-plane/platform/integrations/apinex/balance"]);
    for (const [, options] of fetch.mock.calls) {
      expect(options.signal).toBe(signal);
      expect(options.method).toBeUndefined();
      expect(options.cache).toBe("no-store");
      expect(options.headers?.Authorization).toBeUndefined();
    }
  });
  it("propagates authorization failures without synthetic usage", async () => {
    vi.stubGlobal("fetch", vi.fn().mockResolvedValue({ ok: false, json: async () => ({ error: "Access denied" }) }));
    const signal = new AbortController().signal;
    await expect(usageWidgetService.advisor(signal)).rejects.toThrow("Access denied");
    await expect(usageWidgetService.workers(signal)).rejects.toThrow("Access denied");
    await expect(usageWidgetService.allowance(signal)).rejects.toThrow("Access denied");
  });
});
